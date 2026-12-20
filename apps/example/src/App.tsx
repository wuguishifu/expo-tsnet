import * as Tsnet from '@wuguishifu/expo-tsnet';
import { StatusBar } from 'expo-status-bar';
import * as WebBrowser from 'expo-web-browser';
import { type ReactNode, useEffect, useState } from 'react';
import {
  Button,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  useColorScheme,
  View,
} from 'react-native';
import { SafeAreaProvider, SafeAreaView } from 'react-native-safe-area-context';

import { autoCheck } from './auto-check';
import { type CheckResult, runChecks } from './checks';

export function App() {
  const dark = useColorScheme() === 'dark';
  const { state } = Tsnet.useTailnet();

  useEffect(() => {
    if (process.env.EXPO_PUBLIC_AUTO_CHECK) {
      void autoCheck();
    }
  }, []);

  return (
    <SafeAreaProvider>
      <SafeAreaView
        style={[styles.screen, { backgroundColor: dark ? '#000' : '#f2f2f7' }]}
      >
        <StatusBar style="auto" />
        <ScrollView
          contentContainerStyle={styles.content}
          keyboardShouldPersistTaps="handled"
        >
          <Connection />
          {state === 'running' && (
            <>
              <Request />
              <Peers />
              <Checks />
            </>
          )}
          <Logs />
        </ScrollView>
      </SafeAreaView>
    </SafeAreaProvider>
  );
}

function Connection() {
  const { state, authUrl, self, error } = Tsnet.useTailnet();
  return (
    <Section title="Connection">
      <Line>{state}</Line>
      {error && <Line>{error}</Line>}
      {self && <Line>{`${self.dnsName}\n${self.ips.join('\n')}`}</Line>}
      {authUrl && (
        <Button
          title="Log in"
          onPress={() => WebBrowser.openBrowserAsync(authUrl)}
        />
      )}
      {state === 'running' && (
        <Button title="Log out" onPress={() => Tsnet.logout()} />
      )}
    </Section>
  );
}

function Request() {
  const [url, setUrl] = useState('http://');
  const [result, setResult] = useState<string>();

  const send = async () => {
    setResult('…');
    const started = Date.now();
    try {
      const response = await fetch(url);
      const body = await response.text();
      setResult(
        `${response.status} in ${Date.now() - started}ms\n${body.slice(0, 500)}`,
      );
    } catch (error) {
      setResult(String(error));
    }
  };

  return (
    <Section title="Request">
      <TextInput
        style={[styles.input, { color: useTextColor() }]}
        value={url}
        onChangeText={setUrl}
        onSubmitEditing={send}
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="url"
      />
      <Button title="Fetch" onPress={send} />
      {result && <Line>{result}</Line>}
    </Section>
  );
}

function Peers() {
  const [peers, setPeers] = useState<Tsnet.TailnetPeer[]>([]);
  const refresh = () => Tsnet.getPeers().then(setPeers, console.error);
  useEffect(() => {
    void refresh();
  }, []);

  return (
    <Section title="Peers">
      {peers.map((peer) => (
        <Line key={peer.dnsName}>
          {`${peer.online ? '●' : '○'} ${peer.hostName}  ${peer.ips[0]}`}
        </Line>
      ))}
      <Button title="Refresh" onPress={refresh} />
    </Section>
  );
}

function Checks() {
  const [results, setResults] = useState<CheckResult[]>([]);
  return (
    <Section title="Checks (needs dev-tailnet)">
      {results.map(({ name, ok, detail, ms }) => (
        <Line
          key={name}
        >{`${ok ? '✓' : '✗'} ${name}: ${detail} (${ms}ms)`}</Line>
      ))}
      <Button
        title="Run checks"
        onPress={() => {
          setResults([]);
          void runChecks((result) => setResults((all) => [...all, result]));
        }}
      />
    </Section>
  );
}

function Logs() {
  const [logs, setLogs] = useState<string>();
  return (
    <Section title="Logs">
      <Button title="Show logs" onPress={() => setLogs(Tsnet.getLogs())} />
      {logs && <Line>{logs.split('\n').slice(-60).join('\n')}</Line>}
    </Section>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  const dark = useColorScheme() === 'dark';
  return (
    <View>
      <Text style={styles.title}>{title}</Text>
      <View
        style={[styles.card, { backgroundColor: dark ? '#1c1c1e' : '#fff' }]}
      >
        {children}
      </View>
    </View>
  );
}

function Line({ children }: { children: string }) {
  return (
    <Text selectable style={{ color: useTextColor() }}>
      {children}
    </Text>
  );
}

function useTextColor() {
  return useColorScheme() === 'dark' ? '#fff' : '#000';
}

const styles = StyleSheet.create({
  screen: { flex: 1 },
  content: { padding: 16, gap: 20 },
  title: { color: '#8e8e93', marginBottom: 6, marginLeft: 12 },
  card: { borderRadius: 12, padding: 14, gap: 10 },
  input: {
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: '#8e8e93',
    borderRadius: 8,
    padding: 10,
  },
});
