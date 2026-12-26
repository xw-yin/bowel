package main

import (
	"context"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/miekg/dns"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/nodedns"
	"github.com/oboo/moho/internal/ping"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
)

// testHits counts the test requests that reach a local server, by path, and
// how many of one path were being answered at once.
type testHits struct {
	mu    sync.Mutex
	n     map[string]int
	now   map[string]int
	most  map[string]int
	last  time.Time
	pause time.Duration // how long an answer takes
}

func (h *testHits) serve(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	h.mu.Lock()
	h.n[p]++
	h.now[p]++
	h.most[p] = max(h.most[p], h.now[p])
	h.last = time.Now()
	pause := h.pause
	h.mu.Unlock()
	time.Sleep(pause)
	h.mu.Lock()
	h.now[p]--
	h.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// settle waits for the core's own tests of a start or a reload to be over,
// and returns the counts from then.
func (h *testHits) settle(t *testing.T) map[string]int {
	t.Helper()
	for end := time.Now().Add(40 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		h.mu.Lock()
		quiet := !h.last.IsZero() && time.Since(h.last) > 3*time.Second
		if quiet {
			defer h.mu.Unlock()
			clear(h.most)
			return maps.Clone(h.n)
		}
		h.mu.Unlock()
		if time.Now().After(end) {
			t.Fatal("the test requests never stopped")
		}
	}
}

// since is what arrived after before, by path.
func (h *testHits) since(before map[string]int) (d, most map[string]int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	d = map[string]int{}
	for p, n := range h.n {
		if n -= before[p]; n > 0 {
			d[p] = n
		}
	}
	return d, maps.Clone(h.most)
}

// speedApp is routingApp with every route tested against a local server:
// the default route on /t/default, the others on /t/<id>, and no other
// sites. A test is one request: with unified delay, bowel's default, the
// core sends a second one on the same connection and times that.
func speedApp(t *testing.T, prepare func(*settings.Settings)) (*App, map[string]NodeView, *testHits) {
	h := &testHits{n: map[string]int{}, now: map[string]int{}, most: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(h.serve))
	t.Cleanup(srv.Close)
	a, n := routingApp(t, func(s *settings.Settings) {
		s.TestURL, s.UnifiedDelay = srv.URL+"/t/default", false
		s.RouteTargets = map[string][]routes.Target{}
		for _, id := range []string{"ai", "media", "dev"} {
			s.RouteTargets[id] = []routes.Target{{Name: id, URL: srv.URL + "/t/" + id}}
		}
		if prepare != nil {
			prepare(s)
		}
	})
	return a, n, h
}

// 全部测速 asks each of the route's nodes once, on that route's main
// target, and no more of them at once than the limit: here one.
func TestCoreTestRouteGoesNodeByNode(t *testing.T) {
	saved := testWorkers
	testWorkers = 1
	t.Cleanup(func() { testWorkers = saved })
	a, _, h := speedApp(t, nil)
	before := h.settle(t)
	h.mu.Lock()
	h.pause = 100 * time.Millisecond
	h.mu.Unlock()
	if err := a.testRoute(context.Background(), "ai"); err != nil {
		t.Fatal(err)
	}
	got, most := h.since(before)
	if len(got) != 1 || got["/t/ai"] != 3 {
		t.Errorf("requests: %v, want 3 on /t/ai and nothing else", got)
	}
	if most["/t/ai"] != 1 {
		t.Errorf("%d at once, want one after another", most["/t/ai"])
	}
	for _, n := range a.snapshot().Nodes {
		if m := n.On("ai"); !m.Tested || m.Delay == 0 {
			t.Errorf("%s shows no result on the route: %+v", n.Display, m)
		}
	}
}

// What the core's own check of a provider's nodes found shows once the
// check is over, also when the providers' lists were read just before it:
// by themselves they are read again only every nodesEvery.
func TestCoreHealthCheckShowsItsResults(t *testing.T) {
	a, _, h := speedApp(t, nil)
	h.settle(t)
	a.readTests()
	tests := func() map[string]int {
		out := map[string]int{}
		for _, n := range a.snapshot().Nodes {
			out[n.Display] = len(n.On("ai").History)
		}
		return out
	}
	before := tests()
	a.healthCheck(a.snapshot().Nodes[0].Provider)
	after := tests()
	for n, had := range before {
		if after[n] <= had {
			t.Errorf("%s shows %d tests after the check, %d before it", n, after[n], had)
		}
	}
}

// A test's result is in the list once the test is over, whatever else
// refreshes at the time: a refresh that read the list before the result
// came does not keep that list over the newer one, nor count as the read
// the result asked for.
func TestCoreResultsOutlastOtherRefreshes(t *testing.T) {
	a, nodes, h := speedApp(t, nil)
	h.settle(t)
	stop := make(chan struct{})
	var others sync.WaitGroup
	for range 3 {
		others.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					a.refresh()
				}
			}
		})
	}
	defer others.Wait()
	defer close(stop)
	url := mainURLs(a.settings.Get())["ai"]
	node := nodes["JP"].Name
	for i := range 40 {
		asked := time.Now()
		a.tests.Now(context.Background(), []speed.Target{{Node: node, URL: url}})
		a.readTests()
		a.mu.Lock()
		got := speed.Tested(a.nodeProxies[node], url)
		a.mu.Unlock()
		if got.Before(asked) {
			t.Fatalf("test %d: the list has one from %v before it was asked for", i, asked.Sub(got))
		}
	}
}

