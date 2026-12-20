package tsnetcore

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"tailscale.com/net/netns"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/logger"
)

const testDomain = "tailnet.example.com"

// startControl runs a Tailscale control server and DERP relay on localhost.
func startControl(t *testing.T) *testcontrol.Server {
	t.Helper()
	netns.SetEnabled(false)
	t.Cleanup(func() { netns.SetEnabled(true) })
	control := &testcontrol.Server{
		DERPMap:        integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1"),
		DNSConfig:      &tailcfg.DNSConfig{Proxied: true},
		MagicDNSDomain: testDomain,
		Logf:           logger.Discard,
	}
	control.HTTPTestServer = httptest.NewServer(control)
	t.Cleanup(control.HTTPTestServer.Close)
	return control
}

// startPeer adds another device to the tailnet, serving "hello from <name>" on port 80.
func startPeer(t *testing.T, control *testcontrol.Server, name string) (ip string) {
	t.Helper()
	s := &tsnet.Server{Dir: t.TempDir(), Hostname: name, ControlURL: control.BaseURL(), Ephemeral: true, Logf: logger.Discard, UserLogf: logger.Discard}
	t.Cleanup(func() { s.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	st, err := s.Up(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := s.Listen("tcp", ":80")
	if err != nil {
		t.Fatal(err)
	}
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "hello from %s", name)
	}))
	return st.TailscaleIPs[0].String()
}

func start(t *testing.T, cfg config) {
	t.Helper()
	if cfg.Dir == "" {
		cfg.Dir = t.TempDir()
	}
	if cfg.Hostname == "" {
		cfg.Hostname = "app"
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := Start(string(b)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Stop)
}

func currentStatus(t *testing.T) status {
	t.Helper()
	var s status
	if err := json.Unmarshal([]byte(Status()), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func waitForState(t *testing.T, state string) status {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		s := currentStatus(t)
		if s.State == state {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("still %+v, want %s; logs:\n%s", s, state, Logs())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// proxyClient sends every request through the proxy, plain http included.
func proxyClient(t *testing.T) *http.Client {
	t.Helper()
	if err := StartProxy(); err != nil {
		t.Fatal(err)
	}
	proxyURL := &url.URL{
		Scheme: "http",
		User:   url.UserPassword(ProxyUsername(), ProxyPassword()),
		Host:   net.JoinHostPort("127.0.0.1", strconv.Itoa(ProxyPort())),
	}
	transport := &http.Transport{Proxy: http.ProxyURL(proxyURL)}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport, Timeout: 40 * time.Second}
}

// connect opens a CONNECT tunnel to addr, the way iOS sends everything.
func connect(t *testing.T, addr, password string) (net.Conn, *http.Response) {
	t.Helper()
	if err := StartProxy(); err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(ProxyPort())))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: addr}, Host: addr, Header: http.Header{}}
	if password != "" {
		r := &http.Request{Header: http.Header{}}
		r.SetBasicAuth(ProxyUsername(), password)
		req.Header.Set("Proxy-Authorization", r.Header.Get("Authorization"))
	}
	if err := req.Write(conn); err != nil {
		t.Fatal(err)
	}
	res, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		t.Fatal(err)
	}
	return conn, res
}

func body(t *testing.T, res *http.Response) string {
	t.Helper()
	defer res.Body.Close()
	var b strings.Builder
	if _, err := io.Copy(&b, res.Body); err != nil {
		t.Fatal(err)
	}
	return b.String()
}
