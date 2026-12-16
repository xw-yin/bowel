package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
)

// TestPickingKeepsTheNodesTests: ticking a node in 自动最快 → 节点 → 挑选…
// reloads the core, which drops every node's tests with its old providers.
// The nodes are the same ones: the list keeps what they measured, and
// nobody asks for it again, so the rows stay where they were while the
// user picks (#282). A change that may bring other nodes still forgets.
func TestPickingKeepsTheNodesTests(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	t.Cleanup(site.Close)
	_, port, _ := net.SplitHostPort(site.Listener.Addr().String())
	url := "http://t.bowel.test:" + port + "/204"
	a, _ := routingApp(t, func(s *settings.Settings) {
		s.Hosts = []string{"t.bowel.test=127.0.0.1"}
		s.DevOff = true
		s.RouteTargets = map[string][]routes.Target{routes.Default: {{Name: "Local", URL: url}}}
	})
	// Every test Moho asks for is counted.
	var asked atomic.Int32
	a.tests = speed.New(testWorkers, func(k speed.Target) bool { asked.Add(1); return a.testTarget(k) })
	a.tests.Idle = a.readTests
	ctx := context.Background()
	if err := a.testRoute(ctx, routes.Default); err != nil {
		t.Fatal(err)
	}
	a.refresh()

	tested := func() map[string][]mihomo.History {
		rows := a.snapshot().Nodes
		a.mu.Lock()
		defer a.mu.Unlock()
		out := map[string][]mihomo.History{}
		for _, n := range rows {
			if n.On(routes.Default).Tested {
				if h := a.nodeProxies[n.Name].HistoryOf(url); len(h) > 0 {
					out[n.Name] = slices.Clone(h)
				}
			}
		}
		return out
	}
	before := tested()
	if len(before) != 3 {
		t.Fatalf("tested %v, want the three nodes", before)
	}
	// The window shows the rows: what it draws is kept tested, but no
	// sooner than the test interval.
	var shown viewing
	for name := range before {
		shown.tests = append(shown.tests, speed.Target{Node: name, URL: url})
	}
	a.winShown.Store(true)
	a.setViewing("window", shown)
	time.Sleep(300 * time.Millisecond)
	was := asked.Load()

	// What the core has from before since: a reload leaves it nothing.
	coreTests := func(since time.Time) int {
		var n int
		if err := a.coreCall(5*time.Second, func(ctx context.Context, c *mihomo.Client) error {
			pp, err := c.ProxyProviders(ctx)
			for _, p := range pp {
				for _, node := range p.Proxies {
					for _, h := range node.HistoryOf(url) {
						if h.Time.Before(since) {
							n++
						}
					}
				}
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	var names []string
	for name := range before {
		names = append(names, name)
	}
	for i := range names {
		picked := names[:i+1]
		at := time.Now()
		changeRouting(t, a, func(p *routes.Plan) {
			p.ChangePolicy(routes.Default, func(q *routes.Policy) { q.Mode, q.Nodes = routes.ModeAuto, picked })
		})
		if n := coreTests(at); n != 0 {
			t.Fatalf("the core still has %d tests: the pick did not reload it, and the test proves nothing", n)
		}
		// The core can measure a node itself after a reload. Its new delay
		// may show, but the row must still include the original measurement.
		got := tested()
		for name, h := range before {
			if original := h[len(h)-1]; !slices.Contains(got[name], original) {
				t.Errorf("after ticking %d: %s has %v, lost %v", len(picked), name, got[name], original)
			}
		}
		a.keepMeasured()
		time.Sleep(300 * time.Millisecond)
		if n := asked.Load(); n != was {
			t.Errorf("after ticking %d the list was tested again: %d tests", len(picked), n-was)
		}
	}

	// A reload that may change the nodes forgets what they measured: the
	// core tests them again on its own, and only that shows.
	at := time.Now()
	if err := a.applyConfig(); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	a.mu.Lock()
	defer a.mu.Unlock()
	for name, n := range a.nodeProxies {
		for _, h := range n.HistoryOf(url) {
			if h.Time.Before(at) {
				t.Errorf("a full reload kept %s's test of %s", name, h.Time.Format(time.StampMilli))
			}
		}
	}
}
