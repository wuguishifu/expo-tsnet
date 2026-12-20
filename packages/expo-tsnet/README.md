# @wuguishifu/expo-tsnet

An [Expo module](https://docs.expo.dev/modules/) that puts your app on a
[Tailscale](https://tailscale.com) network by itself. `fetch` reaches devices on the tailnet without
the Tailscale app or a VPN: only your app is connected, and it shows up as a device of its own.

It embeds [tsnet](https://tailscale.com/docs/features/tsnet), Tailscale's Go library. There's no UI, so how
and where people log in is up to you.

Not affiliated with or endorsed by Tailscale Inc.

## Installation

```sh
npx expo install @wuguishifu/expo-tsnet
```

Add the config plugin to your app config, then rebuild the app. It doesn't run in Expo Go.

```json
{
  "expo": {
    "plugins": ["@wuguishifu/expo-tsnet"]
  }
}
```

|         | Requirements                                                                                                  |
| ------- | ------------------------------------------------------------------------------------------------------------- |
| Expo    | SDK 56 or later                                                                                               |
| iOS     | iOS 17 for requests to reach the tailnet. On iOS 16.4 the app runs, but `fetch` stays on the regular network. |
| Android | Android 7 (API 24), on 64-bit and 32-bit ARM or x86_64. 32-bit x86 emulators aren't supported.                |

On iOS it works with both CocoaPods and Swift Package Manager (SDK 59+).

## Usage

Start the node once, as early as you can:

```ts
// index.ts
import * as Tsnet from '@wuguishifu/expo-tsnet';

Tsnet.start({ hostname: 'my-app' }).catch(console.error);
```

Send people to the login URL when there is one:

```tsx
import * as Tsnet from '@wuguishifu/expo-tsnet';
import * as WebBrowser from 'expo-web-browser';

function Connection() {
  const { state, authUrl, self } = Tsnet.useTailnet();

  if (authUrl) {
    return (
      <Button
        title="Log in to Tailscale"
        onPress={() => WebBrowser.openBrowserAsync(authUrl)}
      />
    );
  }
  return <Text>{state === 'running' ? self?.dnsName : state}</Text>;
}
```

Then use `fetch` as usual:

```ts
await fetch('https://nas.example.ts.net/api/status');
```

The login is remembered, so the next launch connects by itself. Requests made while it's connecting
wait for it.

## API

| Function                      | Description                                                                    |
| ----------------------------- | ------------------------------------------------------------------------------ |
| `start(options?)`             | Starts the node. Resolves once it's initialized, before it's connected.        |
| `stop()`                      | Disconnects, staying logged in.                                                |
| `logout()`                    | Logs out. The state moves to `needsLogin`, with a new `authUrl`.               |
| `login()`                     | Replaces the current `authUrl`, if it has expired.                             |
| `useTailnet()`                | The status, as a hook.                                                         |
| `getStatus()`                 | The status right now.                                                          |
| `addStatusListener(listener)` | Calls `listener` with each new status. Returns a subscription with `remove()`. |
| `getPeers()`                  | The other devices on the tailnet: name, IPs, OS, and whether they're online.   |
| `getLogs()`                   | The last 500 log lines, for debugging.                                         |

### Status

| `state`            | Meaning                                                | Also set             |
| ------------------ | ------------------------------------------------------ | -------------------- |
| `stopped`          | Not started.                                           | `error` if it failed |
| `starting`         | Connecting.                                            |                      |
| `needsLogin`       | Nobody is logged in.                                   | `authUrl` or `error` |
| `needsMachineAuth` | Logged in, waiting for an admin to approve the device. |                      |
| `running`          | Connected.                                             | `self`               |

### Start options

| Option             | Description                                                                                                       |
| ------------------ | ----------------------------------------------------------------------------------------------------------------- |
| `hostname`         | The device's name on the tailnet. Defaults to the app's name.                                                     |
| `authKey`          | Logs in without a browser. Anyone can read a key bundled into an app, so fetch a single-use one from your server. |
| `controlUrl`       | A self-hosted control server, such as Headscale.                                                                  |
| `ephemeral`        | Removes the device from the tailnet soon after it disconnects.                                                    |
| `subnetRoutes`     | Networks behind a subnet router to reach through the tailnet, e.g. `['10.0.0.0/8']`.                              |
| `disableLogUpload` | Stops the node from sending diagnostic logs to Tailscale, which every Tailscale client does by default.           |

### Config plugin options

| Option       | Description                                                                                                     |
| ------------ | --------------------------------------------------------------------------------------------------------------- |
| `routeFetch` | Whether `fetch` goes through the node. Defaults to `true`. With `false`, only native code you point at it does. |

## Which requests go where

```plaintext
fetch ──▶ proxy on 127.0.0.1 ──┬─ tailnet address? ──▶ tsnet ──▶ tailnet
                               └─ anything else ─────▶ regular network
```

These count as tailnet addresses:

- Tailscale IPs (`100.64.0.0/10` and `fd7a:115c:a1e0::/48`)
- MagicDNS names, full (`nas.example.ts.net`) or short (`nas`)
- public names that resolve to a Tailscale IP
- anything in `subnetRoutes`

Requests to Tailscale IPs and `subnetRoutes` never go over the regular network, even when no device on
the tailnet has the address. Names the tailnet doesn't know are looked up in regular DNS.

**Covered:** `fetch` and `XMLHttpRequest`, so also libraries built on them, like axios.

**Not built yet:** WebViews and WebSockets.

**Not covered:** modules with their own networking, like `expo-image`, `expo-video` and
`expo-file-system`. Native code can opt in, see [below](#native-code).

### When the tailnet isn't connected

Requests to it fail right away if nobody is logged in or the node isn't started. On iOS, and for https
on Android, `fetch` rejects. For plain http on Android it resolves with a 503. Check `getStatus()` to
tell this apart from a server being down.

### Plain http

iOS and Android both block `http://` URLs by default. Either serve https with
[`tailscale serve`](https://tailscale.com/docs/features/tailscale-serve), or allow http in your app config:

```json
{
  "expo": {
    "ios": {
      "infoPlist": {
        "NSAppTransportSecurity": { "NSAllowsArbitraryLoads": true }
      }
    },
    "plugins": [
      ["expo-build-properties", { "android": { "usesCleartextTraffic": true } }]
    ]
  }
}
```

## Security

- The proxy needs a password, random each time the app starts. Other apps on a phone can reach its
  port, but not get through it.
- The node's keys are stored in the app's private files, and left out of device backups.
- A device that's on your tailnet can reach whatever your
  [access controls](https://tailscale.com/docs/features/access-control/acls) let it. Consider a tag for devices running
  your app.

## Native code

Swift, for anything that takes a `ProxyConfiguration`:

```swift
import ExpoTsnet

let configuration = URLSessionConfiguration.default
configuration.proxyConfigurations = [try TsnetProxy.configuration()]
```

Kotlin, for OkHttp clients:

```kotlin
import dev.wuguishifu.tsnet.TsnetOkHttp

val client = TsnetOkHttp.configure(OkHttpClient.Builder()).build()
```

An app that sets its own `OkHttpClientProvider` factory replaces this module's, so call `configure`
in it.

To use the tailnet from Go, e.g. for an SSH client, see
[Adding your own Go code](https://github.com/wuguishifu/expo-tsnet/blob/main/docs/go-extensions.md).
