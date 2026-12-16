package core

import (
	"slices"
	"testing"

	"github.com/oboo/moho/internal/devnet"
)

// Without TUN, without the built-in DNS switch and with no developer
// networks, the core used to be given no resolver at all. Then a node whose
// server is a domain could not be dialled, and one with ECH — which asks DNS
// for its config before the TLS handshake — could not be dialled either,
// while every other provider was fine.
func TestBuildConfigKeepsAResolver(t *testing.T) {
	in := devInput("rule", devnet.Overlay{})
	dns, _ := build(t, in)["dns"].(map[string]any)
	if dns == nil || dns["enable"] != true {
		t.Fatalf("no resolver without TUN: %v", dns)
	}
	// Normal mode: with no tunnel there is nothing to map fake addresses
	// back from, and nothing may listen on the machine's port 53 either.
	if dns["enhanced-mode"] != "normal" || dns["listen"] != nil {
		t.Fatalf("%+v", dns)
	}
	if got := strs(dns["nameserver"]); len(got) == 0 {
		t.Fatalf("no nameserver: %v", dns)
	}

	// A settings file with none chosen still leaves a resolver that works.
	empty := devInput("rule", devnet.Overlay{})
	empty.Options.Nameservers = nil
	dns, _ = build(t, empty)["dns"].(map[string]any)
	if got := strs(dns["nameserver"]); len(got) == 0 {
		t.Fatalf("no nameserver and no default: %v", dns)
	}
}

// TUN and the gateway keep their own resolver: this did not touch them.
func TestBuildConfigResolverWithTun(t *testing.T) {
	in := devInput("rule", devnet.Overlay{})
	in.Tun = true
	dns, _ := build(t, in)["dns"].(map[string]any)
	if dns == nil || dns["listen"] == nil {
		t.Fatalf("TUN lost its resolver: %v", dns)
	}
	if dns["enhanced-mode"] != "fake-ip" {
		t.Fatalf("TUN mode changed: %v", dns["enhanced-mode"])
	}
}

// The core looks a DNS server's own name up over plain port 53 before it can
// ask it anything. Where that question is led back into the tunnel it is
// answered with a fake address, and then nothing resolves: the servers Moho
// knows the addresses of are written into hosts, which the core reads first.
func TestBuildConfigKnowsItsNameservers(t *testing.T) {
	in := devInput("rule", devnet.Overlay{})
	in.Tun = true
	hosts, _ := build(t, in)["hosts"].(map[string]any)
	for _, name := range []string{"doh.pub", "dns.alidns.com"} {
		got := strs(hosts[name])
		if len(got) == 0 || !slices.Equal(got, NameserverHosts[name]) {
			t.Fatalf("%s: %v in %v", name, got, hosts)
		}
	}
	if _, ok := hosts["dot.pub"]; ok {
		t.Fatalf("a server nobody asks: %v", hosts)
	}

	// Without TUN the resolver is the same servers, and so are the hosts.
	in.Tun = false
	if hosts, _ = build(t, in)["hosts"].(map[string]any); len(strs(hosts["doh.pub"])) == 0 {
		t.Fatalf("no hosts without TUN: %v", hosts)
	}

	// The user's own line for the name stays the user's.
	in.Options.Hosts = []string{"dns.google=10.0.0.53"}
	if hosts, _ = build(t, in)["hosts"].(map[string]any); hosts["dns.google"] != "10.0.0.53" {
		t.Fatalf("the user's host was replaced: %v", hosts["dns.google"])
	}

	// Other servers get nothing: by address there is no name to look up,
	// and an unknown name is the bootstrap servers' to answer.
	in.Options.Hosts = nil
	in.Options.Nameservers = []string{"https://223.5.5.5/dns-query", "tls://dns.example.com", "system"}
	in.Options.Fallback = []string{"tls://dot.pub#DIRECT"}
	in.Options.NameserverPolicy = []string{"+.cn=https://DNS.alidns.com/dns-query"}
	hosts, _ = build(t, in)["hosts"].(map[string]any)
	if len(hosts) != 2 || len(strs(hosts["dot.pub"])) == 0 || len(strs(hosts["dns.alidns.com"])) == 0 {
		t.Fatalf("%v", hosts)
	}
}

