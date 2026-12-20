import { useSyncExternalStore } from 'react';

import { nativeModule } from './native-module';
import type { StartOptions, TailnetPeer, TailnetStatus } from './types';

/**
 * Starts the embedded node. Resolves once it's initialized; connecting carries on in the background,
 * so follow it with `useTailnet()` or `addStatusListener()`. The login is remembered, so later starts
 * reconnect by themselves.
 *
 * Does nothing if the node is already started with the same options, and rejects if they differ.
 */
export function start(options: StartOptions = {}): Promise<void> {
  // An explicit undefined would reach native code as null.
  const defined = Object.fromEntries(
    Object.entries(options).filter(([, value]) => value !== undefined),
  );
  return nativeModule.start(defined);
}

/** Disconnects the node, staying logged in. */
export function stop(): Promise<void> {
  return nativeModule.stop();
}

/**
 * Asks for a new login URL, which arrives as the status's `authUrl`. There already is one whenever
 * the state is `needsLogin`, so this is only for replacing one that expired.
 */
export function login(): Promise<void> {
  return nativeModule.login();
}

/** Logs out. The state moves to `needsLogin`, with a new `authUrl`. */
export function logout(): Promise<void> {
  return nativeModule.logout();
}

export type Subscription = { remove(): void };

let latest: { json: string; status: TailnetStatus } | undefined;

/** The node's status right now. Returns the same object until something changes. */
export function getStatus(): TailnetStatus {
  const json = nativeModule.getStatus();
  if (latest?.json !== json) {
    const status: TailnetStatus = JSON.parse(json);
    latest = { json, status };
  }
  return latest.status;
}

/** Calls `listener` every time the status changes. */
export function addStatusListener(
  listener: (status: TailnetStatus) => void,
): Subscription {
  return nativeModule.addListener('onStatusChange', () =>
    listener(getStatus()),
  );
}

/** The node's status, kept up to date. */
export function useTailnet(): TailnetStatus {
  return useSyncExternalStore(subscribe, getStatus);
}

function subscribe(onChange: () => void) {
  const subscription = addStatusListener(onChange);
  return () => subscription.remove();
}

/** The other devices this one can see on the tailnet. Rejects if the node isn't started. */
export async function getPeers(): Promise<TailnetPeer[]> {
  const peers: TailnetPeer[] = JSON.parse(await nativeModule.getPeers());
  return peers;
}

/** The last 500 lines logged by the node and the proxy, for debugging. */
export function getLogs(): string {
  return nativeModule.getLogs();
}
