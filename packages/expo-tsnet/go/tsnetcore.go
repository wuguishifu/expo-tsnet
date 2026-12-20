// Package tsnetcore embeds a userspace Tailscale node (tsnet) in a mobile app and serves a
// localhost HTTP proxy in front of it. The app's HTTP clients point at the proxy, which sends
// tailnet destinations through the node and everything else over the regular network.
//
// The API is bound with gomobile, so only strings, numbers, bools, errors and interfaces made of
// those cross it. Structured values travel as JSON.
package tsnetcore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/envknob"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tsnet"
)

// Node states, as reported in status.State.
const (
	stateStopped          = "stopped"
	stateStarting         = "starting"
	stateNeedsLogin       = "needsLogin"
	stateNeedsMachineAuth = "needsMachineAuth"
	stateRunning          = "running"
)

// StatusListener receives the node's status, as JSON, every time it changes.
type StatusListener interface {
	OnStatus(status string)
}

type config struct {
	// Dir is a writable directory that outlives the process. The node's keys live there.
	Dir          string   `json:"dir"`
	Hostname     string   `json:"hostname"`
	AuthKey      string   `json:"authKey"`
	ControlURL   string   `json:"controlUrl"`
	Ephemeral    bool     `json:"ephemeral"`
	SubnetRoutes []string `json:"subnetRoutes"`
	// DisableLogUpload stops tsnet from sending its logs to Tailscale.
	DisableLogUpload bool `json:"disableLogUpload"`
}

type selfStatus struct {
	HostName string   `json:"hostName"`
	DNSName  string   `json:"dnsName"`
	IPs      []string `json:"ips"`
}

type status struct {
	State   string      `json:"state"`
	AuthURL string      `json:"authUrl,omitempty"`
	Self    *selfStatus `json:"self,omitempty"`
	Error   string      `json:"error,omitempty"`
}

type node struct {
	config config
	server *tsnet.Server
	client *local.Client
	cancel context.CancelFunc
	// watching is closed once the status watcher has returned.
	watching chan struct{}
	// loginRequested is whether a login URL has been asked for since the node last connected. Only
	// the status watcher uses it.
	loginRequested bool
}

var (
	// lifecycleMu serializes Start and Stop, which are too slow to hold mu for.
	lifecycleMu sync.Mutex

	mu      sync.Mutex
	current *node
	last    = status{State: stateStopped}
	// changed is closed, and replaced, every time last changes.
	changed     = make(chan struct{})
	dnsSuffix   string
	subnets     subnetRoutes
	listener    StatusListener
	listenerSeq sync.Mutex
)

var errNotStarted = errors.New("the tailnet node isn't started")

// SetStatusListener replaces the listener. It is called from background goroutines, one call at a
// time, with the latest status.
func SetStatusListener(l StatusListener) {
	mu.Lock()
	listener = l
	mu.Unlock()
}

// Start brings up the node. It returns once the node is initialized; connecting, and logging in if
// nobody is, carries on in the background and is reported to the status listener. Starting a
// running node with the same config does nothing.
func Start(configJSON string) error {
	var cfg config
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}
	if cfg.Dir == "" {
		return errors.New("invalid config: dir is required")
	}
	routes, err := parseSubnetRoutes(cfg.SubnetRoutes)
	if err != nil {
		return err
	}

	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()

	mu.Lock()
	running := current
	mu.Unlock()
	if running != nil {
		if reflect.DeepEqual(running.config, cfg) {
			return nil
		}
		return errors.New("the node is already started with different options; stop it first")
	}

	// Requests made from here on wait for the node instead of failing.
	mu.Lock()
	subnets = routes
	setStatusLocked(status{State: stateStarting})
	mu.Unlock()

	return launch(cfg, cfg.AuthKey)
}

