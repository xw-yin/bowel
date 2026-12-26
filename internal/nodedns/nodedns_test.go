package nodedns

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"

	"github.com/oboo/moho/internal/core"
)

// zone answers for the IPv4 addresses of its names, and says any other
// name does not exist.
type zone map[string]string

func (z zone) reply(q *dns.Msg) *dns.Msg {
	m := new(dns.Msg).SetReply(q)
	name := q.Question[0].Name
	if ip := z[name]; ip != "" && q.Question[0].Qtype == dns.TypeA {
		m.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60}, A: net.ParseIP(ip)}}
	} else {
		m.Rcode = dns.RcodeNameError
	}
	return m
}

func (z zone) ServeDNS(w dns.ResponseWriter, q *dns.Msg) { _ = w.WriteMsg(z.reply(q)) }

// serve runs a DNS server on a loopback port of its own: over udp, or tcp,
// with TLS when it has a certificate.
func serve(t *testing.T, network string, cert *tls.Certificate, h dns.Handler) (addr string) {
	t.Helper()
	srv := &dns.Server{Handler: h}
	if network == "udp" {
		pc, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		srv.PacketConn, addr = pc, pc.LocalAddr().String()
	} else {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr = l.Addr().String()
		if cert != nil {
			l = tls.NewListener(l, &tls.Config{Certificates: []tls.Certificate{*cert}})
		}
		srv.Listener = l
	}
	go func() { _ = srv.ActivateAndServe() }()
	t.Cleanup(func() { _ = srv.Shutdown() })
	return addr
}

// doh runs a DoH server that answers z's names at /dns-query, and counts
// the connections made to it. Its certificate is for 127.0.0.1 and
// example.com.
func doh(t *testing.T, z zone) (ts *httptest.Server, conns *atomic.Int32) {
	t.Helper()
	conns = new(atomic.Int32)
	ts = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wire, err := base64.RawURLEncoding.DecodeString(r.URL.Query().Get("dns"))
		q := new(dns.Msg)
		if r.URL.Path != "/dns-query" || err != nil || q.Unpack(wire) != nil {
			http.Error(w, "not a DNS question", http.StatusBadRequest)
			return
		}
		out, _ := z.reply(q).Pack()
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(out)
	}))
	ts.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			conns.Add(1)
		}
	}
	ts.EnableHTTP2 = true
	ts.StartTLS()
	t.Cleanup(ts.Close)
	return ts, conns
}

// trusting is a resolver that takes ts's certificate.
func trusting(ts *httptest.Server) resolver {
	roots := x509.NewCertPool()
	roots.AddCert(ts.Certificate())
	return resolver{roots: roots}
}

