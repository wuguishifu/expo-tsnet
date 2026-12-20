# Example app

Logs in to a tailnet, lists its devices and makes requests to them. `src/App.tsx` is the whole UI.

```sh
pnpm nx run-ios example
pnpm nx run-android example
```

Both build the Go core first, which needs [Go](https://go.dev/dl/), and for Android, the NDK.

## Without a Tailscale account

`pnpm nx dev-tailnet expo-tsnet` runs a tailnet on your machine, with one device called `server`.
Copy `.env.example` to `.env.local` to point the app at it. On an Android emulator, also run the
`adb reverse` command it prints. Opening the login URL is enough to log in.

The app's **Run checks** button makes requests of every kind to `server`. To run them from a terminal,
build a release with `EXPO_PUBLIC_AUTO_CHECK=1`; the results show up where `dev-tailnet` is running.
