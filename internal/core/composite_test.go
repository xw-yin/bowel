package core

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/oboo/moho/internal/routes"
)

// compositeInput has a subscription "air" and a composite node "c1" whose
// landing is node "home" of its own file, entered through entry.
func compositeInput(entry Entry) Input {
	return Input{
		Providers: []ProviderRef{
			{ID: "air", Path: "/store/air.txt"},
			{ID: "c1", Path: "/store/c1.txt", Only: []string{"home"}, Via: EntryGroup("c1")},
		},
		Entries: []Entry{entry},
		Routes:  routes.Template(), Mode: "rule", MixedPort: 7890, TestURL: "http://t",
	}
}

type builtConfig struct {
	Providers map[string]map[string]any `yaml:"proxy-providers"`
	Groups    []map[string]any          `yaml:"proxy-groups"`
}

func buildComposite(t *testing.T, in Input) builtConfig {
	t.Helper()
	b, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	var cfg builtConfig
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func compositeGroup(cfg builtConfig, name string) map[string]any {
	for _, g := range cfg.Groups {
		if g["name"] == name {
			return g
		}
	}
	return nil
}

// A composite node is a provider of its own: the one landing node from its
// file, dialing out through its entry group, which is hidden and holds only
// the entry's nodes. The other providers stay as they were.
func TestCompositeProvider(t *testing.T) {
	cfg := buildComposite(t, compositeInput(Entry{ID: "c1", Provider: "air", Nodes: []string{"HK 1", "JP 2"}, Fastest: true}))
	c1 := cfg.Providers["p-c1"]
	if c1["filter"] != "^(?:home)$" {
		t.Errorf("filter = %v", c1["filter"])
	}
	ov, _ := c1["override"].(map[string]any)
	if ov["dialer-proxy"] != "bowel-entry-c1" || ov["additional-suffix"] != NodeSep+"c1" {
		t.Errorf("override = %v", ov)
	}
	air := cfg.Providers["p-air"]
	if _, ok := air["filter"]; ok {
		t.Errorf("a plain provider has a filter: %v", air)
	}
	if ov, _ := air["override"].(map[string]any); ov["dialer-proxy"] != nil {
		t.Errorf("a plain provider dials through %v", ov["dialer-proxy"])
	}
	g := compositeGroup(cfg, "bowel-entry-c1")
	if g == nil {
		t.Fatal("no entry group")
	}
	if g["type"] != "url-test" || g["hidden"] != true || g["filter"] != exactly([]string{"HK 1" + NodeSep + "air", "JP 2" + NodeSep + "air"}) {
		t.Errorf("entry group = %v", g)
	}
	if use, _ := g["use"].([]any); len(use) != 1 || use[0] != "p-air" {
		t.Errorf("the entry uses %v", g["use"])
	}
	// The composite node is a node like any other: the routes take it.
	for _, gr := range cfg.Groups {
		if gr["name"] == routes.Group(routes.Template()[0]) {
			if use, _ := gr["use"].([]any); !slices.Contains(use, any("p-c1")) {
				t.Errorf("%v does not use the composite node", gr["name"])
			}
		}
	}
}

// A fixed entry is a select of the one node; an entry with no node left is
// no way out, not another one.
func TestCompositeEntries(t *testing.T) {
	g := compositeGroup(buildComposite(t, compositeInput(Entry{ID: "c1", Provider: "air", Nodes: []string{"HK 1"}})), "bowel-entry-c1")
	if g["type"] != "select" || g["filter"] != exactly([]string{"HK 1" + NodeSep + "air"}) {
		t.Errorf("fixed entry = %v", g)
	}
	g = compositeGroup(buildComposite(t, compositeInput(Entry{ID: "c1", Provider: "air", Fastest: true})), "bowel-entry-c1")
	if p, _ := g["proxies"].([]any); g["use"] != nil || g["empty-fallback"] != nil || len(p) != 1 || p[0] != "REJECT" {
		t.Errorf("empty entry = %v", g)
	}
}

// An entry with nodes to take says what it is when the core finds none of
// them (#481): REJECT, not the core's own COMPATIBLE, which goes direct. It
// is not one of the group's members, so a fixed entry still starts on its
// node.
func TestCompositeEntryFallback(t *testing.T) {
	for name, entry := range map[string]Entry{
		"fixed":   {ID: "c1", Provider: "air", Nodes: []string{"HK 1"}},
		"fastest": {ID: "c1", Provider: "air", Nodes: []string{"HK 1", "JP 2"}, Fastest: true},
	} {
		g := compositeGroup(buildComposite(t, compositeInput(entry)), "bowel-entry-c1")
		if g["empty-fallback"] != "REJECT" {
			t.Errorf("%s entry falls back to %v: %v", name, g["empty-fallback"], g)
		}
		if g["proxies"] != nil {
			t.Errorf("%s entry has members besides its nodes: %v", name, g["proxies"])
		}
	}
}

// Under a provider's own routing the entry groups are there as well.
func TestCompositeImported(t *testing.T) {
	im, err := ParseImported([]byte("proxies:\n  - {name: A, type: direct}\nproxy-groups:\n  - {name: G, type: select, proxies: [A]}\nrules:\n  - MATCH,G\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	in := compositeInput(Entry{ID: "c1", Provider: "air", Nodes: []string{"HK 1"}})
	in.Imported = im
	if compositeGroup(buildComposite(t, in), "bowel-entry-c1") == nil {
		t.Error("no entry group under imported routing")
	}
}

// compositeRun is what a request through composite node c1 got from the real
// core, and what the core logged.
type compositeRun struct {
	body                 string
	err                  error
	log                  string
	landingPort, webPort string
}

// saw is whether the log has a connection to port to that left by via.
func (r compositeRun) saw(to, via string) bool {
	return slices.ContainsFunc(strings.Split(r.log, "\n"), func(l string) bool {
		return strings.Contains(l, fmt.Sprintf(":%s ", to)) && strings.Contains(l, "using "+via)
	})
}

// runComposite sends one request through composite node c1 of the real core:
// a SOCKS5 entry and a Shadowsocks landing, both listeners of the same core,
// each leaving by a direct outbound of its own so that the log says which one
// carried what. air is the entry provider's file, with %d where the entry's
// port goes; "" leaves the file missing. It asks again until it gets an answer
// or patience is over.
func runComposite(t *testing.T, entry Entry, air string, patience time.Duration) compositeRun {
	t.Helper()
	bin, geo := bundledMihomo(t)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") }))
	defer web.Close()
	ports := make([]int, 4)
	for i := range ports {
		p, err := FreePort()
		if err != nil {
			t.Fatal(err)
		}
		ports[i] = p
	}
	mixed, probe, entryPort, landingPort := ports[0], ports[1], ports[2], ports[3]
	dir := coreDir(t, geo)
	write := func(name, s string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	airPath := filepath.Join(dir, "air.txt")
	if air != "" {
		write("air.txt", fmt.Sprintf(air, entryPort))
	}
	// ss://aes-128-gcm:testpass@127.0.0.1:port#home, as a link file has it
	c1 := write("c1.txt", fmt.Sprintf("ss://YWVzLTEyOC1nY206dGVzdHBhc3M@127.0.0.1:%d#home\nss://YWVzLTEyOC1nY206dGVzdHBhc3M@127.0.0.1:%d#other\n", landingPort, landingPort))
	in := compositeInput(entry)
	in.Providers[0].Path, in.Providers[1].Path = airPath, c1
	in.MixedPort, in.ProbePort, in.FindProcess, in.LogLevel = mixed, probe, "off", "info"
	b, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	// The test's own ways in and out, and a group that sends everything
	// to the composite node.
	cfg["proxies"] = []any{
		map[string]any{"name": "entry-out", "type": "direct"},
		map[string]any{"name": "landing-out", "type": "direct"},
	}
	listeners, _ := cfg["listeners"].([]any)
	cfg["listeners"] = append(listeners,
		map[string]any{"name": "entry-in", "type": "socks", "listen": "127.0.0.1", "port": entryPort, "udp": true, "proxy": "entry-out"},
		map[string]any{"name": "landing-in", "type": "shadowsocks", "listen": "127.0.0.1", "port": landingPort, "cipher": "aes-128-gcm", "password": "testpass", "udp": true, "proxy": "landing-out"},
	)
	groups, _ := cfg["proxy-groups"].([]any)
	cfg["proxy-groups"] = append(groups, map[string]any{"name": "via-composite", "type": "select", "use": []string{"p-c1"}})
	cfg["rules"] = []string{"MATCH,via-composite"}
	b, _ = yaml.Marshal(cfg)
	path := write("config.yaml", string(b))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var log lockedBuf
	cmd := exec.CommandContext(ctx, bin, "-d", dir, "-f", path)
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	defer cancel()
	up := false
	for i := 0; i < 100 && !up; i++ {
		if c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", mixed), 100*time.Millisecond); err == nil {
			c.Close()
			up = true
		} else {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if !up {
		t.Fatalf("the core did not start:\n%s", log.String())
	}
	// Through the entry's own listener, which leaves c1 out of it.
	ready := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer ready.Close()
	socks, _ := url.Parse(fmt.Sprintf("socks5://127.0.0.1:%d", entryPort))
	awaitForwarding(t, &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(socks), DisableKeepAlives: true}}, ready.URL)
	_, webPort, _ := net.SplitHostPort(web.Listener.Addr().String())
	run := compositeRun{landingPort: fmt.Sprint(landingPort), webPort: webPort}
	proxy, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", mixed))
	client := &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
	for deadline := time.Now().Add(patience); ; time.Sleep(100 * time.Millisecond) {
		res, err := client.Get(web.URL)
		if run.err = err; err == nil {
			body, _ := io.ReadAll(res.Body)
			res.Body.Close()
			run.body = string(body)
		}
		if run.body == "ok" || time.Now().After(deadline) {
			break
		}
	}
	for i := 0; i < 40; i++ { // the core writes its log a moment after it answers
		run.log = log.String()
		if run.body != "ok" || run.saw(run.landingPort, "entry-out") && run.saw(webPort, "landing-out") && run.saw(webPort, "via-composite[home") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return run
}

const airFile = "proxies:\n  - {name: HK 1, type: socks5, server: 127.0.0.1, port: %d, udp: true}\n"

// The real core takes a composite node's traffic through its entry to its
// landing, whether the entry is one node or the fastest of several.
func TestCompositeRuns(t *testing.T) {
	for name, entry := range map[string]Entry{
		"fixed":   {ID: "c1", Provider: "air", Nodes: []string{"HK 1"}},
		"fastest": {ID: "c1", Provider: "air", Nodes: []string{"HK 1"}, Fastest: true},
	} {
		t.Run(name, func(t *testing.T) {
			// The core keeps a fastest entry's pick for 10 s, and that of one
			// asked for before its nodes were loaded is to refuse.
			r := runComposite(t, entry, airFile, 15*time.Second)
			if r.err != nil || r.body != "ok" {
				t.Fatalf("got %q, %v\n%s", r.body, r.err, r.log)
			}
			if !r.saw(r.landingPort, "entry-out") {
				t.Errorf("the entry did not carry the way to the landing:\n%s", r.log)
			}
			if !r.saw(r.webPort, "landing-out") {
				t.Errorf("the landing did not carry the request:\n%s", r.log)
			}
			if !strings.Contains(r.log, "using via-composite[home") {
				t.Errorf("the composite node did not take the request:\n%s", r.log)
			}
		})
	}
}

// An entry the core finds no node in (#481) refuses the connection: the
// landing is never dialed from this machine itself. The provider's file is
// missing, as a subscription that hasn't come down, or the entry's node is
// gone from it.
func TestCompositeEntryWithoutNodeRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		entry Entry
		air   string
	}{
		"fixed, file missing":   {Entry{ID: "c1", Provider: "air", Nodes: []string{"HK 1"}}, ""},
		"fastest, file missing": {Entry{ID: "c1", Provider: "air", Nodes: []string{"HK 1"}, Fastest: true}, ""},
		"fixed, node gone":      {Entry{ID: "c1", Provider: "air", Nodes: []string{"JP 2"}}, airFile},
		"fastest, node gone":    {Entry{ID: "c1", Provider: "air", Nodes: []string{"JP 2"}, Fastest: true}, airFile},
	} {
		t.Run(name, func(t *testing.T) {
			r := runComposite(t, c.entry, c.air, 0)
			if r.err == nil && r.body == "ok" {
				t.Errorf("the request went through with no entry:\n%s", r.log)
			}
			if r.saw(r.webPort, "landing-out") {
				t.Errorf("the landing was reached with no entry:\n%s", r.log)
			}
			// The core logs a dial that failed, not one that was refused
			// before the composite node was asked.
			if !strings.Contains(r.log, "dial via-composite") {
				t.Errorf("the composite node did not take the request:\n%s", r.log)
			}
		})
	}
}
