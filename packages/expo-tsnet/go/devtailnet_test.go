package tsnetcore

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"testing"

	"tailscale.com/net/netns"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/logger"
)

const devControlAddr = "127.0.0.1:8290"

// TestDevTailnet isn't a test: `nx dev-tailnet expo-tsnet` uses it to run a whole tailnet on
// localhost for trying the example app without a Tailscale account. It's written as one because
// Tailscale's test servers can only run inside one.
func TestDevTailnet(t *testing.T) {
	if os.Getenv("DEV_TAILNET") == "" {
		t.Skip("set DEV_TAILNET=1 to run a tailnet until interrupted")
	}
	netns.SetEnabled(false)

	derpMap := integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1")
	control := &testcontrol.Server{
		DERPMap:         derpMap,
		DNSConfig:       &tailcfg.DNSConfig{Proxied: true},
		MagicDNSDomain:  "dev-tailnet.ts.net",
		ExplicitBaseURL: "http://" + devControlAddr,
		RequireAuth:     true,
		AllOnline:       true,
		Logf:            logger.Discard,
	}
	ln, err := net.Listen("tcp", devControlAddr)
	if err != nil {
		t.Fatal(err)
	}
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Opening a login URL logs in, no questions asked.
		if strings.HasPrefix(r.URL.Path, "/auth/") {
			if control.CompleteAuth(r.URL.Path) {
				fmt.Println("logged in:", r.URL.Path)
				io.WriteString(w, "Logged in. You can close this page.")
			} else {
				http.Error(w, "unknown login URL", http.StatusNotFound)
			}
			return
		}
		// The example app's auto-check sends its results here.
		if r.URL.Path == "/report" {
			line, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
			fmt.Printf("[app] %s\n", line)
			return
		}
		control.ServeHTTP(w, r)
	}))

	server := &tsnet.Server{Dir: t.TempDir(), Hostname: "server", ControlURL: control.BaseURL(), Logf: logger.Discard}
	server.UserLogf = func(format string, args ...any) {
		// Log the server in as soon as it has a URL.
		if i := strings.Index(fmt.Sprintf(format, args...), "/auth/"); i >= 0 {
			control.CompleteAuth(fmt.Sprintf(format, args...)[i:])
		}
	}
	defer server.Close()
	if _, err := server.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	web, err := server.Listen("tcp", ":80")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "hello from server") })
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) { io.Copy(w, r.Body) })
	mux.HandleFunc("/large", func(w http.ResponseWriter, r *http.Request) { w.Write(make([]byte, 5<<20)) })
	go http.Serve(web, mux)

	derpPort := derpMap.Regions[1].Nodes[0].DERPPort
	fmt.Printf(`
A tailnet is running, with a device called "server" that answers on http://server.

  Control server: %s
  Android:        adb reverse tcp:8290 tcp:8290 && adb reverse tcp:%d tcp:%d

The tailnet starts from scratch every time, so reinstall the app if it was logged in to the last one.
Press Ctrl+C to stop.
`, control.BaseURL(), derpPort, derpPort)

	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt)
	<-interrupted
}
