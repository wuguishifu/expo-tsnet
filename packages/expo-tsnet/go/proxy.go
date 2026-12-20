package tsnetcore

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"strconv"
	"sync"
	"time"
)

const (
	proxyUsername = "tsnet"
	// errorHeader carries the node's state on a response the proxy made itself because the tailnet
	// isn't connected.
	errorHeader = "X-Tsnet-State"
)

// proxyServer is a forward HTTP proxy on 127.0.0.1: CONNECT for tunnelled traffic and absolute-URI
// requests for plain http. Every app on the device can reach the port, so it wants a password.
type proxyServer struct {
	port     int
	password string
	server   *http.Server

	mu     sync.Mutex
	ln     net.Listener
	closed bool
}

var (
	proxyMu sync.Mutex
	proxy   *proxyServer
)

// StartProxy starts the proxy if it isn't running. HTTP clients read their proxy settings once, so
// the port and password stay the same for the life of the process.
func StartProxy() error {
	proxyMu.Lock()
	defer proxyMu.Unlock()
	if proxy != nil {
		return nil
	}
	p, err := newProxy()
	if err != nil {
		return err
	}
	proxy = p
	return nil
}

// ProxyPort returns the proxy's port on 127.0.0.1, or 0 before StartProxy.
func ProxyPort() int {
	proxyMu.Lock()
	defer proxyMu.Unlock()
	if proxy == nil {
		return 0
	}
	return proxy.port
}

// ProxyUsername returns the username the proxy expects.
func ProxyUsername() string { return proxyUsername }

// ProxyPassword returns the password the proxy expects, or "" before StartProxy.
func ProxyPassword() string {
	proxyMu.Lock()
	defer proxyMu.Unlock()
	if proxy == nil {
		return ""
	}
	return proxy.password
}

func resumeProxy() {
	proxyMu.Lock()
	p := proxy
	proxyMu.Unlock()
	if p != nil {
		p.resume()
	}
}

func newProxy() (*proxyServer, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}

	p := &proxyServer{port: ln.Addr().(*net.TCPAddr).Port, password: rand.Text(), ln: ln}
	forward := &httputil.ReverseProxy{
		// Proxy requests already carry an absolute URL and the right Host.
		Rewrite: func(*httputil.ProxyRequest) {},
		Transport: &http.Transport{
			DialContext:     dial,
			MaxIdleConns:    64,
			IdleConnTimeout: 90 * time.Second,
			// The app's client negotiates compression itself.
			DisableCompression: true,
		},
		// Stream responses as they arrive.
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			fail(w, r.Method+" "+r.URL.Host, err)
		},
	}
	p.server = &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !p.authorized(r) {
				w.Header().Set("Proxy-Authenticate", `Basic realm="expo-tsnet"`)
				http.Error(w, "proxy authentication required", http.StatusProxyAuthRequired)
				return
			}
			switch {
			case r.Method == http.MethodConnect:
				tunnel(w, r)
			case r.URL.Scheme == "http" && r.URL.Host != "":
				forward.ServeHTTP(w, r)
			default:
				http.Error(w, "expected a proxy request", http.StatusBadRequest)
			}
		}),
	}
	go p.serve(ln)
	return p, nil
}

// serve accepts connections until close. iOS can invalidate a suspended app's listening socket, so
// when one dies it's replaced with another on the same port.
func (p *proxyServer) serve(ln net.Listener) {
	addr := ln.Addr().String()
	for {
		err := p.server.Serve(ln)
		ln.Close()
		for {
			p.mu.Lock()
			if p.closed {
				p.mu.Unlock()
				return
			}
			next, listenErr := net.Listen("tcp", addr)
			if listenErr == nil {
				p.ln, ln = next, next
				p.mu.Unlock()
				logf("proxy: listening again after: %v", err)
				break
			}
			p.mu.Unlock()
			logf("proxy: couldn't listen on %s again: %v", addr, listenErr)
			time.Sleep(time.Second)
		}
	}
}

// resume checks that the listener still answers, and replaces it if it doesn't.
func (p *proxyServer) resume() {
	if p.answers() {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ln.Close()
}

func (p *proxyServer) answers() bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(p.port)), 500*time.Millisecond)
	if err != nil {
		return false
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(time.Second))
	if _, err := io.WriteString(conn, "HEAD / HTTP/1.0\r\n\r\n"); err != nil {
		return false
	}
	_, err = io.ReadFull(conn, make([]byte, 1))
	return err == nil
}

func (p *proxyServer) close() {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	p.server.Close()
}

func (p *proxyServer) authorized(r *http.Request) bool {
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(proxyUsername+":"+p.password))
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("Proxy-Authorization")), []byte(want)) == 1
}

// fail answers a request the proxy couldn't deliver: 503 when the tailnet isn't connected, 502 for
// anything else.
func fail(w http.ResponseWriter, request string, err error) {
	logf("proxy: %s: %v", request, err)
	code := http.StatusBadGateway
	var notConnected *notConnectedError
	if errors.As(err, &notConnected) {
		w.Header().Set(errorHeader, notConnected.state)
		code = http.StatusServiceUnavailable
	}
	http.Error(w, err.Error(), code)
}

func tunnel(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), connectTimeout)
	upstream, err := dial(ctx, "tcp", r.Host)
	cancel()
	if err != nil {
		fail(w, "CONNECT "+r.Host, err)
		return
	}
	defer upstream.Close()

	client, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer client.Close()
	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}

	// Pass each side's end of stream on by itself: a client may finish sending and still be waiting
	// for the rest of the response.
	done := make(chan struct{})
	go func() {
		defer close(done)
		// buffered holds anything the client sent right behind the CONNECT headers.
		io.Copy(upstream, buffered)
		closeWrite(upstream)
	}()
	io.Copy(client, upstream)
	closeWrite(client)
	// The server is finished, so don't wait on a client that keeps its side open.
	client.SetReadDeadline(time.Now().Add(5 * time.Second))
	<-done
}

func closeWrite(conn net.Conn) {
	if c, ok := conn.(interface{ CloseWrite() error }); ok {
		c.CloseWrite()
		return
	}
	conn.Close()
}
