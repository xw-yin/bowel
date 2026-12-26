//go:build (darwin && !ios) || (linux && !android)

package nodedns

import (
	"testing"

	"github.com/oboo/moho/internal/core"
)

// With an interface to leave by, the question to a server elsewhere leaves
// by it: by one that is not there, it reaches none. A server on this
// machine is asked all the same, as the core asks it: no interface leads
// there.
func TestLookupLeavesByTheInterface(t *testing.T) {
	const host, gone = "node.example", "no-such-interface"
	here := serve(t, "udp", nil, zone{"node.example.": "192.0.2.8"})
	for _, server := range []string{here, "tcp://" + serve(t, "tcp", nil, zone{"node.example.": "192.0.2.8"})} {
		o := core.Options{ProxyNameservers: []string{server}}
		if ip, asked, err := Lookup(within(t), o, host, gone); !asked || err != nil || ip != "192.0.2.8" {
			t.Errorf("%s, on this machine: %q, asked %v, %v; want 192.0.2.8", server, ip, asked, err)
		}
	}
	for _, server := range []string{"192.0.2.53", "tcp://192.0.2.53", "tls://192.0.2.53", "https://192.0.2.53/dns-query"} {
		o := core.Options{ProxyNameservers: []string{server}}
		if ip, asked, err := Lookup(within(t), o, host, gone); !asked || err == nil {
			t.Errorf("%s, elsewhere: %q, asked %v, %v; want asked and no address", server, ip, asked, err)
		}
	}
	// A server elsewhere, found by a bootstrap server on this machine.
	o := core.Options{DefaultNameservers: []string{serve(t, "udp", nil, zone{"dns.example.": "192.0.2.53"})}, ProxyNameservers: []string{"tls://dns.example"}}
	if ip, asked, err := Lookup(within(t), o, host, gone); !asked || err == nil {
		t.Errorf("a server elsewhere, by its name: %q, asked %v, %v; want asked and no address", ip, asked, err)
	}
}