// Explicit node-domain servers apply even when TUN and the built-in DNS
// switch are off. Those paths still run a resolver for the nodes themselves.
func TestBuildConfigProxyNameservers(t *testing.T) {
	for _, tc := range []struct {
		name     string
		tun, dns bool
		gateway  bool
		dev      devnet.Overlay
		mode     string
		listen   any
	}{
		{name: "default", mode: "normal"},
		{name: "split", dev: devnet.Overlay{Policy: []devnet.Policy{{Pattern: "+.corp.example", Server: "192.0.2.53"}}}, mode: "normal"},
		{name: "dns", dns: true, mode: "fake-ip"},
		{name: "tun", tun: true, mode: "fake-ip", listen: "127.0.0.1:1053"},
		{name: "gateway", tun: true, gateway: true, mode: "fake-ip", listen: "0.0.0.0:53"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := devInput("rule", tc.dev)
			in.Tun, in.Gateway, in.Options.DNS = tc.tun, tc.gateway, tc.dns
			in.Options.DNSMode = "fake-ip"
			want := []string{"https://node-dns.example/dns-query", "192.0.2.54"}
			in.Options.ProxyNameservers = want
			dns := build(t, in)["dns"].(map[string]any)
			if got := strs(dns["proxy-server-nameserver"]); !slices.Equal(got, want) {
				t.Errorf("node-domain servers = %v, want %v", got, want)
			}
			if dns["enable"] != true || dns["enhanced-mode"] != tc.mode || dns["listen"] != tc.listen {
				t.Errorf("resolver mode or listener changed: %v", dns)
			}
			if tc.name == "split" {
				policy := dns["nameserver-policy"].(map[string]any)
				if got := strs(policy["+.corp.example"]); !slices.Equal(got, []string{"192.0.2.53"}) {
					t.Errorf("split DNS changed: %v", policy)
				}
			}
			in.Options.ProxyNameservers = nil
			if dns := build(t, in)["dns"].(map[string]any); dns["proxy-server-nameserver"] != nil {
				t.Errorf("node-domain servers appeared without an explicit setting: %v", dns)
			}
		})
	}
}

// A pattern for the nodes' names gives one provider's nodes the DoH that
// alone answers for them, and leaves the others' (#413). The core refuses
// the policy without a list beside it, so the upstream servers stand in when
// the user gave none, in every way the resolver is run.
func TestBuildConfigProxyNameserverPolicy(t *testing.T) {
	for _, tc := range []struct {
		name     string
		tun, dns bool
	}{{name: "default"}, {name: "dns", dns: true}, {name: "tun", tun: true}} {
		t.Run(tc.name, func(t *testing.T) {
			in := devInput("rule", devnet.Overlay{Policy: []devnet.Policy{{Pattern: "+.corp.example", Server: "192.0.2.53"}}})
			in.Tun, in.Options.DNS = tc.tun, tc.dns
			in.Options.Nameservers = []string{"https://up.example/dns-query"}
			in.Options.ProxyNameserverPolicy = []string{
				"+.node.example=https://dns-a.example/dns-query",
				"+.node.example=https://dns-b.example/dns-query",
				"other.example=192.0.2.54",
			}
			dns := build(t, in)["dns"].(map[string]any)
			policy, _ := dns["proxy-server-nameserver-policy"].(map[string]any)
			if got := strs(policy["+.node.example"]); !slices.Equal(got, []string{"https://dns-a.example/dns-query", "https://dns-b.example/dns-query"}) {
				t.Errorf("+.node.example = %v", got)
			}
			if got := strs(policy["other.example"]); !slices.Equal(got, []string{"192.0.2.54"}) {
				t.Errorf("other.example = %v", got)
			}
			if len(policy) != 2 {
				t.Errorf("a developer network's policy came in: %v", policy)
			}
			if got := strs(dns["proxy-server-nameserver"]); !slices.Equal(got, []string{"https://up.example/dns-query"}) {
				t.Errorf("node-name servers without a list of the user's = %v", got)
			}

			in.Options.ProxyNameservers = []string{"https://mine.example/dns-query"}
			dns = build(t, in)["dns"].(map[string]any)
			if got := strs(dns["proxy-server-nameserver"]); !slices.Equal(got, in.Options.ProxyNameservers) {
				t.Errorf("the user's list was replaced: %v", got)
			}

			in.Options.ProxyNameserverPolicy = nil
			if dns := build(t, in)["dns"].(map[string]any); dns["proxy-server-nameserver-policy"] != nil {
				t.Errorf("a policy appeared with none set: %v", dns)
			}
		})
	}
}

