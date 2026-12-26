package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// failedConn is the failed connection the core's log tells of once a client
// asks a for host at port through its proxy port.
func failedConn(t *testing.T, a *App, host string, port int) Conn {
	t.Helper()
	pu, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(a.settings.Get().MixedPort))
	hc := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu), DisableKeepAlives: true}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	go func() {
		defer close(done)
		req, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://%s:%d/", host, port), nil)
		if resp, err := hc.Do(req); err == nil {
			resp.Body.Close()
		}
	}()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if i := slices.IndexFunc(a.connections(), func(c Conn) bool { return c.Host == host && c.Status == "failed" }); i >= 0 {
			return a.connections()[i]
		}
	}
	t.Fatalf("no failed connection to %s: %+v", host, a.connections())
	return Conn{}
}

// A dial that failed in a group isn't told as direct (#728): the core's log
// names what the rule pointed at, a group there and not the node it tried.
// Where the rule points at a node, or goes direct, the exit is known.
func TestFailedConnectionExit(t *testing.T) {
	refuse := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusForbidden) }))
	defer refuse.Close()
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nothing := closed.Addr().(*net.TCPAddr).Port
	closed.Close()

	a, id, serve := importedApp(t)
	serve(fmt.Sprintf(`proxies:
  - {name: Office, type: http, server: 127.0.0.1, port: %s}
  - {name: JP-01, type: direct}
proxy-groups:
  - {name: Mode, type: select, proxies: [Office]}
rules:
  - DOMAIN,node.example,Office
  - DOMAIN,live.example,JP-01
  - DOMAIN,direct.example,DIRECT
  - MATCH,Mode
`, refuse.URL[strings.LastIndex(refuse.URL, ":")+1:]))
	if err := a.updateProvider(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Hosts = []string{"live.example=127.0.0.1", "direct.example=127.0.0.1", "own.example=127.0.0.1", "mine.example=127.0.0.1"}
	}); err != nil {
		t.Fatal(err)
	}
	check := func(host string, port int, node string, unknown bool) {
		t.Helper()
		if c := failedConn(t, a, host, port); c.Node != node || c.ExitUnknown != unknown {
			t.Errorf("%s (chain %v): node %q, unknown %v, want %q, %v", host, c.Chain, c.Node, c.ExitUnknown, node, unknown)
		}
		a.onTick()
		evs := a.tick().Events
		i := slices.IndexFunc(evs, func(e Event) bool { return e.Failed && strings.HasSuffix(e.Text, host) })
		if i < 0 {
			t.Fatalf("no event of %s: %+v", host, evs)
		}
		if e := evs[i]; e.Node != node || e.ExitUnknown != unknown {
			t.Errorf("%s's event: node %q, unknown %v, want %q, %v", host, e.Node, e.ExitUnknown, node, unknown)
		}
	}

	if err := a.setImportedRouting(id); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	check("group.example", 80, "", true)
	check("node.example", 80, "Office", false)
	check("direct.example", nothing, "", false)
	// One that got through to a node of a rule's own has that node too.
	live := connTo(t, a, "live.example")
	if node, unknown := a.exitOf(live.Chains, "", false); node != "JP-01" || unknown {
		t.Errorf("live.example by %v: node %q, unknown %v", live.Chains, node, unknown)
	}

	// By bowel's own groups: one of nodes, and one that goes direct.
	if err := a.setImportedRouting(""); err != nil {
		t.Fatal(err)
	}
	var own string
	if err := a.updateSettings(func(s *settings.Settings) {
		own = s.Routing.AddGroup(s.Rules, "Own")
		s.Routing.ChangePolicy(own, func(p *routes.Policy) { p.Direct = true })
		s.Rules = append(s.Rules, routes.UserRule{Kind: routes.KindDomain, Value: "own.example", Route: own})
	}); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	check("mine.example", nothing, "", true)
	check("own.example", nothing, "", false)
}
