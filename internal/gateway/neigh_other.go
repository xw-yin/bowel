//go:build (!darwin && !linux && !windows) || ios

package gateway

import "net/netip"

func neighbours() map[netip.Addr]string { return nil }
