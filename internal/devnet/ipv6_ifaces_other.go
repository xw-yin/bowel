//go:build !android

package devnet

import "net"

// publicIPv6Ifaces are the interfaces that are up and have a public IPv6
// address. If they can't be read there is nothing to try: IPv4 is what
// works everywhere, so that counts as no IPv6.
func publicIPv6Ifaces() []ipv6Iface {
	all, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []ipv6Iface
	for _, i := range all {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		if public := publicIPv6(addrs); len(public) > 0 {
			out = append(out, ipv6Iface{Name: i.Name, Addrs: public})
		}
	}
	return out
}