// viewingApp is speedApp with its pings noted instead of sent, and a site
// no group of the core tests.
func viewingApp(t *testing.T) (a *App, node speed.Target, h *testHits, pinged func() []string) {
	a, n, h := speedApp(t, nil)
	var mu sync.Mutex
	var pings []string
	a.pinger = speed.New(1, func(n string) bool {
		mu.Lock()
		defer mu.Unlock()
		pings = append(pings, n)
		return true
	})
	site := strings.TrimSuffix(a.settings.Get().TestURL, "/t/default") + "/t/site"
	return a, speed.Target{Node: n["JP"].Name, URL: site}, h, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(pings)
	}
}

// refreshFor is the app's own refreshes, for d.
func refreshFor(a *App, d time.Duration) {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		a.refresh()
	}
}

// With the window showing, what it draws is tested when it is due, and
// nothing else: one row is one request and one ping.
func TestCoreViewingAsksOnlyForWhatIsDrawn(t *testing.T) {
	a, row, h, pinged := viewingApp(t)
	before := h.settle(t)
	a.winShown.Store(true)
	a.setViewing("window", viewing{tests: []speed.Target{row}, pings: []string{row.Node}})
	refreshFor(a, 3*time.Second)
	a.setViewing("window", viewing{tests: []speed.Target{row}, pings: []string{row.Node}}) // drawn again: just tested
	refreshFor(a, 2*time.Second)
	if got, _ := h.since(before); len(got) != 1 || got["/t/site"] != 1 {
		t.Errorf("requests: %v, want 1 on /t/site and nothing else", got)
	}
	if got := pinged(); !slices.Equal(got, []string{row.Node}) {
		t.Errorf("pings: %v, want one of %s", got, row.Node)
	}
	a.mu.Lock()
	tests := a.proxies[row.Node].HistoryOf(row.URL)
	a.mu.Unlock()
	if len(tests) != 1 || tests[0].Delay == 0 {
		t.Errorf("the node's tests of the site, as read from the core: %+v", tests)
	}
}

// A window that is hidden keeps nothing tested, whatever it drew last;
// shown again, it does.
func TestCoreViewingStopsWhenTheWindowHides(t *testing.T) {
	a, row, h, pinged := viewingApp(t)
	before := h.settle(t)
	a.setViewing("window", viewing{tests: []speed.Target{row}, pings: []string{row.Node}})
	refreshFor(a, 3*time.Second)
	if got, _ := h.since(before); len(got) != 0 || len(pinged()) != 0 {
		t.Fatalf("hidden, it asked for %v and pinged %v", got, pinged())
	}
	a.winShown.Store(true)
	a.keepMeasured() // as the next refresh of the providers' lists does
	refreshFor(a, 3*time.Second)
	if got, _ := h.since(before); len(got) != 1 || got["/t/site"] != 1 || len(pinged()) != 1 {
		t.Errorf("shown again: requests %v, pings %v; want one of each", got, pinged())
	}
}