// Connections that go direct are resolved by the upstream servers unless
// they are given servers of their own. On a network that reaches a site only
// at the addresses its own DNS gives, the public servers' answer times out.
func TestBuildConfigDirectNameservers(t *testing.T) {
	in := devInput("rule", devnet.Overlay{})
	for _, tun := range []bool{false, true} {
		in.Tun = tun
		in.Options.DirectNameservers = nil
		dns, _ := build(t, in)["dns"].(map[string]any)
		if dns["direct-nameserver"] != nil || dns["direct-nameserver-follow-policy"] != nil {
			t.Fatalf("tun=%v: servers nobody chose: %v", tun, dns)
		}
		in.Options.DirectNameservers = []string{"system", "10.0.0.53"}
		dns, _ = build(t, in)["dns"].(map[string]any)
		if got := strs(dns["direct-nameserver"]); !slices.Equal(got, []string{"system", "10.0.0.53"}) {
			t.Fatalf("tun=%v: %v", tun, dns)
		}
		// The policy's domains keep their servers.
		if dns["direct-nameserver-follow-policy"] != true {
			t.Fatalf("tun=%v: the policy is skipped: %v", tun, dns)
		}
	}

	// With split DNS and no resolver switched on, the third shape.
	split := devInput("rule", devnet.Overlay{Policy: []devnet.Policy{{Pattern: "+.corp.example", Server: "10.0.0.53"}}})
	split.Options.DirectNameservers = []string{"system"}
	dns, _ := build(t, split)["dns"].(map[string]any)
	if got := strs(dns["direct-nameserver"]); !slices.Equal(got, []string{"system"}) {
		t.Fatalf("split DNS: %v", dns)
	}

	// Under TUN "system" is bowel's placeholder, a public server: the
	// network's own servers stand for it (#241).
	local := devInput("rule", devnet.Overlay{SystemDNS: []string{"+.lan"}, LocalDNS: []string{"192.168.50.1"}})
	local.Options.DirectNameservers = []string{"system", "10.0.0.53"}
	local.Tun = true
	dns, _ = build(t, local)["dns"].(map[string]any)
	if got := strs(dns["direct-nameserver"]); !slices.Equal(got, []string{"192.168.50.1", "10.0.0.53"}) {
		t.Fatalf("system under TUN: %v", got)
	}
	local.Tun, local.DNS = false, true
	dns, _ = build(t, local)["dns"].(map[string]any)
	if got := strs(dns["direct-nameserver"]); !slices.Equal(got, []string{"system", "10.0.0.53"}) {
		t.Fatalf("system without TUN: %v", got)
	}

	// A server known by name that only these use still has its address.
	in.Options.Nameservers = []string{"223.5.5.5"}
	in.Options.DirectNameservers = []string{"tls://dot.pub"}
	hosts, _ := build(t, in)["hosts"].(map[string]any)
	if !slices.Equal(strs(hosts["dot.pub"]), NameserverHosts["dot.pub"]) {
		t.Fatalf("no hosts for the direct server: %v", hosts)
	}
}