// launch starts a node and makes it the current one. The caller holds lifecycleMu.
func launch(cfg config, authKey string) error {
	n, err := newNode(cfg, authKey)
	if err != nil {
		mu.Lock()
		setStatusLocked(status{State: stateStopped, Error: err.Error()})
		mu.Unlock()
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	n.cancel = cancel
	mu.Lock()
	current = n
	mu.Unlock()
	go func() {
		defer close(n.watching)
		n.watch(ctx)
	}()
	return nil
}

func newNode(cfg config, authKey string) (*node, error) {
	// App sandboxes have no $HOME or $TMPDIR for logpolicy to find a directory with, and it panics
	// without one.
	logsDir := filepath.Join(cfg.Dir, "logs")
	if err := os.MkdirAll(logsDir, 0o700); err != nil {
		return nil, err
	}
	os.Setenv("TS_LOGS_DIR", logsDir)
	if cfg.DisableLogUpload {
		envknob.SetNoLogsNoSupport()
	}

	server := &tsnet.Server{
		Dir:        cfg.Dir,
		Hostname:   cfg.Hostname,
		AuthKey:    authKey,
		ControlURL: cfg.ControlURL,
		Ephemeral:  cfg.Ephemeral,
		Logf:       logf,
		UserLogf:   logf,
	}
	if err := server.Start(); err != nil {
		return nil, err
	}
	client, err := server.LocalClient()
	if err != nil {
		server.Close()
		return nil, err
	}
	return &node{
		config:   cfg,
		server:   server,
		client:   client,
		watching: make(chan struct{}),
		// tsnet asks for one itself as it starts.
		loginRequested: true,
	}, nil
}

// Stop disconnects the node. Its login stays on disk, so the next Start reconnects. The proxy keeps
// running, since the app's other requests go through it too.
func Stop() {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()
	shutdown(stateStopped)
}

// shutdown closes the current node, if there is one, and reports state in its place. The caller
// holds lifecycleMu.
func shutdown(state string) {
	mu.Lock()
	n := current
	current = nil
	mu.Unlock()
	if n == nil {
		return
	}

	n.cancel()
	<-n.watching
	mu.Lock()
	setStatusLocked(status{State: state})
	mu.Unlock()
	n.server.Close()
}

// Login asks for a new login URL, which arrives as the status's authUrl. Start already does this
// when nobody is logged in, so it's only needed to replace a URL that has expired.
func Login() error {
	n, err := currentNode()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return n.client.StartLoginInteractive(ctx)
}

// Logout logs the node out of the tailnet. The status moves to needsLogin, with a URL to log in
// again. The auth key given to Start isn't used again until the next Start.
func Logout() error {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()
	n, err := currentNode()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := n.client.Logout(ctx); err != nil {
		return err
	}
	// Logging out resets the node's preferences, the control server among them, so logging in again
	// needs a node started from the original config.
	shutdown(stateStarting)
	return launch(n.config, "")
}

// Status returns the latest status as JSON.
func Status() string {
	mu.Lock()
	defer mu.Unlock()
	return last.json()
}

// StateDir returns the directory the node keeps its state in, or "" if it isn't started. Other Go
// packages bound into the same binary can keep files there, under a directory of their own.
func StateDir() string {
	n, err := currentNode()
	if err != nil {
		return ""
	}
	return n.config.Dir
}

type peer struct {
	HostName string   `json:"hostName"`
	DNSName  string   `json:"dnsName"`
	OS       string   `json:"os"`
	IPs      []string `json:"ips"`
	Online   bool     `json:"online"`
}

// Peers returns the other devices this node can see, as a JSON array.
func Peers() (string, error) {
	n, err := currentNode()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	st, err := n.client.Status(ctx)
	if err != nil {
		return "", err
	}
	peers := []peer{}
	for _, p := range st.Peer {
		peers = append(peers, peer{
			HostName: p.HostName,
			DNSName:  trimDot(p.DNSName),
			OS:       p.OS,
			IPs:      ipStrings(p),
			Online:   p.Online,
		})
	}
	b, err := json.Marshal(peers)
	return string(b), err
}

// Resume tells the node and the proxy that the app is back in the foreground. The OS may have taken
// their sockets while it was suspended.
func Resume() {
	resumeProxy()
	n, err := currentNode()
	if err != nil {
		return
	}
	sys := n.server.Sys()
	if conn, ok := sys.MagicSock.GetOK(); ok {
		conn.Rebind()
		conn.ReSTUN("app-resumed")
	}
	NetworkChanged()
}

// NetworkChanged makes the node re-read the network interfaces.
func NetworkChanged() {
	n, err := currentNode()
	if err != nil {
		return
	}
	if mon, ok := n.server.Sys().NetMon.GetOK(); ok {
		mon.InjectEvent()
	}
}

func currentNode() (*node, error) {
	mu.Lock()
	defer mu.Unlock()
	if current == nil {
		return nil, errNotStarted
	}
	return current, nil
}

// watch keeps the status up to date until ctx is done.
func (n *node) watch(ctx context.Context) {
	for ctx.Err() == nil {
		if err := n.watchOnce(ctx); err != nil && ctx.Err() == nil {
			logf("node: lost the status stream, retrying: %v", err)
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		}
	}
}

func (n *node) watchOnce(ctx context.Context) error {
	watcher, err := n.client.WatchIPNBus(ctx, ipn.NotifyInitialState)
	if err != nil {
		return err
	}
	defer watcher.Close()

	next := status{State: stateStarting}
	for {
		notify, err := watcher.Next()
		if err != nil {
			return err
		}

		if notify.ErrMessage != nil {
			next.Error = *notify.ErrMessage
			logf("node: %s", next.Error)
		}
		if notify.BrowseToURL != nil {
			next.AuthURL = *notify.BrowseToURL
		}
		if notify.State != nil {
			previous := next.State
			next.State = stateOf(*notify.State)
			if next.State != previous {
				logf("node: %s", next.State)
			}
			switch next.State {
			case stateRunning:
				n.loginRequested = false
			case stateNeedsLogin:
				// tsnet only asks for a login URL when it starts, so after a logout or an expired
				// key it's up to us.
				if !n.loginRequested {
					n.loginRequested = true
					go func() {
						if err := n.client.StartLoginInteractive(ctx); err != nil && ctx.Err() == nil {
							logf("node: couldn't ask for a login URL: %v", err)
						}
					}()
				}
			}
		}

		// The backend passes through NeedsLogin on its way up even with a saved login. It's only
		// real once there's a URL to log in with, or a reason there won't be one.
		reported := next
		if next.State != stateNeedsLogin {
			next.AuthURL, reported.AuthURL = "", ""
		} else if next.AuthURL == "" && next.Error == "" {
			reported.State = stateStarting
		}

		if reported.State == stateRunning {
			next.Error, reported.Error = "", ""
			if notify.State != nil || notify.SelfChange != nil {
				st, err := n.client.StatusWithoutPeers(ctx)
				if err != nil {
					return err
				}
				next.Self = selfOf(st)
				if st.CurrentTailnet != nil {
					mu.Lock()
					dnsSuffix = st.CurrentTailnet.MagicDNSSuffix
					mu.Unlock()
				}
			}
			reported.Self = next.Self
		} else {
			reported.Self = nil
		}

		mu.Lock()
		if ctx.Err() == nil {
			setStatusLocked(reported)
		}
		mu.Unlock()
	}
}

func stateOf(s ipn.State) string {
	switch s {
	case ipn.Running:
		return stateRunning
	case ipn.NeedsLogin, ipn.InUseOtherUser:
		return stateNeedsLogin
	case ipn.NeedsMachineAuth:
		return stateNeedsMachineAuth
	default:
		return stateStarting
	}
}

// setStatusLocked records a new status, wakes the requests waiting on it and tells the listener.
func setStatusLocked(s status) {
	if reflect.DeepEqual(last, s) {
		return
	}
	last = s
	close(changed)
	changed = make(chan struct{})
	go notifyListener()
}

// notifyListener delivers whatever the latest status is by the time it runs, so a burst of changes
// can't arrive out of order.
func notifyListener() {
	listenerSeq.Lock()
	defer listenerSeq.Unlock()
	mu.Lock()
	l, s := listener, last.json()
	mu.Unlock()
	if l != nil {
		l.OnStatus(s)
	}
}

func (s status) json() string {
	b, err := json.Marshal(s)
	if err != nil {
		return `{"state":"stopped"}`
	}
	return string(b)
}

func selfOf(st *ipnstate.Status) *selfStatus {
	if st.Self == nil {
		return nil
	}
	return &selfStatus{HostName: st.Self.HostName, DNSName: trimDot(st.Self.DNSName), IPs: ipStrings(st.Self)}
}

func ipStrings(p *ipnstate.PeerStatus) []string {
	ips := make([]string, len(p.TailscaleIPs))
	for i, ip := range p.TailscaleIPs {
		ips[i] = ip.String()
	}
	return ips
}