// A core that reloads has lost what it measured: what the window still
// shows is asked for again then, not a test interval later.
func TestCoreViewingAsksAgainAfterTheCoreReloads(t *testing.T) {
	a, row, h, _ := viewingApp(t)
	before := h.settle(t)
	a.winShown.Store(true)
	a.setViewing("window", viewing{tests: []speed.Target{row}, pings: []string{row.Node}})
	refreshFor(a, 3*time.Second)
	if got, _ := h.since(before); got["/t/site"] != 1 {
		t.Fatalf("requests: %v, want 1 on /t/site", got)
	}
	if _, err := a.settings.Update(func(s *settings.Settings) { s.URLTestTolerance++ }); err != nil {
		t.Fatal(err)
	}
	if err := a.applyConfig(); err != nil { // as a change of the settings does
		t.Fatal(err)
	}
	refreshFor(a, 3*time.Second)
	if got, _ := h.since(before); got["/t/site"] != 2 {
		t.Errorf("after the reload: %d on /t/site, want it asked for again", got["/t/site"])
	}
	a.mu.Lock()
	tests := a.proxies[row.Node].HistoryOf(row.URL)
	a.mu.Unlock()
	if len(tests) == 0 || tests[len(tests)-1].Delay == 0 {
		t.Errorf("the node's tests of the site after the reload: %+v", tests)
	}
}

// With nothing on screen and no traffic, bowel tests one thing: the node a
// route was fixed on, once per test interval. The routes on automatic are
// the core's.
func TestCoreIdleKeepsOnlyFixedNodesTested(t *testing.T) {
	a, n, h := speedApp(t, func(s *settings.Settings) { s.URLTestInterval = 10 })
	if err := a.selectNode("ai", n["JP"].Name); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	before := h.settle(t)
	for end := time.Now().Add(24 * time.Second); time.Now().Before(end); time.Sleep(time.Second) {
		a.mu.Lock()
		a.nodesAt = time.Time{} // as if the providers' lists were due each time
		a.mu.Unlock()
		a.refresh()
	}
	time.Sleep(500 * time.Millisecond)
	got, _ := h.since(before)
	if d := got["/t/ai"]; len(got) != 1 || d < 2 || d > 3 {
		t.Errorf("requests in 24 s at an interval of 10 s: %v, want 2 or 3 on /t/ai and nothing else", got)
	}
}

// A change that leaves the core's config as it was, as the system proxy's
// switch does, leaves the core alone: no reload, and so none of the tests
// the core runs of every node when it loads its providers (#200). A change
// that is in the config still reloads it, and applyConfig always does.
func TestCoreUnchangedConfigIsNotReloaded(t *testing.T) {
	a, _, h := speedApp(t, nil)
	before := h.settle(t)
	pid := a.core.Status().PID
	for range 3 {
		if err := a.applyConfigIfChanged(); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(3 * time.Second) // what a reload would have tested would show by now
	if got, _ := h.since(before); len(got) != 0 {
		t.Fatalf("an unchanged config: requests %v, want none", got)
	}
	if got := a.core.Status().PID; got != pid {
		t.Fatalf("the core's pid went %d → %d", pid, got)
	}

	// The same config, asked for as applyConfig asks: the core loads it.
	if err := a.applyConfig(); err != nil {
		t.Fatal(err)
	}
	if !h.arrives(before, "/t/default") {
		t.Fatal("applyConfig: the core did not test its nodes, as a reload has it do")
	}
	after := h.settle(t)

	// A change of the config, asked for as the switches ask.
	if _, err := a.settings.Update(func(s *settings.Settings) { s.URLTestTolerance++ }); err != nil {
		t.Fatal(err)
	}
	if err := a.applyConfigIfChanged(); err != nil {
		t.Fatal(err)
	}
	if !h.arrives(after, "/t/default") {
		t.Error("a changed config: the core did not test its nodes, as a reload has it do")
	}
}

// arrives waits a while for a request on path after before.
func (h *testHits) arrives(before map[string]int, path string) bool {
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if got, _ := h.since(before); got[path] > 0 {
			return true
		}
	}
	return false
}

