package tsnetcore

import (
	"net"
	"strconv"
	"strings"

	"tailscale.com/net/netmon"
)

// InterfaceProvider lists the device's network interfaces. Android denies apps the netlink socket
// Go uses for that, so the host app answers from java.net.NetworkInterface instead, the same way
// Tailscale's own Android app does.
type InterfaceProvider interface {
	// Interfaces returns one interface per line:
	// name|index|mtu|up|loopback|pointToPoint|multicast|addr/prefix,...
	Interfaces() string
}

// SetInterfaceProvider makes the node ask p for the network interfaces. Call it before Start.
func SetInterfaceProvider(p InterfaceProvider) {
	netmon.RegisterInterfaceGetter(func() ([]netmon.Interface, error) {
		return parseInterfaces(p.Interfaces()), nil
	})
}

func parseInterfaces(spec string) []netmon.Interface {
	var list []netmon.Interface
	for line := range strings.SplitSeq(strings.TrimSpace(spec), "\n") {
		fields := strings.Split(line, "|")
		if len(fields) != 8 {
			continue
		}
		index, _ := strconv.Atoi(fields[1])
		mtu, _ := strconv.Atoi(fields[2])

		var flags net.Flags
		for i, flag := range []net.Flags{net.FlagUp, net.FlagLoopback, net.FlagPointToPoint, net.FlagMulticast} {
			if fields[3+i] == "1" {
				flags |= flag
			}
		}

		var addrs []net.Addr
		for addr := range strings.SplitSeq(fields[7], ",") {
			if ip, ipnet, err := net.ParseCIDR(addr); err == nil {
				addrs = append(addrs, &net.IPNet{IP: ip, Mask: ipnet.Mask})
			}
		}

		list = append(list, netmon.Interface{
			Interface: &net.Interface{Index: index, MTU: mtu, Name: fields[0], Flags: flags},
			AltAddrs:  addrs,
		})
	}
	return list
}
