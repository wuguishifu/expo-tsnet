import * as Tsnet from '@wuguishifu/expo-tsnet';

type Check = { name: string; run: () => Promise<string> };

/** What `nx dev-tailnet expo-tsnet` serves from the `server` device. */
const SERVER = 'http://server';

/** Checks that requests reach the tailnet from `nx dev-tailnet expo-tsnet`. */
const checks: Check[] = [
  {
    name: 'fetch by name',
    run: () => expectText(fetch(SERVER), 'hello from server'),
  },
  {
    name: 'fetch by IP',
    run: async () => {
      const server = (await Tsnet.getPeers()).find(
        (peer) => peer.hostName === 'server',
      );
      return expectText(fetch(`http://${server?.ips[0]}`), 'hello from server');
    },
  },
  {
    name: 'POST',
    run: () =>
      expectText(
        fetch(`${SERVER}/echo`, { method: 'POST', body: 'ping' }),
        'ping',
      ),
  },
  {
    name: '5 MB response',
    run: async () => {
      const body = await (await fetch(`${SERVER}/large`)).arrayBuffer();
      return expect(body.byteLength, 5 * 1024 * 1024);
    },
  },
  {
    name: '20 requests at once',
    run: async () => {
      const responses = await Promise.all(
        Array.from({ length: 20 }, () => fetch(SERVER)),
      );
      return expect(responses.filter((r) => r.ok).length, 20);
    },
  },
  {
    name: 'XMLHttpRequest',
    run: async () => expect(await xhr(SERVER), 'hello from server'),
  },
  {
    name: 'public https',
    run: async () => expect((await fetch('https://example.com')).status, 200),
  },
  {
    name: 'unused tailnet IP fails',
    run: async () => {
      try {
        const response = await fetch('http://100.99.98.97');
        return expect(response.ok, false);
      } catch {
        return 'rejected';
      }
    },
  },
];

export type CheckResult = {
  name: string;
  ok: boolean;
  detail: string;
  ms: number;
};

export async function runChecks(
  onResult: (result: CheckResult) => void,
): Promise<void> {
  for (const { name, run } of checks) {
    const started = Date.now();
    const result = await run().then(
      (detail) => ({ ok: true, detail }),
      (error) => ({ ok: false, detail: String(error) }),
    );
    onResult({ name, ...result, ms: Date.now() - started });
  }
}

async function expectText(request: Promise<Response>, want: string) {
  return expect(await (await request).text(), want);
}

function expect<T>(got: T, want: T): string {
  if (got !== want) {
    throw new Error(`got ${got}, want ${want}`);
  }
  return String(got);
}

function xhr(url: string): Promise<string> {
  return new Promise((resolve, reject) => {
    const request = new XMLHttpRequest();
    request.onload = () => resolve(request.responseText);
    request.onerror = () => reject(new Error('XHR failed'));
    request.open('GET', url);
    request.send();
  });
}
