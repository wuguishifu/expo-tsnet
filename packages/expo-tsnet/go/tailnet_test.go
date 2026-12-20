package tsnetcore

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestReachesTailnet(t *testing.T) {
	control := startControl(t)
	ip := startPeer(t, control, "server")
	client := proxyClient(t)
	start(t, config{ControlURL: control.BaseURL()})

	// Sent while the node is still starting, so the proxy has to hold it.
	for _, host := range []string{"server", "server." + testDomain, ip} {
		res, err := client.Get("http://" + host)
		if err != nil {
			t.Fatalf("%s: %v\n%s", host, err, Logs())
		}
		if got := body(t, res); got != "hello from server" {
			t.Errorf("%s: got %d %q", host, res.StatusCode, got)
		}
	}

	s := waitForState(t, stateRunning)
	if s.Self == nil || s.Self.DNSName != "app."+testDomain || len(s.Self.IPs) == 0 {
		t.Errorf("self = %+v", s.Self)
	}

	peersJSON, err := Peers()
	if err != nil {
		t.Fatal(err)
	}
	var peers []peer
	if err := json.Unmarshal([]byte(peersJSON), &peers); err != nil {
		t.Fatal(err)
	}
	if len(peers) != 1 || peers[0].HostName != "server" {
		t.Errorf("peers = %+v", peers)
	}
}

// What an app's own Go packages use.
func TestDialForExtensions(t *testing.T) {
	control := startControl(t)
	startPeer(t, control, "server")
	if dir := StateDir(); dir != "" {
		t.Errorf("StateDir before Start = %q", dir)
	}
	dir := t.TempDir()
	start(t, config{ControlURL: control.BaseURL(), Dir: dir})
	if got := StateDir(); got != dir {
		t.Errorf("StateDir = %q, want %q", got, dir)
	}

	client := &http.Client{Transport: &http.Transport{DialContext: Dial, DisableKeepAlives: true}}
	res, err := client.Get("http://server")
	if err != nil {
		t.Fatal(err)
	}
	if got := body(t, res); got != "hello from server" {
		t.Errorf("got %q", got)
	}
}

func TestReachesTailnetThroughTunnel(t *testing.T) {
	control := startControl(t)
	startPeer(t, control, "server")
	start(t, config{ControlURL: control.BaseURL()})

	if err := StartProxy(); err != nil {
		t.Fatal(err)
	}
	conn, res := connect(t, "server:80", ProxyPassword())
	if res.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT: %s", res.Status)
	}
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	req, _ := http.NewRequest("GET", "http://server/", nil)
	req.Close = true
	if err := req.Write(conn); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	buf := make([]byte, 1024)
	for {
		n, err := conn.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	if !strings.HasSuffix(b.String(), "hello from server") {
		t.Errorf("got %q", b.String())
	}
}

type recorder struct {
	mu   sync.Mutex
	seen []string
}

func (r *recorder) OnStatus(s string) {
	var st status
	json.Unmarshal([]byte(s), &st)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, st.State)
}

func (r *recorder) saw(state string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.seen {
		if s == state {
			return true
		}
	}
	return false
}

