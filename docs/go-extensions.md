# Adding your own Go code

Go code that uses the tailnet, like an SSH client, has to be built into the same native library as
the node: an app can only have one Go runtime. `expo-tsnet build` does that, replacing the prebuilt
library in `node_modules`. Apps without their own Go code don't need any of this.

You'll need [Go](https://go.dev/dl/), Xcode for iOS, and the Android NDK for Android.

## 1. Write a Go package

It can live anywhere, with its own `go.mod`. Exported functions become native ones, within
[gomobile's type restrictions](https://pkg.go.dev/golang.org/x/mobile/cmd/gobind#hdr-Type_restrictions).

```go
// go/greet.go
package greet

import (
	"context"
	"time"

	tsnetcore "github.com/wuguishifu/expo-tsnet/packages/expo-tsnet/go"
)

func Greet(host string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := tsnetcore.Dial(ctx, "tcp", host+":7000")
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write([]byte("hello"))
	return err
}
```

The core has three functions for this:

| Function                   | Description                                                                                                         |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| `Dial(ctx, network, addr)` | Connects to a tailnet address, waiting for the node if it's still starting.                                         |
| `StateDir()`               | The directory the node keeps its state in, for files that should outlive the app's process. Empty before `start()`. |
| `Log(line)`                | Adds a line to what `getLogs()` returns.                                                                            |

For your editor to find the core, point `go.mod` at the installed copy. The build finds it by itself.

```
require github.com/wuguishifu/expo-tsnet/packages/expo-tsnet/go v0.0.0

replace github.com/wuguishifu/expo-tsnet/packages/expo-tsnet/go => ../node_modules/@wuguishifu/expo-tsnet/go
```

## 2. Build it

```sh
npx expo-tsnet build all ./go            # or ios, or android
npx expo-tsnet build all ./go ./other-go # everything the app needs, in one go
```

Reinstalling dependencies brings the prebuilt library back, so run this after every install. A
`postinstall` script in the app does that. On EAS Build, Go is downloaded if the image doesn't have
it, and `$EAS_BUILD_PLATFORM` is the platform:

```json
{
  "scripts": {
    "eas-build-post-install": "expo-tsnet build $EAS_BUILD_PLATFORM ./go"
  }
}
```

## 3. Call it from an Expo module

Wrap it in an [Expo module](https://docs.expo.dev/modules/get-started/) of your own. Names are
prefixed with the Go package's: `Greet` in package `greet` is `GreetGreet` in Swift and `Greet.greet`
in Kotlin.

**Swift**

```swift
import TsnetCore

AsyncFunction("greet") { (host: String) in
  var error: NSError?
  GreetGreet(host, &error)
  if let error { throw error }
}
```

With CocoaPods, add `s.dependency 'ExpoTsnet'` to the module's podspec. With Swift Package Manager,
add this to its `Package.swift` (for a module with a scoped npm name, the path starts with `../../`):

```swift
dependencies: [.package(path: "../@wuguishifu/expo-tsnet")],
// and in the target's dependencies:
.product(name: "TsnetCore", package: "expo-tsnet")
```

**Kotlin**

```kotlin
import dev.wuguishifu.tsnet.core.greet.Greet

AsyncFunction("greet") { host: String -> Greet.greet(host) }
```

```groovy
// build.gradle
dependencies { implementation project(':wuguishifu-expo-tsnet') }
```
