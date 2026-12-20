#!/usr/bin/env bash
# Binds the Go core with gomobile, into ../ios/TsnetCore.xcframework and ../android/libs/tsnetcore.aar.
#   ./build.sh ios|android|all
set -euo pipefail

cd "$(dirname "$0")"

# gomobile and gobind are tools in go.mod, so every machine binds with the same versions. gomobile
# looks gobind up on PATH.
export PATH="$(dirname "$(go tool -n gobind)"):$PATH"

# gomobile builds carry no VCS info, so tsnet would report its version as "x.y.z-ERR-BuildInfo".
TS_VERSION="$(go list -m -f '{{.Version}}' tailscale.com)"
TS_VERSION="${TS_VERSION#v}"
LDFLAGS="-s -w -X tailscale.com/version.longStamp=$TS_VERSION -X tailscale.com/version.shortStamp=$TS_VERSION"

build_ios() {
  rm -rf ../ios/TsnetCore.xcframework
  mkdir -p ../ios
  go tool gomobile bind -target=ios,iossimulator -iosversion=16.4 -ldflags="$LDFLAGS" \
    -o ../ios/TsnetCore.xcframework .
}

build_android() {
  export ANDROID_HOME="${ANDROID_HOME:-$HOME/Library/Android/sdk}"
  if [[ -z "${ANDROID_NDK_HOME:-}" ]]; then
    ANDROID_NDK_HOME="$ANDROID_HOME/ndk/$(ls "$ANDROID_HOME/ndk" | sort -V | tail -1)"
    export ANDROID_NDK_HOME
  fi
  mkdir -p ../android/libs
  go tool gomobile bind -target=android/arm64,android/arm,android/amd64 -androidapi 24 \
    -javapkg dev.wuguishifu.tsnet.core -ldflags="$LDFLAGS" \
    -o ../android/libs/tsnetcore.aar .
  rm -f ../android/libs/tsnetcore-sources.jar
}

case "${1:-all}" in
  ios) build_ios ;;
  android) build_android ;;
  all) build_ios && build_android ;;
  *) echo "usage: $0 ios|android|all" >&2 && exit 1 ;;
esac
