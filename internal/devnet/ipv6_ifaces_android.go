package devnet

import (
	"net"

	"github.com/oboo/moho/internal/droidtv"
)

// publicIPv6Ifaces is the current network's interface, if it has a public
// IPv6 address. ConnectivityManager says: Android 11 and later refuse apps
// the netlink request of Go's net.Interfaces (#718).
func publicIPv6Ifaces() []ipv6Iface {
	d, err := droidtv.NewDevice()
	if err != nil {
		return nil
	}
	l := d.LinkIPv6()
	var addrs []net.Addr
	for _, a := range l.Addrs {
		addrs = append(addrs, &net.IPNet{IP: net.ParseIP(a)})
	}
	public := publicIPv6(addrs)
	if len(public) == 0 {
		return nil
	}
	return []ipv6Iface{{Name: l.Iface, Addrs: public}}
}
