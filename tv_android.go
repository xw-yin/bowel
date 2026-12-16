//go:build android

package main

import (
	"context"
	"log"
	"net"
	"sync"

	"github.com/oboo/moho/internal/droidtv"
)

var (
	onTV    bool
	tvMu    sync.Mutex
	tvKnown bool
)

func init() {
	osDNS.dhcp = func(context.Context, string) []string {
		d, err := droidtv.NewDevice()
		if err != nil {
			return nil
		}
		return d.DNSServers()
	}
}

// tvMode is whether the device is a TV or a TV box, driven with a remote,
// as the Flutter app told: its UI mode is television, or it has leanback.
// Asked once it answers: a call before the native modules are up says no
// and asks again next time.
func tvMode() bool {
	tvMu.Lock()
	defer tvMu.Unlock()
	if !tvKnown {
		d, err := droidtv.NewDevice()
		if err != nil {
			log.Println("android: no device module yet:", err)
			return false
		}
		onTV, tvKnown = d.TV(), true
	}
	return onTV
}

// lanIPv4 is the device's IPv4 address on Wi-Fi or Ethernet, never the
// VPN's; "" when it is on neither. ConnectivityManager says: Android 11 and
// later refuse apps the netlink request of Go's net.Interfaces.
func lanIPv4() string {
	d, err := droidtv.NewDevice()
	if err != nil {
		return ""
	}
	ip := net.ParseIP(d.LANAddress())
	if ip == nil {
		return ""
	}
	return pickLAN([]net.IP{ip})
}
