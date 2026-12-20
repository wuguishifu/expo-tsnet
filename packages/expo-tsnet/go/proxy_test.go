package tsnetcore

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestDirectRequests(t *testing.T) {
	var gotHeader http.Header
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header
		b, _ := io.ReadAll(r.Body)
		w.Write(append([]byte("echo "), b...))
	}))
	defer origin.Close()

	res, err := proxyClient(t).Post(origin.URL, "text/plain", strings.NewReader("hi"))
	if err != nil {
		t.Fatal(err)
	}
	if got := body(t, res); got != "echo hi" {
		t.Errorf("got %q", got)
	}
	for _, name := range []string{"Proxy-Authorization", "X-Forwarded-For"} {
		if v := gotHeader.Get(name); v != "" {
			t.Errorf("the origin saw %s: %q", name, v)
		}
	}
}

func TestRequiresPassword(t *testing.T) {
	for _, password := range []string{"", "wrong"} {
		_, res := connect(t, "127.0.0.1:1", password)
		if res.StatusCode != http.StatusProxyAuthRequired || res.Header.Get("Proxy-Authenticate") == "" {
			t.Errorf("password %q: got %s", password, res.Status)
		}
	}
	// The right one gets as far as dialing.
	if _, res := connect(t, "127.0.0.1:1", ProxyPassword()); res.StatusCode != http.StatusBadGateway {
		t.Errorf("right password: got %s", res.Status)
	}
}

func TestListenerComesBack(t *testing.T) {
	p, err := newProxy()
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	if !p.answers() {
		t.Fatal("doesn't answer to begin with")
	}

	p.mu.Lock()
	p.ln.Close()
	p.mu.Unlock()
	deadline := time.Now().Add(5 * time.Second)
	for !p.answers() {
		if time.Now().After(deadline) {
			t.Fatal("never came back on the same port")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestNotStarted(t *testing.T) {
	began := time.Now()
	res, err := proxyClient(t).Get("http://server.example.ts.net")
	if err != nil {
		t.Fatal(err)
	}
	body(t, res)
	if res.StatusCode != http.StatusServiceUnavailable || res.Header.Get(errorHeader) != stateStopped {
		t.Errorf("got %s, %s: %q", res.Status, errorHeader, res.Header.Get(errorHeader))
	}
	if took := time.Since(began); took < startGrace || took > startGrace+2*time.Second {
		t.Errorf("failed after %v, want the %v grace period", took, startGrace)
	}
}

func TestRouting(t *testing.T) {
	for host, want := range map[string]bool{
		"server":             true,
		"server.foo.ts.net":  true,
		"SERVER.foo.TS.net.": true,
		"example.com":        false,
		"ts.net.example.com": false,
	} {
		if got := isTailnetName(host); got != want {
			t.Errorf("isTailnetName(%q) = %v", host, got)
		}
	}

	routes, err := parseSubnetRoutes([]string{"10.1.2.3/16"})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	subnets = routes
	mu.Unlock()
	t.Cleanup(func() { mu.Lock(); subnets = nil; mu.Unlock() })
	for ip, want := range map[string]bool{
		"100.64.0.1":        true,
		"::ffff:100.64.0.1": true,
		"fd7a:115c:a1e0::1": true,
		"10.1.200.1":        true,
		"10.2.0.1":          false,
		"192.168.1.1":       false,
		"1.1.1.1":           false,
	} {
		if got := isTailnetIP(netip.MustParseAddr(ip)); got != want {
			t.Errorf("isTailnetIP(%s) = %v", ip, got)
		}
	}
}

func TestPublicNameForTailnetAddress(t *testing.T) {
	real := lookupIP
	t.Cleanup(func() { lookupIP = real })
	lookupIP = func(_ context.Context, host string) ([]netip.Addr, error) {
		if host == "missing.example.com" {
			return nil, errors.New("no such host")
		}
		return []netip.Addr{netip.MustParseAddr("100.64.0.9")}, nil
	}

	var notConnected *notConnectedError
	if _, err := dial(t.Context(), "tcp", "private.example.com:443"); !errors.As(err, &notConnected) {
		t.Errorf("didn't go to the tailnet: %v", err)
	}
	if _, err := dial(t.Context(), "tcp", "missing.example.com:443"); err == nil || errors.As(err, &notConnected) {
		t.Errorf("want the DNS error, got %v", err)
	}
}

func TestParseInterfaces(t *testing.T) {
	got := parseInterfaces("wlan0|12|1500|1|0|0|1|192.168.1.5/24,fe80::1/64\nnonsense\nlo|1|65536|1|1|0|0|127.0.0.1/8")
	if len(got) != 2 || got[0].Name != "wlan0" || got[0].MTU != 1500 || len(got[0].AltAddrs) != 2 || !got[1].IsLoopback() {
		t.Errorf("got %+v", got)
	}
}