// A provider's 测速 asks each of its nodes once, on the default route's
// main target, and pings them.
func TestCoreTestProvider(t *testing.T) {
	a, n, h := speedApp(t, nil)
	var mu sync.Mutex
	var pings []string
	a.pinger = speed.New(1, func(n string) bool {
		mu.Lock()
		defer mu.Unlock()
		pings = append(pings, n)
		return true
	})
	before := h.settle(t)
	id := providerOf(n["JP"].Name)
	want := 0
	for _, v := range a.snapshot().Nodes {
		if v.Provider == id {
			want++
		}
	}
	if err := a.testProvider(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	got, _ := h.since(before)
	if want == 0 || len(got) != 1 || got["/t/default"] != want {
		t.Errorf("requests: %v, want %d on /t/default and nothing else", got, want)
	}
	pinged := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(pings)
	}
	for end := time.Now().Add(10 * time.Second); pinged() < want && time.Now().Before(end); { // they may still be going
		time.Sleep(10 * time.Millisecond)
	}
	if got := pinged(); got != want {
		t.Errorf("%d pings, want %d", got, want)
	}
	if a.busy("test-provider:" + id) {
		t.Errorf("still marked as testing")
	}
	if err := a.testProvider(context.Background(), "nope"); err == nil {
		t.Errorf("a provider without nodes was tested")
	}
}

// Issue 580: a 测速 is over once its nodes answered the target. Servers that
// ignore a ping keep theirs open for seconds each, and those that come late
// show as they come.
func TestCoreTestDoesNotWaitForPings(t *testing.T) {
	a, n, _ := speedApp(t, nil)
	hold := make(chan struct{})
	t.Cleanup(func() { close(hold) })
	a.pinger = speed.New(1, func(string) bool { <-hold; return true })
	id := providerOf(n["JP"].Name)
	for what, test := range map[string]func(context.Context) error{
		"test-provider:" + id: func(ctx context.Context) error { return a.testProvider(ctx, id) },
		"test:ai":             func(ctx context.Context) error { return a.testRoute(ctx, "ai") },
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		if err := test(ctx); err != nil {
			t.Errorf("%s waits for the pings: %v", what, err)
		}
		cancel()
		if a.busy(what) {
			t.Errorf("%s is still marked as testing", what)
		}
	}
}

// A config whose nodes all come from its own subscriptions, in use: its
// row lists those nodes, and its 测速 tests them. They carry no source's
// marker, as the core has them under the config's names.
func TestCoreTestProviderOfImportedSubscriptions(t *testing.T) {
	a, _, h := speedApp(t, nil)
	ctx := context.Background()
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "proxies:\n  - {name: R1, type: direct}\n  - {name: R2, type: direct}\n")
	}))
	t.Cleanup(sub.Close)
	conf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `proxies: []
proxy-providers:
  airport: {type: http, url: `+sub.URL+`/nodes, interval: 3600}
proxy-groups:
  - {name: G, type: select, use: [airport]}
rules:
  - MATCH,G
`)
	}))
	t.Cleanup(conf.Close)
	v, err := a.addProvider(ctx, conf.URL+"/full")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.setImportedRouting(v.ID); err != nil {
		t.Fatal(err)
	}
	var listed int
	for end := time.Now().Add(20 * time.Second); listed != 2 && time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		a.refresh()
		a.mu.Lock()
		listed = len(a.provNodes[v.ID])
		a.mu.Unlock()
	}
	if listed != 2 {
		t.Fatalf("the config's row lists %d nodes, want R1 and R2", listed)
	}
	before := h.settle(t)
	if err := a.testProvider(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := h.since(before); got["/t/default"] != 2 {
		t.Errorf("requests: %v, want 2 on /t/default", got)
	}
}

