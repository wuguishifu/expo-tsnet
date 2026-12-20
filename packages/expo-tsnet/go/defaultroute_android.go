package tsnetcore

import "tailscale.com/net/netmon"

// SetDefaultRoute records which interface reaches the internet, or "" for none, since the node can't
// read Android's routing table. Follow it with NetworkChanged.
func SetDefaultRoute(interfaceName string) {
	netmon.UpdateLastKnownDefaultRouteInterface(interfaceName)
}
