package provider

import (
	"testing"

	"gopkg.in/yaml.v3"
)

// TestPrivate: a node is private only when what its config says leaves it
// no way out to the internet; whatever can't be told from the config isn't.
func TestPrivate(t *testing.T) {
	for config, want := range map[string]bool{
		`{type: easytier, network-name: n}`:                               true,
		`{type: easytier, network-name: n, peers: ["tcp://192.0.2.1:1"]}`: true,
		`{type: easytier, peers: ["tcp://192.0.2.1:1"], exit-nodes: []}`:  true,
		`{type: easytier, peers: ["tcp://192.0.2.1:1"], exit-nodes: ~}`:   true,
		`{type: easytier, exit-nodes: [10.144.0.1]}`:                      false,
		`{type: easytier, exit_nodes: [10.144.0.1]}`:                      false,
		`{type: tailscale}`:                                                                                          true,
		`{type: tailscale, exit-node: ""}`:                                                                           true,
		`{type: tailscale, exit-node: "auto:any"}`:                                                                   false,
		`{type: wireguard, ip: 10.9.0.2, server: 192.0.2.1}`:                                                         false,
		`{type: wireguard, server: 192.0.2.1, allowed-ips: [10.9.0.0/24]}`:                                           false, // the core reads them of peers alone
		`{type: wireguard, peers: []}`:                                                                               false,
		`{type: wireguard, peers: [{server: a, allowed-ips: [10.9.0.0/24, "fd00::/64"]}]}`:                           true,
		`{type: wireguard, peers: [{server: a, allowed_ips: [100.64.0.0/10, 192.168.7.4/32]}]}`:                      true,
		`{type: wireguard, peers: [{server: a, allowed-ips: [10.9.0.0/24]}, {server: b, allowed-ips: [0.0.0.0/0]}]}`: false,
		`{type: wireguard, peers: [{server: a, allowed-ips: [0.0.0.0/1, 128.0.0.0/1]}]}`:                             false,
		`{type: wireguard, peers: [{server: a, allowed-ips: [10.0.0.0/7]}]}`:                                         false,
		`{type: wireguard, peers: [{server: a, allowed-ips: [10.9.0.0/24, "::/0"]}]}`:                                false,
		`{type: wireguard, peers: [{server: a, allowed-ips: [203.0.113.0/24]}]}`:                                     false,
		`{type: wireguard, peers: [{server: a, allowed-ips: [corp]}]}`:                                               false,
		`{type: wireguard, peers: [{server: a}]}`:                                                                    false,
		`{type: ss, server: 10.0.0.1}`:                                                                               false,
		`{}`:                                                                                                         false,
	} {
		var p map[string]any
		if err := yaml.Unmarshal([]byte(config), &p); err != nil {
			t.Fatal(config, err)
		}
		if got := Private(p); got != want {
			t.Errorf("%s: %v, want %v", config, got, want)
		}
	}
}

// TestPrivateNode: a node is looked for by its name in all the files, an
// inline provider's nodes among them, and is private only if every file
// that has it says so.
func TestPrivateNode(t *testing.T) {
	const mesh = "{name: mesh, type: easytier, peers: [\"tcp://192.0.2.1:1\"]}"
	first := []byte("proxies:\n  - " + mesh + "\n" +
		"  - {name: both, type: tailscale}\n" +
		"  - {name: out, type: easytier, peers: [\"tcp://192.0.2.1:1\"], exit-nodes: [10.144.0.1]}\n" +
		"proxy-providers:\n  p: {type: inline, payload: [{name: inline, type: tailscale}]}\n")
	second := []byte("proxies:\n  - {name: both, type: direct}\n  - {name: later, type: tailscale}\n")
	for name, want := range map[string]bool{"mesh": true, "inline": true, "later": true, "both": false, "out": false, "other": false} {
		if got := PrivateNode(name, first, second, []byte("dm1lc3M6Ly8=")); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	if PrivateNode("mesh") {
		t.Error("a node of a provider with no file is private")
	}
}
