#!/usr/bin/env bash
# Binds the Go core with gomobile, into ../ios/TsnetCore.xcframework and ../android/libs/tsnetcore.aar.
#   ./build.sh ios|android|all [package directory]...
#
# Any package directories are bound into the same library, next to the core. An app can only have one
# Go runtime, so this is how its other Go code gets in.
set -euo pipefail

PLATFORM="${1:-all}"
case "$PLATFORM" in
  ios | android | all) ;;
  *) echo "usage: $0 ios|android|all [package directory]..." >&2 && exit 1 ;;
esac
shift || true

EXTENSIONS=()
for dir in "$@"; do
  EXTENSIONS+=("$(cd "$dir" && pwd)")
done

cd "$(dirname "$0")"
CORE="$PWD"
OUT="$(dirname "$CORE")"
CORE_MODULE="$(awk '/^module /{print $2}' go.mod)"

# EAS build images don't ship Go, so fetch the version go.mod asks for.
if ! command -v go >/dev/null && [[ -n "${EAS_BUILD:-}" ]]; then
  GO_VERSION="$(awk '/^go /{print $2}' go.mod)"
  GO_OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
  case "$(uname -m)" in
    arm64 | aarch64) GO_ARCH=arm64 ;;
    *) GO_ARCH=amd64 ;;
  esac
  GO_ROOT="$HOME/.cache/expo-tsnet/go$GO_VERSION"
  if [[ ! -x "$GO_ROOT/bin/go" ]]; then
    mkdir -p "$GO_ROOT"
    curl -fsSL "https://go.dev/dl/go$GO_VERSION.$GO_OS-$GO_ARCH.tar.gz" | tar -xz -C "$GO_ROOT" --strip-components=1
  fi
  export PATH="$GO_ROOT/bin:$PATH"
fi
command -v go >/dev/null || { echo "Building the Go core needs Go: https://go.dev/dl/" >&2 && exit 1; }

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

PACKAGES=("$CORE_MODULE")
if [[ ${#EXTENSIONS[@]} -gt 0 ]]; then
  # gomobile binds packages from a single module, so make one that depends on them all. It starts
  # from the core's go.mod, for the versions it pins.
  mkdir "$WORK/module"
  cp go.mod go.sum "$WORK/module/"
  for dir in "${EXTENSIONS[@]}"; do
    PACKAGES+=("$(cd "$dir" && go list -find -f '{{.ImportPath}}' .)")
  done

  cd "$WORK/module"
  go mod edit -module=expo-tsnet-build -require="$CORE_MODULE@v0.0.0" -replace="$CORE_MODULE=$CORE"
  for dir in "${EXTENSIONS[@]}"; do
    read -r module module_dir < <(cd "$dir" && go list -find -f '{{.Module.Path}} {{.Module.Dir}}' .)
    go mod edit -require="$module@v0.0.0" -replace="$module=$module_dir"
    cat "$module_dir/go.sum" >>go.sum 2>/dev/null || true
  done
  {
    echo 'package build'
    printf 'import _ "%s"\n' "${PACKAGES[@]}"
  } >imports.go
  go mod tidy
fi

# gomobile and gobind are tools in go.mod, so every machine binds with the same versions. gomobile
# looks gobind up on PATH.
PATH="$(dirname "$(go tool -n gobind)"):$PATH"
export PATH

# gomobile builds carry no VCS info, so tsnet would report its version as "x.y.z-ERR-BuildInfo".
TS_VERSION="$(go list -m -f '{{.Version}}' tailscale.com)"
TS_VERSION="${TS_VERSION#v}"
LDFLAGS="-s -w -X tailscale.com/version.longStamp=$TS_VERSION -X tailscale.com/version.shortStamp=$TS_VERSION"

# Replaces $2 with $1. The old library stays until there's a new one, in case the build fails.
install_library() {
  rm -rf "$2"
  mkdir -p "$(dirname "$2")"
  mv "$1" "$2"
}

build_ios() {
  go tool gomobile bind -target=ios,iossimulator -iosversion=16.4 -ldflags="$LDFLAGS" \
    -o "$WORK/TsnetCore.xcframework" "${PACKAGES[@]}"
  install_library "$WORK/TsnetCore.xcframework" "$OUT/ios/TsnetCore.xcframework"
}

build_android() {
  export ANDROID_HOME="${ANDROID_HOME:-$HOME/Library/Android/sdk}"
  if [[ -z "${ANDROID_NDK_HOME:-}" ]]; then
    ANDROID_NDK_HOME="$ANDROID_HOME/ndk/$(ls "$ANDROID_HOME/ndk" | sort -V | tail -1)"
    export ANDROID_NDK_HOME
  fi
  # Google Play requires support for 16 KB pages, which NDKs before 28 don't link for by default.
  go tool gomobile bind -target=android/arm64,android/arm,android/amd64 -androidapi 24 \
    -javapkg dev.wuguishifu.tsnet.core -ldflags="$LDFLAGS -extldflags=-Wl,-z,max-page-size=16384" \
    -o "$WORK/tsnetcore.aar" "${PACKAGES[@]}"
  install_library "$WORK/tsnetcore.aar" "$OUT/android/libs/tsnetcore.aar"
}

if [[ "$PLATFORM" != android ]]; then build_ios; fi
if [[ "$PLATFORM" != ios ]]; then build_android; fi
