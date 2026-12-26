package provider

import (
	"net/netip"
	"slices"
	"strings"
)

// Private says whether node p, as a config writes it, leads into a private
// network and nowhere else, by its own options: EasyTier and Tailscale
// reach the internet only through an exit node, and WireGuard only what its
// peers' allowed-ips take in. Other nodes, and WireGuard with no `peers`,
// which the core sends everything through, don't say.
func Private(p map[string]any) bool {
	switch str(p["type"]) {
	case "easytier":
		nodes, _ := option(p, "exit-nodes").([]any)
		return len(nodes) == 0
	case "tailscale":
		return str(option(p, "exit-node")) == ""
	case "wireguard":
		peers, _ := option(p, "peers").([]any)
		return len(peers) > 0 && !slices.ContainsFunc(peers, func(v any) bool {
			peer, _ := v.(map[string]any)
			nets, _ := option(peer, "allowed-ips").([]any)
			return len(nets) == 0 || slices.ContainsFunc(nets, func(n any) bool { return !privateNet(str(n)) })
		})
	}
	return false
}

// option is p's option key, which the core also takes with underscores.
func option(p map[string]any, key string) any {
	if v, ok := p[key]; ok {
		return v
	}
	return p[strings.ReplaceAll(key, "-", "_")]
}

// privateNets are the addresses no one on the internet has: the private
// ones, a carrier's (mesh networks use them too) and link-local ones.
var privateNets = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("fc00::/7"), netip.MustParsePrefix("fe80::/10"),
}

// privateNet says whether all of the network s is private.
func privateNet(s string) bool {
	n, err := netip.ParsePrefix(s)
	return err == nil && slices.ContainsFunc(privateNets, func(p netip.Prefix) bool {
		return p.Bits() <= n.Bits() && p.Contains(n.Addr())
	})
}

// PrivateNode says whether the node name is Private as files, the contents
// of providers, write it. One of them that writes it otherwise is enough to
// say no, and so is none that has it.
func PrivateNode(name string, files ...[]byte) bool {
	found := false
	for _, b := range files {
		list, _ := clashProxies(b)
		for _, p := range list {
			if str(p["name"]) != name {
				continue
			}
			if !Private(p) {
				return false
			}
			found = true
		}
	}
	return found
}
