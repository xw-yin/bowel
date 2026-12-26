package core

import (
	"gopkg.in/yaml.v3"
)

// TunKey is what of cfg the core builds its TUN listener from, as one
// string: "" when cfg has no TUN. Two configs with the same key give the
// same listener, which a reload keeps; with another, mihomo's reload
// (listener.ReCreateTun, when its LC.Tun is not Equal) closes the listener
// and opens a new one. Where the device was handed in as a descriptor
// (TunFD, Android) that closes the descriptor itself and opens it again by
// its number, now closed or another file's: the device stays up with
// nothing reading it. So such a core is started anew instead (Renew).
//
// mihomo (config.parseTun) takes the tun mapping as it is, but for its
// IPv4 address, which it derives from dns.fake-ip-range ("198.18.0.1/16"
// when not given), and its IPv6 one, dropped when the top-level ipv6 is
// false: with an empty list there is none to drop. A cfg that can't be read
// has a key no readable one has.
func TunKey(cfg []byte) string {
	var c struct {
		IPv6 *bool `yaml:"ipv6"`
		DNS  struct {
			FakeIPRange string `yaml:"fake-ip-range"`
		} `yaml:"dns"`
		Tun map[string]any `yaml:"tun"`
	}
	if err := yaml.Unmarshal(cfg, &c); err != nil {
		return "unreadable: " + err.Error()
	}
	if on, _ := c.Tun["enable"].(bool); !on {
		return ""
	}
	if c.DNS.FakeIPRange == "" {
		c.DNS.FakeIPRange = "198.18.0.1/16" // mihomo's default
	}
	ipv6 := true // mihomo's default
	if c.IPv6 != nil {
		ipv6 = *c.IPv6
	}
	if l, ok := c.Tun["inet6-address"].([]any); ok && len(l) == 0 {
		ipv6 = false
	}
	// yaml.v3 writes a map's keys sorted: the same mapping, the same text.
	b, err := yaml.Marshal(map[string]any{"tun": c.Tun, "fake-ip-range": c.DNS.FakeIPRange, "ipv6": ipv6})
	if err != nil {
		return "unreadable: " + err.Error()
	}
	return string(b)
}
