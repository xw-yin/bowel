package devnet

import "net"

// DialerBy is a dialer whose connections leave by iface, past the routes of
// a TUN; with no iface, by the system's routes.
func DialerBy(iface string) *net.Dialer {
	d := &net.Dialer{}
	if iface != "" {
		d.Control = bindToIface(iface)
	}
	return d
}
