import { NativeModule, requireNativeModule } from 'expo';

import type { StartOptions } from './types';

type ExpoTsnetEvents = {
  /** `status` is JSON, as are the results of `getStatus` and `getPeers`: they come from Go. */
  onStatusChange(event: { status: string }): void;
};

declare class ExpoTsnetModule extends NativeModule<ExpoTsnetEvents> {
  start(options: StartOptions): Promise<void>;
  stop(): Promise<void>;
  login(): Promise<void>;
  logout(): Promise<void>;
  getPeers(): Promise<string>;
  getStatus(): string;
  getLogs(): string;
}

export const nativeModule = requireNativeModule<ExpoTsnetModule>('ExpoTsnet');
