// Package nodedns finds the address of a node's server as the core does
// when the settings give the nodes' names DNS servers of their own. The
// core's API answers for its main resolver alone, so those servers are
// asked from here, the way the core asks them: directly, all of a list at
// once, the first answer taken.
package nodedns

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/devnet"
)

// Lookup is the IPv4 address of host, a node's server, as the DNS servers o
// gives the nodes' names have it. iface, if set, is the interface to leave
// by, as the core's own questions do: a TUN would otherwise take them, and
// answer those to port 53 itself.
//
// asked is false when this is not for here to ask: o gives host no server
// of the nodes' own, or says which in a way only the core can follow (a
// rule set or a GeoSite list as a pattern; system, dhcp, quic, or a proxy
// to ask through, as a server).
func Lookup(ctx context.Context, o core.Options, host, iface string) (ip string, asked bool, err error) {
	return resolver{iface: iface}.lookup(ctx, o, host)
}

func (r resolver) lookup(ctx context.Context, o core.Options, host string) (ip string, asked bool, err error) {
	list, ok := serversFor(o, host)
	if !ok {
		return "", false, nil
	}
	servers, ok := parse(list)
	if !ok {
		return "", false, nil
	}
	r.boot, _ = parse(o.DefaultNameservers)
	ip, err = r.ask(ctx, servers, host)
	return ip, true, err
}

// serversFor are the servers of the nodes' own that the core asks for
// host: those of the pattern of the nodes' policy that stands for it most
// closely, or else those for all the nodes' names. ok is false when host
// has none, and when a pattern is one only the core can match. A name no
// pattern stands for, where there are no servers for all the nodes' names,
// has none: the core asks the upstream servers for it, as before.
func serversFor(o core.Options, host string) (servers []string, ok bool) {
	policy := map[string][]string{}
	for _, p := range o.ProxyNameserverPolicy {
		pattern, server, ok := core.Pair(p)
		if !ok {
			continue
		}
		if strings.ContainsAny(pattern, ":,") { // geosite:, rule-set:, or several in one
			return nil, false
		}
		policy[pattern] = append(policy[pattern], server)
	}
	servers = o.ProxyNameservers
	// In the order the config lists them: of two patterns as close, the
	// core keeps the later one.
	best := ""
	for _, pattern := range slices.Sorted(maps.Keys(policy)) {
		if c, ok := closeness(pattern, host); ok && (best == "" || c <= best) {
			servers, best = policy[pattern], c
		}
	}
	return servers, len(servers) > 0
}

// closeness says whether pattern stands for host in a policy of the core's,
// and how closely: for each label of host from the right, 0 where the
// pattern names it, 1 where it has a *, and 2 where its leading dot takes
// all that is left. At each label the core tries them in that order, so of
// the patterns that stand for a name it uses the one whose closeness sorts
// first: a.b before *.b before .b, and +.b is both b and .b.
func closeness(pattern, host string) (string, bool) {
	if rest, ok := strings.CutPrefix(pattern, "+."); ok {
		if c, ok := closeness(rest, host); ok {
			return c, true
		}
		pattern = "." + rest
	}
	p := strings.Split(strings.ToLower(pattern), ".")
	h := strings.Split(strings.ToLower(strings.TrimSuffix(host, ".")), ".")
	var c []byte
	for i := 1; i <= len(p); i++ {
		label := p[len(p)-i]
		switch {
		case i > len(h):
			return "", false
		case label == "" && i == len(p):
			return string(append(c, '2')), true
		case label == h[len(h)-i]:
			c = append(c, '0')
		case label == "*":
			c = append(c, '1')
		default:
			return "", false
		}
	}
	return string(c), len(p) == len(h)
}

// server is a DNS server that can be asked from here.
type server struct {
	net  string // udp, tcp, tcp-tls or https
	host string // its address, or its name
	port string
	url  *url.URL // of an https one
}

// kinds are the servers that can be asked from here, by the scheme the
// core's config writes them with, and the port each has when it gives none.
var kinds = map[string]server{
	"udp":   {net: "udp", port: "53"},
	"tcp":   {net: "tcp", port: "53"},
	"tls":   {net: "tcp-tls", port: "853"},
	"https": {net: "https", port: "443"},
}

// parse reads servers as the core's config writes them. ok is false when
// one of them is of a kind only the core can ask.
func parse(list []string) (servers []server, ok bool) {
	for _, s := range list {
		// After a # comes the proxy to ask through, or the core's own options.
		if s == "system" || strings.Contains(s, "#") {
			return nil, false
		}
		if isAddr(s) {
			s = net.JoinHostPort(s, "53")
		}
		if !strings.Contains(s, "://") {
			s = "udp://" + s
		}
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" {
			return nil, false
		}
		sv, known := kinds[u.Scheme]
		if !known {
			return nil, false
		}
		sv.host = u.Hostname()
		if u.Port() != "" {
			sv.port = u.Port()
		}
		if sv.net == "https" {
			sv.url = u
		}
		servers = append(servers, sv)
	}
	return servers, len(servers) > 0
}

func isAddr(s string) bool {
	_, err := netip.ParseAddr(s)
	return err == nil
}

// resolver asks DNS servers for a name's IPv4 address.
type resolver struct {
	iface string         // the interface to leave by; "" by the system's routes
	boot  []server       // for the servers' own names
	roots *x509.CertPool // what the servers' certificates are checked against; nil the system's
}

