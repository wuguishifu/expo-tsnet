/** Where the embedded node is in its lifecycle. */
export type TailnetState =
  /** `start()` hasn't been called, or `stop()` has. */
  | 'stopped'
  /** Connecting. Requests to the tailnet wait for this to settle. */
  | 'starting'
  /** Nobody is logged in. Open `authUrl` in a browser to log in. */
  | 'needsLogin'
  /** Logged in, but a tailnet admin has to approve this device. */
  | 'needsMachineAuth'
  /** Connected to the tailnet. */
  | 'running';

export type TailnetStatus = {
  state: TailnetState;
  /** Where to log in, while `state` is `needsLogin`. Missing if there's an `error` instead. */
  authUrl?: string;
  /** This device, while `state` is `running`. */
  self?: TailnetDevice;
  /** Why the node isn't running, e.g. a rejected auth key. */
  error?: string;
};

export type TailnetDevice = {
  hostName: string;
  /** The full MagicDNS name, e.g. `nas.example.ts.net`. */
  dnsName: string;
  ips: string[];
};

export type TailnetPeer = TailnetDevice & {
  os: string;
  online: boolean;
};

export type StartOptions = {
  /** The device's name on the tailnet. Defaults to the app's name. */
  hostname?: string;
  /**
   * Logs in without a browser if nobody is logged in yet. Anyone can read a key that's bundled into
   * an app, so fetch it from your server, per user, and keep it single-use.
   */
  authKey?: string;
  /** A self-hosted control server, such as Headscale. Defaults to Tailscale's. */
  controlUrl?: string;
  /** Removes the device from the tailnet soon after it disconnects. */
  ephemeral?: boolean;
  /**
   * Networks behind a subnet router to reach through the tailnet, as CIDRs, e.g. `10.0.0.0/8`.
   * Requests to them never use the regular network, so leave out ranges the device may also meet
   * locally. The router's routes have to be approved on the tailnet too.
   */
  subnetRoutes?: string[];
  /**
   * Stops the node from uploading its diagnostic logs to Tailscale, which it does by default, like
   * every Tailscale client. Once disabled, it stays that way until the app restarts.
   */
  disableLogUpload?: boolean;
};
