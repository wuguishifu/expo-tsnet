/** Where the embedded node is in its lifecycle. */
export type TailnetState =
  /** `start()` hasn't been called, or `stop()` has. */
  | 'stopped'
  /** Connecting. Tailnet requests wait for this to settle. */
  | 'starting'
  /** Nobody is logged in. Open `authUrl` in a browser to log in. */
  | 'needsLogin'
  /** Logged in, but a tailnet admin has to approve this device. */
  | 'needsMachineAuth'
  /** Connected to the tailnet. */
  | 'running';