func within(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// A server of each kind bowel can ask is asked, and its answer taken.
func TestLookupAsksEachKindOfServer(t *testing.T) {
	const host = "node.example"
	ts, _ := doh(t, zone{"node.example.": "192.0.2.5"})
	cert := ts.TLS.Certificates[0]
	r := trusting(ts)
	for name, c := range map[string]struct{ server, want string }{
		"address and port": {serve(t, "udp", nil, zone{"node.example.": "192.0.2.1"}), "192.0.2.1"},
		"udp":              {"udp://" + serve(t, "udp", nil, zone{"node.example.": "192.0.2.2"}), "192.0.2.2"},
		"tcp":              {"tcp://" + serve(t, "tcp", nil, zone{"node.example.": "192.0.2.3"}), "192.0.2.3"},
		"tls":              {"tls://" + serve(t, "tcp", &cert, zone{"node.example.": "192.0.2.4"}), "192.0.2.4"},
		"https":            {ts.URL + "/dns-query", "192.0.2.5"},
	} {
		ip, asked, err := r.lookup(within(t), core.Options{ProxyNameservers: []string{c.server}}, host)
		if !asked || err != nil || ip != c.want {
			t.Errorf("%s: %q, asked %v, %v; want %s", name, ip, asked, err, c.want)
		}
	}
}

// The ports are the core's for each kind, and an IPv6 server is taken with
// or without brackets.
func TestParseServers(t *testing.T) {
	list := []string{"1.1.1.1", "8.8.8.8:5353", "2001:db8::1", "tcp://[2001:db8::2]", "tls://dns.example", "https://dns.example/dns-query", "https://dns.example:8443/q"}
	want := []string{"udp 1.1.1.1 53", "udp 8.8.8.8 5353", "udp 2001:db8::1 53", "tcp 2001:db8::2 53", "tcp-tls dns.example 853", "https dns.example 443", "https dns.example 8443"}
	servers, ok := parse(list)
	if !ok {
		t.Fatalf("%v was not taken", list)
	}
	var got []string
	for _, s := range servers {
		got = append(got, s.net+" "+s.host+" "+s.port)
	}
	if !slices.Equal(got, want) {
		t.Errorf("servers %q, want %q", got, want)
	}
}

// Which servers a name is asked of: the pattern that names it most closely,
// as the core chooses among them, or else those for all the nodes' names.
// With neither it has none of the nodes' own.
func TestServersFor(t *testing.T) {
	three := []string{"+.node.example=wide", "*.node.example=star", "a.node.example=exact"}
	for _, c := range []struct {
		host            string
		servers, policy []string
		want            []string
	}{
		{"a.node.example", []string{"all"}, nil, []string{"all"}},
		{"a.node.example", nil, []string{"+.node.example=own"}, []string{"own"}},
		{"A.Node.Example", nil, []string{"+.node.example=own"}, []string{"own"}},
		{"node.example", nil, []string{"+.node.example=own"}, []string{"own"}},
		{"node.example", nil, []string{".node.example=own"}, nil},
		{"a.b.node.example", nil, []string{"*.node.example=own"}, nil},
		{"a.node.example", nil, []string{"+.other.example=own"}, nil},
		{"a.node.example", []string{"all"}, []string{"+.other.example=own"}, []string{"all"}},
		{"a.node.example", nil, []string{"+.node.example=one", "+.node.example=two"}, []string{"one", "two"}},
		{"a.node.example", nil, three, []string{"exact"}},
		{"b.node.example", nil, three, []string{"star"}},
		{"c.b.node.example", nil, three, []string{"wide"}},
		// Two patterns for the same names: the one the config lists later,
		// and it lists them sorted, +.x before .x before x.
		{"a.node.example", nil, []string{".node.example=dot", "+.node.example=plus"}, []string{"dot"}},
		{"node.example", nil, []string{"node.example=bare", "+.node.example=plus"}, []string{"bare"}},
		{"a.node.example", nil, []string{"node.example=bare", "+.node.example=plus"}, []string{"plus"}},
	} {
		o := core.Options{Nameservers: []string{"upstream"}, ProxyNameservers: c.servers, ProxyNameserverPolicy: c.policy}
		if got, ok := serversFor(o, c.host); ok != (c.want != nil) || !slices.Equal(got, c.want) {
			t.Errorf("%s with %v and %v: %v, %v; want %v", c.host, c.servers, c.policy, got, ok, c.want)
		}
	}
}

// What only the core can follow is left to the caller's own way: no
// servers for the nodes' names at all, a kind of server bowel can't ask, a
// pattern that is a list of the core's. A server that is not the name's to
// ask does not count.
func TestLookupLeavesTheCoreWhatOnlyItCanAsk(t *testing.T) {
	const host = "node.example"
	known := serve(t, "udp", nil, zone{"node.example.": "192.0.2.7"})
	for name, o := range map[string]core.Options{
		"no servers of the nodes' own": {Nameservers: []string{known}},
		"another name's pattern":       {Nameservers: []string{known}, ProxyNameserverPolicy: []string{"+.other.example=" + known}},
		"system":                       {ProxyNameservers: []string{"system"}},
		"dhcp":                         {ProxyNameservers: []string{"dhcp://en0"}},
		"quic":                         {ProxyNameservers: []string{"quic://192.0.2.53"}},
		"through a proxy":              {ProxyNameservers: []string{known + "#proxy"}},
		"one of several":               {ProxyNameservers: []string{known, "system"}},
		"geosite":                      {ProxyNameservers: []string{known}, ProxyNameserverPolicy: []string{"geosite:cn=" + known}},
		"rule set":                     {ProxyNameservers: []string{known}, ProxyNameserverPolicy: []string{"rule-set:nodes=" + known}},
		"the pattern's server":         {ProxyNameservers: []string{known}, ProxyNameserverPolicy: []string{"+.node.example=system"}},
	} {
		if ip, asked, err := Lookup(within(t), o, host, ""); asked {
			t.Errorf("%s: asked, and got %q, %v", name, ip, err)
		}
	}
	o := core.Options{ProxyNameservers: []string{known}, ProxyNameserverPolicy: []string{"+.other.example=system"}}
	if ip, asked, err := Lookup(within(t), o, host, ""); !asked || err != nil || ip != "192.0.2.7" {
		t.Errorf("another name's server is system: %q, asked %v, %v; want 192.0.2.7", ip, asked, err)
	}
}

// A server that says it failed has not answered: the others' answer is
// taken. One that says there is no such name has, and no address is known.
func TestLookupPassesOverAServerThatFails(t *testing.T) {
	const host = "node.example"
	failed := serve(t, "udp", nil, dns.HandlerFunc(func(w dns.ResponseWriter, q *dns.Msg) {
		_ = w.WriteMsg(new(dns.Msg).SetRcode(q, dns.RcodeServerFailure))
	}))
	good := serve(t, "udp", nil, zone{"node.example.": "192.0.2.6"})
	none := serve(t, "udp", nil, zone{})
	if ip, asked, err := Lookup(within(t), core.Options{ProxyNameservers: []string{failed, good}}, host, ""); !asked || err != nil || ip != "192.0.2.6" {
		t.Errorf("one of two failed: %q, asked %v, %v; want 192.0.2.6", ip, asked, err)
	}
	for name, server := range map[string]string{"failed": failed, "no such name": none} {
		if ip, asked, err := Lookup(within(t), core.Options{ProxyNameservers: []string{server}}, host, ""); !asked || err == nil {
			t.Errorf("%s: %q, asked %v, %v; want asked and no address", name, ip, asked, err)
		}
	}
}

// A server written by name is found with the bootstrap servers, and its
// certificate checked against that name.
func TestLookupFindsAServerByItsName(t *testing.T) {
	ts, _ := doh(t, zone{"node.example.": "192.0.2.9"})
	r := trusting(ts)
	_, port, _ := net.SplitHostPort(ts.Listener.Addr().String())
	o := core.Options{
		DefaultNameservers:    []string{serve(t, "udp", nil, zone{"example.com.": "127.0.0.1"})},
		ProxyNameserverPolicy: []string{"+.node.example=https://example.com:" + port + "/dns-query"},
	}
	if ip, asked, err := r.lookup(within(t), o, "a.node.example"); !asked || err == nil {
		t.Errorf("a name the server does not have: %q, asked %v, %v; want asked and no address", ip, asked, err)
	}
	if ip, asked, err := r.lookup(within(t), o, "node.example"); !asked || err != nil || ip != "192.0.2.9" {
		t.Errorf("%q, asked %v, %v; want 192.0.2.9", ip, asked, err)
	}
	o.DefaultNameservers = []string{serve(t, "udp", nil, zone{})}
	if ip, asked, err := r.lookup(within(t), o, "node.example"); !asked || err == nil {
		t.Errorf("no bootstrap server knows the server: %q, asked %v, %v; want asked and no address", ip, asked, err)
	}
}

// A test of a provider's nodes asks for each of them: the questions to a
// DoH server go by one connection, not one each.
func TestLookupKeepsTheConnectionToADoHServer(t *testing.T) {
	ts, conns := doh(t, zone{"node.example.": "192.0.2.5"})
	r := trusting(ts)
	o := core.Options{ProxyNameservers: []string{ts.URL + "/dns-query"}}
	for range 5 {
		if ip, _, err := r.lookup(within(t), o, "node.example"); err != nil || ip != "192.0.2.5" {
			t.Fatalf("%q, %v; want 192.0.2.5", ip, err)
		}
	}
	if n := conns.Load(); n != 1 {
		t.Errorf("5 questions made %d connections, want 1", n)
	}
}

// stalling passes connections on to addr until it is told to stall: those
// it has then carry nothing more and stay open, as when the network they
// were made on is gone. Later ones are passed on again.
func stalling(t *testing.T, addr string) (front string, stall func()) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	var held atomic.Pointer[chan struct{}]
	renew := func() { c := make(chan struct{}); held.Store(&c) }
	renew()
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", addr)
			if err != nil {
				_ = in.Close()
				continue
			}
			stalled := *held.Load()
			t.Cleanup(func() { _, _ = in.Close(), out.Close() })
			for _, way := range [][2]net.Conn{{in, out}, {out, in}} {
				go func() {
					buf := make([]byte, 32<<10)
					for {
						n, err := way[0].Read(buf)
						select {
						case <-stalled:
							return
						default:
						}
						if err != nil {
							_ = way[1].Close()
							return
						}
						if _, err := way[1].Write(buf[:n]); err != nil {
							return
						}
					}
				}()
			}
		}
	}()
	return l.Addr().String(), func() { close(*held.Load()); renew() }
}

// A connection to a DoH server that carries nothing more is not asked
// again: the question that got no answer by it is its last.
func TestLookupLeavesADeadConnectionToADoHServer(t *testing.T) {
	ts, conns := doh(t, zone{"node.example.": "192.0.2.5"})
	r := trusting(ts)
	front, stall := stalling(t, ts.Listener.Addr().String())
	o := core.Options{ProxyNameservers: []string{"https://" + front + "/dns-query"}}
	ask := func(d time.Duration) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), d)
		defer cancel()
		ip, _, err := r.lookup(ctx, o, "node.example")
		return ip, err
	}
	if ip, err := ask(5 * time.Second); err != nil || ip != "192.0.2.5" {
		t.Fatalf("%q, %v; want 192.0.2.5", ip, err)
	}
	stall()
	if ip, err := ask(300 * time.Millisecond); err == nil {
		t.Fatalf("a connection that carries nothing answered %q", ip)
	}
	if ip, err := ask(5 * time.Second); err != nil || ip != "192.0.2.5" {
		t.Errorf("after a dead connection: %q, %v; want 192.0.2.5", ip, err)
	}
	if n := conns.Load(); n != 2 {
		t.Errorf("%d connections, want 2: the first, and one in place of it", n)
	}
}
