import * as Tsnet from '@wuguishifu/expo-tsnet';

import { type CheckResult, runChecks } from './checks';

/** Prints a line in the terminal running `nx dev-tailnet expo-tsnet`. */
async function report(line: string) {
  await fetch(`${process.env.EXPO_PUBLIC_CONTROL_URL}/report`, {
    method: 'POST',
    body: line,
  }).catch(() => undefined);
}

/**
 * Logs in and runs the checks without anyone touching the app, for testing a build from a terminal.
 * Opening a login URL is all it takes to log in to `nx dev-tailnet expo-tsnet`.
 */
export async function autoCheck() {
  await report('started');
  let opened: string | undefined;
  const onStatus = (status: Tsnet.TailnetStatus) => {
    void report(`state: ${status.state}`);
    if (status.authUrl && status.authUrl !== opened) {
      opened = status.authUrl;
      void fetch(status.authUrl);
    }
  };
  Tsnet.addStatusListener(onStatus);
  onStatus(Tsnet.getStatus());

  // Sent before the node is connected, so it has to be held until then.
  const early = fetch('http://server').then((r) => r.status, String);

  while (Tsnet.getStatus().state !== 'running') {
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  await report(`early request: ${await early}`);
  const results: CheckResult[] = [];
  await runChecks((result) => results.push(result));
  for (const { name, ok, detail, ms } of results) {
    await report(`${ok ? 'PASS' : 'FAIL'} ${name}: ${detail} (${ms}ms)`);
  }
  await report('done');
}