// Two nodes: the system's resolver knows the name of one, and the DNS
// server the settings give the nodes' names knows the other's. The core
// connects to the address that server gives, so the ping goes there and not
// where the system's says: by the list for all the nodes' names, and by a
// pattern. With no such server set the system's is asked, as before.
func TestCorePingAsksTheNodesOwnServers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := ping.ICMP(ctx, "127.0.0.1", "", time.Second); err != nil {
		t.Skip("ping can't send here:", err)
	}
	system, _ := nameServer(t, map[string]string{"system.bowel.test. A": "127.0.0.1"})
	own, _ := nameServer(t, map[string]string{"own.bowel.test. A": "127.0.0.1"})
	systemDNS(t, system)
	a, _ := routingApp(t, func(s *settings.Settings) { s.DevOff = true })
	closed, err := core.FreePort()
	if err != nil {
		t.Fatal(err)
	}
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "proxies:\n")
		for _, name := range []string{"system", "own"} {
			_, _ = io.WriteString(w, "  - {name: "+name+", type: http, server: "+name+".bowel.test, port: "+strconv.Itoa(closed)+"}\n")
		}
	}))
	t.Cleanup(sub.Close)
	pv, err := a.addProvider(ctx, sub.URL+"/names")
	if err != nil {
		t.Fatal(err)
	}
	a.refresh()
	nodes := map[string]string{} // as the provider names it → as the list does
	for _, n := range a.snapshot().Nodes {
		if n.Provider == pv.ID {
			nodes[display(n.Name)] = n.Name
		}
	}
	if nodes["system"] == "" || nodes["own"] == "" {
		t.Fatalf("the provider's nodes are not listed: %v", nodes)
	}
	answers := func(node string) bool {
		t.Helper()
		if !a.pingNode(nodes[node]) {
			t.Fatalf("%s was not pinged", node)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.pings[nodes[node]].ms > 0
	}
	if !answers("system") || answers("own") {
		t.Fatal("with no servers for the nodes' names, the ping did not go where the system's resolver says")
	}
	for _, c := range []struct {
		name            string
		servers, policy []string
	}{
		{"servers", []string{own}, nil},
		{"policy", nil, []string{"+.bowel.test=" + own}},
	} {
		if err := a.updateSettings(func(s *settings.Settings) {
			s.ProxyNameservers, s.ProxyNameserverPolicy = c.servers, c.policy
		}); err != nil {
			t.Fatal(err)
		}
		if !answers("own") {
			t.Errorf("%s: no answer to the ping of the node only the nodes' own server knows", c.name)
		}
		if answers("system") {
			t.Errorf("%s: the ping went where the system's resolver says, for a node the nodes' own server does not know", c.name)
		}
	}
}

// Where the nodes' policy has more than one pattern for a name, the core
// and a ping's lookup ask the same server for it: the closer pattern's,
// and of two as close (+.x is both x and .x) the one the config lists
// later, which is sorted.
func TestCorePingAsksTheServerTheCoreAsks(t *testing.T) {
	var mu sync.Mutex
	asked := map[string][]string{} // server → the names it was asked for
	server := func(label string) string {
		conn, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		srv := &dns.Server{PacketConn: conn, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, q *dns.Msg) {
			name := strings.ToLower(q.Question[0].Name)
			mu.Lock()
			if !slices.Contains(asked[label], name) {
				asked[label] = append(asked[label], name)
			}
			mu.Unlock()
			m := new(dns.Msg).SetReply(q)
			if q.Question[0].Qtype == dns.TypeA {
				m.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: q.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60}, A: net.IPv4(127, 0, 0, 1)}}
			}
			_ = w.WriteMsg(m)
		})}
		go func() { _ = srv.ActivateAndServe() }()
		t.Cleanup(func() { _ = srv.Shutdown() })
		return conn.LocalAddr().String()
	}
	x, y := server("x"), server("y")
	policy := []string{
		".t1.test=" + x, "+.t1.test=" + y,
		"t2.test=" + x, "+.t2.test=" + y,
		"+.t3.test=" + x, ".t3.test=" + y,
		"+.t4.test=" + x, "t4.test=" + y,
		"*.t5.test=" + y, "+.t5.test=" + x,
	}
	want := map[string][]string{
		"x": {"a.t1.test.", "a.t4.test.", "b.a.t5.test.", "t2.test."},
		"y": {"a.t3.test.", "a.t5.test.", "t4.test."},
	}
	hosts := []string{"a.t1.test", "t2.test", "a.t3.test", "t4.test", "a.t4.test", "a.t5.test", "b.a.t5.test"}
	taken := func() map[string][]string {
		mu.Lock()
		defer mu.Unlock()
		got := asked
		asked = map[string][]string{}
		for _, names := range got {
			slices.Sort(names)
		}
		return got
	}
	var o core.Options
	nodeErrors(t, func(s *settings.Settings) { s.ProxyNameserverPolicy = policy; o = s.Options }, hosts...)
	if got := taken(); !maps.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Fatalf("the core asked %v, want %v", got, want)
	}
	for _, h := range hosts {
		ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
		ip, ours, err := nodedns.Lookup(ctx, o, h, "")
		cancel()
		if !ours || err != nil || ip != "127.0.0.1" {
			t.Errorf("%s: %q, asked %v, %v; want 127.0.0.1", h, ip, ours, err)
		}
	}
	if got := taken(); !maps.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Errorf("a ping's lookup asked %v, the core %v", got, want)
	}
}
