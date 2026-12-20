package tsnetcore

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"tailscale.com/net/tsaddr"
)

const (
	// startGrace is how long a request made before Start waits for it, so apps don't have to order
	// their first request after it.
	startGrace = 2 * time.Second
	// connectTimeout bounds waiting for the node plus connecting to the destination.
	connectTimeout = 30 * time.Second
)

// notConnectedError means a destination is on the tailnet but the node can't reach it right now.
type notConnectedError struct {
	state string
}

func (e *notConnectedError) Error() string {
	return fmt.Sprintf("the tailnet isn't connected (%s)", e.state)
}

type subnetRoutes []netip.Prefix

func parseSubnetRoutes(specs []string) (subnetRoutes, error) {
	var routes subnetRoutes
	for _, spec := range specs {
		prefix, err := netip.ParsePrefix(spec)
		if err != nil {
			return nil, fmt.Errorf("invalid subnet route %q: expected a CIDR like 10.0.0.0/8", spec)
		}
		routes = append(routes, prefix.Masked())
	}
	return routes, nil
}

func (r subnetRoutes) contains(ip netip.Addr) bool {
	for _, prefix := range r {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

// Dial connects to addr over the tailnet. It's for other Go packages bound into the same binary;
// gomobile leaves it out of the generated API.
func Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	return dialTailnet(ctx, network, addr)
}

// dial connects to addr over the tailnet if it's a tailnet destination, and over the regular
// network otherwise.
func dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	var direct net.Dialer

	if ip, err := netip.ParseAddr(host); err == nil {
		if isTailnetIP(ip) {
			return dialTailnet(ctx, network, addr)
		}
		return direct.DialContext(ctx, network, addr)
	}
	if isLocalhost(host) {
		return direct.DialContext(ctx, network, addr)
	}
	if isTailnetName(host) {
		return dialTailnet(ctx, network, addr)
	}

	// A public DNS record can point at a tailnet address, which the regular network can't reach.
	ips, err := lookupIP(ctx, host)
	if err != nil {
		// The name may only exist on the tailnet, e.g. under a self-hosted control server's domain
		// that isn't known until the node connects.
		if settlesRunning(ctx) && isTailnetName(host) {
			return dialTailnet(ctx, network, addr)
		}
		return nil, err
	}
	for _, ip := range ips {
		if isTailnetIP(ip) {
			return dialTailnet(ctx, network, net.JoinHostPort(ip.String(), port))
		}
	}
	return direct.DialContext(ctx, network, addr)
}

// dialTailnet connects to addr through the node, waiting for it first if it's still starting.
func dialTailnet(ctx context.Context, network, addr string) (net.Conn, error) {
	if err := waitRunning(ctx); err != nil {
		return nil, err
	}
	n, err := currentNode()
	if err != nil {
		return nil, &notConnectedError{stateStopped}
	}
	dialer := n.server.Sys().Dialer.Get()
	target, viaTailnet, err := dialer.UserDialPlan(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	// Without a device to send it to, tsnet would put this on the regular network, where whoever
	// has that address there would receive it.
	if !viaTailnet && isTailnetIP(target.Addr()) {
		return nil, fmt.Errorf("no device on the tailnet serves %s", addr)
	}
	return dialer.UserDial(ctx, network, target.String())
}

// waitRunning returns once the node is connected, or with an error as soon as it's clear that it
// won't be without the user doing something.
func waitRunning(ctx context.Context) error {
	grace := time.NewTimer(startGrace)
	defer grace.Stop()
	graceOver := false
	for {
		mu.Lock()
		state, wait := last.State, changed
		mu.Unlock()
		switch {
		case state == stateRunning:
			return nil
		case state == stateStarting:
		case state == stateStopped && !graceOver:
		default:
			return &notConnectedError{state}
		}
		select {
		case <-wait:
		case <-grace.C:
			graceOver = true
		case <-ctx.Done():
			return errors.Join(&notConnectedError{state}, ctx.Err())
		}
	}
}

// settlesRunning waits for a node that's starting and reports whether it connected.
func settlesRunning(ctx context.Context) bool {
	mu.Lock()
	state := last.State
	mu.Unlock()
	return (state == stateStarting || state == stateRunning) && waitRunning(ctx) == nil
}

func isTailnetIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if tsaddr.IsTailscaleIP(ip) {
		return true
	}
	mu.Lock()
	defer mu.Unlock()
	return subnets.contains(ip)
}

func isLocalhost(host string) bool {
	host = trimDot(strings.ToLower(host))
	return host == "localhost" || strings.HasSuffix(host, ".localhost")
}

// isTailnetName reports whether host is a MagicDNS name: under .ts.net or the tailnet's own domain,
// or a short name without dots.
func isTailnetName(host string) bool {
	host = trimDot(strings.ToLower(host))
	if !strings.Contains(host, ".") || strings.HasSuffix(host, ".ts.net") {
		return true
	}
	mu.Lock()
	defer mu.Unlock()
	return dnsSuffix != "" && strings.HasSuffix(host, "."+strings.ToLower(trimDot(dnsSuffix)))
}

// lookupIP is a variable so tests can replace DNS.
var lookupIP = func(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

func trimDot(name string) string { return strings.TrimSuffix(name, ".") }