// ask asks every one of servers at once and takes the first answer, as the
// core does: one that says the name has no address is an answer too.
func (r resolver) ask(ctx context.Context, servers []server, host string) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type answer struct {
		msg *dns.Msg
		err error
	}
	got := make(chan answer, len(servers))
	for _, s := range servers {
		go func() {
			msg, err := r.exchange(ctx, s, host)
			got <- answer{msg, err}
		}()
	}
	err := errors.New("nodedns: no server to ask")
	for range servers {
		a := <-got
		if a.err != nil {
			err = a.err
			continue
		}
		for _, rr := range a.msg.Answer {
			if v, ok := rr.(*dns.A); ok { // not a CNAME on the way there
				return v.A.String(), nil
			}
		}
		return "", fmt.Errorf("nodedns: no address for %s", host)
	}
	return "", err
}

// exchange asks s for host's IPv4 addresses. A server that says it failed
// or refuses has not answered.
func (r resolver) exchange(ctx context.Context, s server, host string) (*dns.Msg, error) {
	addr, err := r.addrOf(ctx, s.host)
	if err != nil {
		return nil, err
	}
	addr = net.JoinHostPort(addr, s.port)
	q := new(dns.Msg).SetQuestion(dns.Fqdn(host), dns.TypeA)
	var reply *dns.Msg
	if s.net == "https" {
		reply, err = r.overHTTPS(ctx, s, addr, q)
	} else {
		c := dns.Client{Net: s.net, Dialer: r.dialer(addr), TLSConfig: &tls.Config{ServerName: s.host, RootCAs: r.roots}}
		reply, _, err = c.ExchangeContext(ctx, q, addr)
	}
	if err != nil {
		return nil, err
	}
	if reply.Rcode == dns.RcodeServerFailure || reply.Rcode == dns.RcodeRefused {
		return nil, fmt.Errorf("nodedns: %s answered %s", s.host, dns.RcodeToString[reply.Rcode])
	}
	return reply, nil
}

// dialer connects to the server at addr by the interface, as the core does:
// not to one on this machine, which no interface leads to.
func (r resolver) dialer(addr string) *net.Dialer {
	if ap, err := netip.ParseAddrPort(addr); err == nil && !ap.Addr().IsGlobalUnicast() {
		return devnet.DialerBy("")
	}
	return devnet.DialerBy(r.iface)
}

// addrOf is the address of a server: its own where it is written by it,
// the one bowel knows its name by, or else what the bootstrap servers say.
func (r resolver) addrOf(ctx context.Context, name string) (string, error) {
	if isAddr(name) {
		return name, nil
	}
	if known := core.NameserverHosts[strings.ToLower(name)]; len(known) > 0 {
		return known[0], nil
	}
	if len(r.boot) == 0 {
		return "", fmt.Errorf("nodedns: no bootstrap server to ask for %s", name)
	}
	return resolver{iface: r.iface, roots: r.roots}.ask(ctx, r.boot, name)
}

// connectTimeout is how long a connection to a DoH server may take to make.
// The question's own deadline does not end it: the connection is made for
// the questions after it too.
const connectTimeout = 3 * time.Second

// transports keep the connections to the DoH servers between questions. A
// test of a provider's nodes asks one for every node, each of which would
// otherwise make a connection of its own.
var transports struct {
	sync.Mutex
	of map[transportKey]*http.Transport
}

type transportKey struct {
	iface, addr string
	roots       *x509.CertPool
}

func (r resolver) transport(addr string) *http.Transport {
	key := transportKey{r.iface, addr, r.roots}
	transports.Lock()
	defer transports.Unlock()
	if t := transports.of[key]; t != nil {
		return t
	}
	dial := r.dialer(addr)
	dial.Timeout = connectTimeout
	t := &http.Transport{
		// To the address, around any proxy and the system's lookup of the name.
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dial.DialContext(ctx, network, addr)
		},
		TLSClientConfig:     &tls.Config{RootCAs: r.roots},
		TLSHandshakeTimeout: connectTimeout,
		ForceAttemptHTTP2:   true,
		IdleConnTimeout:     time.Minute,
	}
	if transports.of == nil {
		transports.of = map[transportKey]*http.Transport{}
	}
	transports.of[key] = t
	return t
}

// forget drops the connections to the server at addr, which t made.
func (r resolver) forget(addr string, t *http.Transport) {
	key := transportKey{r.iface, addr, r.roots}
	transports.Lock()
	if transports.of[key] == t {
		delete(transports.of, key)
	}
	transports.Unlock()
	t.CloseIdleConnections()
}

// overHTTPS asks a DoH server at addr with a GET, as the core does.
func (r resolver) overHTTPS(ctx context.Context, s server, addr string, q *dns.Msg) (*dns.Msg, error) {
	q.Id = 0 // RFC 8484: so that the same question is the same request
	wire, err := q.Pack()
	if err != nil {
		return nil, err
	}
	u := *s.url
	u.RawQuery = "dns=" + base64.RawURLEncoding.EncodeToString(wire)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/dns-message")
	t := r.transport(addr)
	res, err := (&http.Client{Transport: t}).Do(req)
	if err != nil {
		// A connection that went dead (the network changed) answers nothing
		// more: the next question makes its own. Not when the question was
		// given up for another server's answer, which says nothing of this one.
		if !errors.Is(ctx.Err(), context.Canceled) {
			r.forget(addr, t)
		}
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("nodedns: %s answered %s", s.host, res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, dns.MaxMsgSize))
	if err != nil {
		return nil, err
	}
	reply := new(dns.Msg)
	return reply, reply.Unpack(body)
}
