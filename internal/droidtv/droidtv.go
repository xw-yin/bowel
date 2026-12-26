// Package droidtv tells the app what Android device it runs on: whether it
// is a TV, driven with a remote, and the address a phone beside it reaches
// it at. It is a native module, implemented in Kotlin (see AGENTS.md);
// elsewhere its constructor reports errors.ErrUnsupported.
package droidtv

// Device is the Android device the app runs on.
//
//mygo:native
type Device interface {
	// TV reports whether the device is a TV or a TV box: its UI mode is
	// television, or it has the leanback feature, as the Flutter app asked.
	TV() bool
	// LANAddress is the device's IPv4 address on Wi-Fi or Ethernet, never
	// the VPN's or a cellular network's; "" when it is on neither. Android
	// 11 and later refuse apps the netlink request Go's net.Interfaces
	// makes, so ConnectivityManager says.
	LANAddress() string
	// DNSServers are the current network’s resolvers, as seen by the app
	// that the VPN excludes.
	DNSServers() []string
	// LinkIPv6 is the current network's interface and its IPv6 addresses,
	// as seen by the app that the VPN excludes. Go can't list them, as with
	// LANAddress.
	LinkIPv6() Link
	// InstallUpdate opens Android’s confirmation screen for a downloaded update.
	// Only "installer-opened" means it opened. Invalid archives start with "invalid-apk:".
	// When permission is missing, "permission-settings" means Android opened
	// the settings screen; "permission-manual" means the user must open it.
	InstallUpdate(path string) string
}

// Link is a network's interface; both fields are empty with no network.
type Link struct {
	Iface string
	Addrs []string
}
