package core

import (
	"testing"

	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/routes"
	"gopkg.in/yaml.v3"
)

// tunKeyOf is the key of the config Android's app would build for in: the
// device handed in as a descriptor.
func tunKeyOf(t *testing.T, in Input) string {
	t.Helper()
	defer func(fd int, leaks bool) { TunFD, ipv6Leaks = fd, leaks }(TunFD, ipv6Leaks)
	TunFD, ipv6Leaks = 3, false
	b, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	return TunKey(b)
}

func tunInput() Input {
	in := devInput("rule", devnet.Overlay{TunExclude: []string{"192.168.7.0/24"}})
	in.Tun = true
	return in
}

// A change mihomo reloads without touching its TUN listener keeps the key,
// so Android's core reloads it; one that makes mihomo open the listener
// anew (and with it close the VPN's descriptor) changes it, so the core
// starts anew on a fresh descriptor.
func TestTunKey(t *testing.T) {
	base := tunKeyOf(t, tunInput())
	if base == "" {
		t.Fatal("a config with TUN has no key")
	}
	same := map[string]func(*Input){
		"mode":      func(in *Input) { in.Mode = "global" },
		"lan":       func(in *Input) { in.AllowLan = true },
		"port":      func(in *Input) { in.MixedPort = 7777 },
		"log level": func(in *Input) { in.LogLevel = "debug" },
		"a rule": func(in *Input) {
			in.UserRules = append(in.UserRules, routes.UserRule{Kind: routes.KindSuffix, Value: "x.test", Route: routes.Default})
		},
		"test url":   func(in *Input) { in.TestURL = "http://y/" },
		"nameserver": func(in *Input) { in.Options.Nameservers = []string{"https://9.9.9.9/dns-query"} },
		"stack":      func(in *Input) { in.Options.TunStack = "system" }, // Android's is gvisor whatever the setting
		"ipv6":       func(in *Input) { in.Options.IPv6 = IPv6On },       // a network that gets IPv6 (#718)
	}
	for name, change := range same {
		in := tunInput()
		change(&in)
		if got := tunKeyOf(t, in); got != base {
			t.Errorf("%s changed the TUN's key:\n%s\nvs\n%s", name, got, base)
		}
	}
	renew := map[string]func(*Input){
		"fake-ip range":            func(in *Input) { in.Options.FakeIPRange = "28.0.0.1/8" },
		"endpoint-independent NAT": func(in *Input) { in.Options.EndpointIndependentNAT = !in.Options.EndpointIndependentNAT },
		"route-exclude-address":    func(in *Input) { in.Dev.TunExclude = []string{"192.168.7.0/24", "10.8.0.0/16"} },
		"no route-exclude-address": func(in *Input) { in.Dev.TunExclude = nil },
	}
	for name, change := range renew {
		in := tunInput()
		change(&in)
		if got := tunKeyOf(t, in); got == base {
			t.Errorf("%s left the TUN's key as it was", name)
		}
	}
	in := tunInput()
	in.Tun = false
	if got := tunKeyOf(t, in); got != "" {
		t.Errorf("no TUN, key %q", got)
	}
}

// mihomo's defaults stand for what a config leaves out, and the order of a
// mapping is not a change.
func TestTunKeyDefaults(t *testing.T) {
	a := TunKey([]byte("ipv6: true\ndns: {fake-ip-range: 198.18.0.1/16}\ntun: {enable: true, mtu: 1500, stack: gvisor}\n"))
	b := TunKey([]byte("tun: {stack: gvisor, enable: true, mtu: 1500}\n"))
	if a != b || a == "" {
		t.Errorf("%q vs %q", a, b)
	}
	if k := TunKey([]byte("ipv6: false\ntun: {stack: gvisor, enable: true, mtu: 1500}\n")); k == b {
		t.Error("ipv6 takes mihomo's own IPv6 address off the TUN, and the key is the same")
	}
	if k := TunKey([]byte("tun: {enable: false, mtu: 1500}\n")); k != "" {
		t.Errorf("TUN off, key %q", k)
	}
	if k := TunKey([]byte("tun: [")); k == "" || k == a {
		t.Errorf("unreadable: %q", k)
	}
}

// TestSystemTunIPv6: the iOS tunnel takes IPv6 whatever the network has and
// the setting says, so that none goes out beside it, and a network that gets
// or loses IPv6 doesn't start the VPN anew. DNS keeps to what is there.
// Android's VPN refuses IPv6 by itself and stays on IPv4, whatever the core
// uses outside it.
func TestSystemTunIPv6(t *testing.T) {
	defer func(fd int, leaks bool) { TunFD, ipv6Leaks = fd, leaks }(TunFD, ipv6Leaks)
	TunFD = 3
	read := func(mode IPv6Mode, usable bool) (core, dns, addr bool, key string) {
		t.Helper()
		in := tunInput()
		in.Options.IPv6, in.IPv6Usable = mode, usable
		b, err := BuildConfig(in)
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			IPv6 bool `yaml:"ipv6"`
			DNS  struct {
				IPv6 bool `yaml:"ipv6"`
			} `yaml:"dns"`
			Tun struct {
				Inet6 []string `yaml:"inet6-address"`
			} `yaml:"tun"`
		}
		if err := yaml.Unmarshal(b, &c); err != nil {
			t.Fatal(err)
		}
		return c.IPv6, c.DNS.IPv6, len(c.Tun.Inet6) > 0, TunKey(b)
	}

	ipv6Leaks = true
	var first string
	for _, c := range []struct {
		mode        IPv6Mode
		usable, dns bool
	}{{IPv6Off, false, false}, {IPv6Auto, false, false}, {IPv6Auto, true, true}, {IPv6On, false, true}} {
		core, dns, addr, key := read(c.mode, c.usable)
		if !core || !addr || dns != c.dns {
			t.Errorf("iOS, %s, usable %v: ipv6 %v, address %v, dns %v; want true, true, %v", c.mode, c.usable, core, addr, dns, c.dns)
		}
		if first == "" {
			first = key
		}
		if key != first {
			t.Errorf("iOS, %s, usable %v: the VPN would start anew", c.mode, c.usable)
		}
	}

	ipv6Leaks = false
	core, dns, addr, off := read(IPv6Off, false)
	if core || dns || addr {
		t.Errorf("Android, off: ipv6 %v, dns %v, address %v; want none", core, dns, addr)
	}
	if core, dns, addr, key := read(IPv6Auto, true); !core || !dns || addr || key != off {
		t.Errorf("Android, usable: ipv6 %v, dns %v, address %v, the VPN starts anew %v; want true, true, false, false", core, dns, addr, key != off)
	}
}
