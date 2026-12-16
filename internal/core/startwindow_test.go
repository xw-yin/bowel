package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/oboo/moho/internal/routes"
)

// farFiles serves body at every path once delay has passed, as a
// subscription or a rule set far away does.
func farFiles(t *testing.T, delay time.Duration, body string) string {
	t.Helper()
	gone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(delay):
			io.WriteString(w, body)
		case <-gone:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(gone); srv.Close() })
	return srv.URL
}

// realManager is a manager of the bundled core, stopped when the test ends.
func realManager(t *testing.T) *Manager {
	t.Helper()
	bin := coreBin(t)
	dir, err := os.MkdirTemp("", "moho") // short enough for a unix socket
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	geo(t, dir)
	m, err := New(bin, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Stop)
	return m
}

// builtWith is BuildConfig's config for in, changed by edit.
func builtWith(t *testing.T, in Input, edit func(cfg map[string]any)) []byte {
	t.Helper()
	b, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	edit(cfg)
	b, _ = yaml.Marshal(cfg)
	return b
}

func webServer(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") }))
	t.Cleanup(srv.Close)
	return srv
}

func through(proxy string) *http.Client {
	u, _ := url.Parse(proxy)
	return &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}}
}

func get(c *http.Client, url string) (string, error) {
	res, err := c.Get(url)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return fmt.Sprintf("%d %s", res.StatusCode, body), nil
}

// A rule set that still has to come down when the core opens its ports:
// the core takes connections then and closes them unanswered until it has
// it. A core Bowel calls running carries the first request.
func TestStartedCoreForwards(t *testing.T) {
	m := realManager(t)
	web := webServer(t)
	far := farFiles(t, 1500*time.Millisecond, "payload:\n  - '+.blocked.example'\n")
	mixed, _ := FreePort()
	probe, _ := FreePort()
	cfg := builtWith(t, Input{Routes: routes.Template(), Mode: "rule", MixedPort: mixed, ProbePort: probe, LogLevel: "info",
		TestURL: web.URL, Controller: m.ControllerFields()}, func(cfg map[string]any) {
		cfg["rule-providers"] = map[string]any{"far": map[string]any{"type": "http", "behavior": "domain", "url": far, "path": "./far.yaml"}}
		cfg["rules"] = []string{"RULE-SET,far,REJECT", "MATCH,DIRECT"}
	})
	if err := m.Apply(cfg); err != nil {
		t.Fatalf("start: %v\n%s", err, m.logs.last(10))
	}
	if got, err := get(through(fmt.Sprintf("http://127.0.0.1:%d", mixed)), web.URL); got != "200 ok" {
		t.Fatalf("the first request once running: %q, %v\n%s", got, err, m.logs.last(20))
	}
}

// The core keeps a fastest group's pick for 10 s, and a pick made before
// the group's nodes were loaded is its empty fallback: direct for a route's
// fastest group, which would take traffic past every node, and refusal for
// a composite node's fastest entry. Starting the core picks nothing then:
// once it runs, both groups are on their node and traffic goes by it.
func TestStartLeavesFastestGroupsAlone(t *testing.T) {
	m := realManager(t)
	web := webServer(t)
	nodePort, _ := FreePort()
	mixed, _ := FreePort()
	probe, _ := FreePort()
	far := farFiles(t, 1500*time.Millisecond, fmt.Sprintf("proxies:\n  - {name: HK 1, type: socks5, server: 127.0.0.1, port: %d}\n", nodePort))
	var auto string
	for _, r := range routes.Template() {
		if r.ID == routes.Default {
			auto = routes.Auto(r)
		}
	}
	in := Input{Providers: []ProviderRef{{ID: "air", Path: "/store/air.txt"}}, Entries: []Entry{{ID: "c1", Provider: "air", Nodes: []string{"HK 1"}, Fastest: true}},
		Routes: routes.Template(), Mode: "rule", MixedPort: mixed, ProbePort: probe, LogLevel: "info", TestURL: web.URL, Controller: m.ControllerFields()}
	cfg := builtWith(t, in, func(cfg map[string]any) {
		p := cfg["proxy-providers"].(map[string]any)["p-air"].(map[string]any)
		// Bowel's are files: here one that takes its time to come down,
		// and DIRECT, since a download goes by the rules otherwise, which
		// would ask the fastest group for its node themselves.
		p["type"], p["url"], p["path"], p["proxy"] = "http", far, "./air.yaml", "DIRECT"
		// The node is a listener of the core's own that leaves by an
		// outbound of its own, so that the log says what went by it.
		cfg["proxies"] = []any{map[string]any{"name": "node-out", "type": "direct"}}
		cfg["listeners"] = append(cfg["listeners"].([]any),
			map[string]any{"name": "node-in", "type": "socks", "listen": "127.0.0.1", "port": nodePort, "proxy": "node-out"})
		cfg["rules"] = []string{"MATCH," + auto}
	})
	if err := m.Apply(cfg); err != nil {
		t.Fatalf("start: %v\n%s", err, m.logs.last(10))
	}
	// By the node's own listener, which no fastest group is on the way of.
	nodeIn := through(fmt.Sprintf("socks5://127.0.0.1:%d", nodePort))
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if got, _ := get(nodeIn, web.URL); got == "200 ok" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the core never forwards\n%s", m.logs.last(20))
		}
	}
	c, _ := m.Client()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	px, err := c.Proxies(ctx)
	if err != nil {
		t.Fatal(err)
	}
	node := "HK 1" + NodeSep + "air"
	for _, g := range []string{auto, EntryGroup("c1")} {
		if now := px[g].Now; now != node {
			t.Errorf("%s is on %q, not on %q", g, now, node)
		}
	}
	webPort := web.URL[strings.LastIndex(web.URL, ":")+1:]
	if got, err := get(through(fmt.Sprintf("http://127.0.0.1:%d", mixed)), web.URL); got != "200 ok" {
		t.Fatalf("through the fastest group: %q, %v", got, err)
	}
	var lines []string
	for i := 0; i < 40; i++ { // the core writes its log a moment after it answers
		lines = m.Logs()
		if slices.ContainsFunc(lines, func(l string) bool {
			return strings.Contains(l, ":"+webPort+" ") && strings.Contains(l, "using node-out")
		}) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, l := range lines {
		if strings.Contains(l, ":"+webPort+" ") && strings.Contains(l, "COMPATIBLE") {
			t.Errorf("went direct: %s", l)
		}
	}
	if !slices.ContainsFunc(lines, func(l string) bool {
		return strings.Contains(l, ":"+webPort+" ") && strings.Contains(l, "using node-out")
	}) {
		t.Errorf("the node did not carry the request:\n%s", strings.Join(lines, "\n"))
	}
}