func TestInteractiveLogin(t *testing.T) {
	control := startControl(t)
	control.RequireAuth = true
	client := proxyClient(t)
	rec := &recorder{}
	SetStatusListener(rec)
	t.Cleanup(func() { SetStatusListener(nil) })
	dir := t.TempDir()
	start(t, config{ControlURL: control.BaseURL(), Dir: dir})

	s := waitForState(t, stateNeedsLogin)
	if s.AuthURL == "" {
		t.Fatal("needsLogin without a URL")
	}

	// Nobody is logged in, so tailnet requests fail now rather than time out.
	began := time.Now()
	res, err := client.Get("http://server")
	if err != nil {
		t.Fatal(err)
	}
	body(t, res)
	if res.StatusCode != http.StatusServiceUnavailable || res.Header.Get(errorHeader) != stateNeedsLogin {
		t.Errorf("got %s, %s: %q", res.Status, errorHeader, res.Header.Get(errorHeader))
	}
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("took %v to fail", took)
	}

	if !control.CompleteAuth(s.AuthURL) {
		t.Fatal("control didn't recognize the login URL")
	}
	loggedIn := waitForState(t, stateRunning)
	if loggedIn.AuthURL != "" {
		t.Errorf("still has a login URL: %+v", loggedIn)
	}

	// The login is on disk, so a restart comes back as the same device.
	Stop()
	if s := currentStatus(t); s.State != stateStopped {
		t.Errorf("after Stop: %+v", s)
	}
	nodes := control.NumNodes()
	start(t, config{ControlURL: control.BaseURL(), Dir: dir})
	if again := waitForState(t, stateRunning); !reflect.DeepEqual(again.Self, loggedIn.Self) {
		t.Errorf("came back as %+v, was %+v", again.Self, loggedIn.Self)
	}
	if n := control.NumNodes(); n != nodes {
		t.Errorf("restarting went from %d devices to %d", nodes, n)
	}

	if err := Logout(); err != nil {
		t.Fatal(err)
	}
	if again := waitForState(t, stateNeedsLogin); again.AuthURL == "" || again.AuthURL == s.AuthURL {
		t.Errorf("after logout: %+v", again)
	} else if !control.CompleteAuth(again.AuthURL) {
		t.Error("control didn't recognize the second login URL")
	}
	waitForState(t, stateRunning)

	for _, state := range []string{stateStarting, stateNeedsLogin, stateRunning} {
		if !rec.saw(state) {
			t.Errorf("the listener never saw %s: %v", state, rec.seen)
		}
	}
}

func TestAuthKey(t *testing.T) {
	control := startControl(t)
	control.RequireAuthKey = "tskey-auth-right"

	start(t, config{ControlURL: control.BaseURL(), AuthKey: "tskey-auth-right"})
	waitForState(t, stateRunning)
	Stop()

	start(t, config{ControlURL: control.BaseURL(), AuthKey: "tskey-auth-wrong"})
	if s := waitForState(t, stateNeedsLogin); s.Error == "" {
		t.Errorf("no error for a bad auth key: %+v", s)
	}
}

func TestLogoutDropsAuthKey(t *testing.T) {
	control := startControl(t)
	control.RequireAuthKey = "tskey-auth-right"
	cfg := config{ControlURL: control.BaseURL(), AuthKey: "tskey-auth-right", Dir: t.TempDir()}
	start(t, cfg)
	waitForState(t, stateRunning)

	if err := Logout(); err != nil {
		t.Fatal(err)
	}
	waitForState(t, stateNeedsLogin)

	// The same options still count as the same node.
	start(t, cfg)
}

func TestUnknownTailnetAddressStaysOffTheNetwork(t *testing.T) {
	control := startControl(t)
	client := proxyClient(t)
	start(t, config{ControlURL: control.BaseURL(), SubnetRoutes: []string{"192.0.2.0/24"}})
	waitForState(t, stateRunning)

	for _, host := range []string{"100.99.98.97", "192.0.2.1"} {
		res, err := client.Get("http://" + host)
		if err != nil {
			t.Fatal(err)
		}
		if got := body(t, res); res.StatusCode != http.StatusBadGateway || !strings.Contains(got, "no device on the tailnet") {
			t.Errorf("%s: got %s %q", host, res.Status, got)
		}
	}
}

func TestStartTwice(t *testing.T) {
	control := startControl(t)
	dir := t.TempDir()
	start(t, config{ControlURL: control.BaseURL(), Dir: dir})
	start(t, config{ControlURL: control.BaseURL(), Dir: dir})

	b, _ := json.Marshal(config{ControlURL: control.BaseURL(), Dir: dir, Hostname: "other"})
	if err := Start(string(b)); err == nil {
		t.Error("starting again with another hostname succeeded")
	}
}

func TestInvalidConfig(t *testing.T) {
	for _, cfg := range []string{"", "{}", `{"dir":"/tmp/x","subnetRoutes":["10.0.0.0"]}`} {
		if err := Start(cfg); err == nil {
			Stop()
			t.Errorf("Start(%q) succeeded", cfg)
		}
	}
}
