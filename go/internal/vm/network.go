package vm

import (
	"fmt"
	"net"
	"strings"
)

// HostIPs returns the host's IPv4 addresses.
func HostIPs() ([]string, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, fmt.Errorf("list the host's addresses: %w", err)
	}
	var ips []string
	for _, a := range addrs {
		if ipNet, ok := a.(*net.IPNet); ok && ipNet.IP.To4() != nil {
			ips = append(ips, ipNet.IP.String())
		}
	}
	return ips, nil
}

// HostAddr returns the host address on the Multipass network: the first host address in the /24 of one of
// vmIPs, and that /24's prefix ("192.168.252."). Every VM on the host shares that network.
func HostAddr(vmIPs, hostIPs []string) (addr, prefix string, ok bool) {
	for _, ip := range vmIPs {
		p := prefix24(ip)
		if p == "" {
			continue
		}
		for _, h := range hostIPs {
			if strings.HasPrefix(h, p) {
				return h, p, true
			}
		}
	}
	return "", "", false
}

// HostHasIP reports whether ip is one of hostIPs.
func HostHasIP(ip string, hostIPs []string) bool {
	for _, h := range hostIPs {
		if h == ip {
			return true
		}
	}
	return false
}

// prefix24 returns "a.b.c." for the IPv4 address "a.b.c.d", else "".
func prefix24(ip string) string {
	parsed := net.ParseIP(ip).To4()
	if parsed == nil {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d.", parsed[0], parsed[1], parsed[2])
}