// A rule set that can't come down holds the core's forwarding back for as
// long as the core tries it (20 s). The start waits no longer for that than
// a reload does, and the core is then running and said to be loading, as
// after a reload that took too long, not failed to start.
func TestStartOutwaitsNoFarRuleSet(t *testing.T) {
	m := realManager(t)
	m.ReloadWait = 2 * time.Second
	far := farFiles(t, time.Hour, "")
	mixed, _ := FreePort()
	probe, _ := FreePort()
	cfg := builtWith(t, Input{Routes: routes.Template(), Mode: "rule", MixedPort: mixed, ProbePort: probe, LogLevel: "info",
		TestURL: "http://t", Controller: m.ControllerFields()}, func(cfg map[string]any) {
		cfg["rule-providers"] = map[string]any{"far": map[string]any{"type": "http", "behavior": "domain", "url": far, "path": "./far.yaml"}}
		cfg["rules"] = []string{"RULE-SET,far,REJECT", "MATCH,DIRECT"}
	})
	began := time.Now()
	err := m.Apply(cfg)
	took := time.Since(began)
	if err != nil {
		t.Fatalf("start: %v\n%s", err, m.logs.last(10))
	}
	if s := m.Status(); s.State != Running {
		t.Fatalf("after the start: %+v", s)
	}
	if !m.Loading() {
		t.Error("the core is not said to be loading")
	}
	if m.Loaded(cfg) {
		t.Error("the config is said to be in in full")
	}
	if took > 5*time.Second {
		t.Errorf("the start took %v", took)
	}
}

// A core that is running and still loading (TestStartOutwaitsNoFarRuleSet)
// stops being said to load once it forwards: its rule set came down after
// the start stopped waiting.
func TestSlowStartEndsLoading(t *testing.T) {
	m := realManager(t)
	m.ReloadWait = time.Second
	web := webServer(t)
	far := farFiles(t, 3*time.Second, "payload:\n  - '+.blocked.example'\n")
	mixed, _ := FreePort()
	probe, _ := FreePort()
	cfg := builtWith(t, Input{Routes: routes.Template(), Mode: "rule", MixedPort: mixed, ProbePort: probe, LogLevel: "info",
		TestURL: web.URL, Controller: m.ControllerFields()}, func(cfg map[string]any) {
		cfg["rule-providers"] = map[string]any{"far": map[string]any{"type": "http", "behavior": "domain", "url": far, "path": "./far.yaml"}}
		cfg["rules"] = []string{"RULE-SET,far,REJECT", "MATCH,DIRECT"}
	})
	var loaded atomic.Int32
	m.OnLoaded = func() { loaded.Add(1) }
	if err := m.Apply(cfg); err != nil {
		t.Fatalf("start: %v\n%s", err, m.logs.last(10))
	}
	if !m.Loading() {
		t.Fatal("the core is not said to be loading")
	}
	if _, err := m.Groups(context.Background()); !errors.Is(err, ErrLoading) {
		t.Errorf("the groups were read while loading: %v", err)
	}
	for deadline := time.Now().Add(10 * time.Second); m.Loading(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("still said to be loading 10 s after the rule set came down\n%s", m.logs.last(20))
		}
	}
	if n := loaded.Load(); n != 1 {
		t.Errorf("OnLoaded called %d times", n)
	}
	if _, err := m.Groups(context.Background()); err != nil {
		t.Errorf("the groups once loaded: %v", err)
	}
	if got, err := get(through(fmt.Sprintf("http://127.0.0.1:%d", mixed)), web.URL); got != "200 ok" {
		t.Fatalf("once loaded: %q, %v", got, err)
	}
}
