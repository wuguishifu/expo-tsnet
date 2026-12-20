# expo-tsnet

[`@wuguishifu/expo-tsnet`](https://www.npmjs.com/package/@wuguishifu/expo-tsnet) is an
[Expo module](https://docs.expo.dev/modules/) that puts your app on a
[Tailscale](https://tailscale.com) network by itself. `fetch` reaches devices on the tailnet without
the Tailscale app or a VPN.

```ts
import * as Tsnet from '@wuguishifu/expo-tsnet';

await Tsnet.start({ hostname: 'my-app' });
// once someone has logged in, through the URL in Tsnet.useTailnet()
await fetch('https://nas.example.ts.net/api/status');
```

See the [package README](packages/expo-tsnet/README.md) for installation, the API and how requests are
routed.

Not affiliated with or endorsed by Tailscale Inc.

## Repository layout

This is an [Nx](https://nx.dev) monorepo:

- [`packages/expo-tsnet`](packages/expo-tsnet): the published library
  - `src`: the TypeScript API
  - `ios`, `android`: the Swift and Kotlin modules
  - `go`: the node and the proxy, bound for both platforms with
    [gomobile](https://pkg.go.dev/golang.org/x/mobile/cmd/gomobile)
- [`apps/example`](apps/example): an app to try it with
- [`docs/go-extensions.md`](docs/go-extensions.md): building an app's own Go code into the library

## Development

Needs [Go](https://go.dev/dl/), Xcode for iOS, and the Android SDK and NDK for Android.

```sh
pnpm install
pnpm nx run-many -t typecheck,lint,build,test-go  # verify
pnpm nx dev-tailnet expo-tsnet                    # run a tailnet on this machine to test against
pnpm nx run-ios example                           # or run-android; builds the Go core first
```

The Go tests and `dev-tailnet` use Tailscale's own test control server, so neither needs a Tailscale
account. The native libraries aren't checked in: `build-ios` and `build-android` make them from `go`.
