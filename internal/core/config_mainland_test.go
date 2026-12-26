package core

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/geodata"
	"github.com/oboo/moho/internal/routes"
)

// siteData is a GeoSite.dat as the core reads it: lists by name, each with
// its domains, which stand for what is under them too.
func siteData(lists map[string][]string) []byte {
	sized := func(b []byte, n int, v []byte) []byte {
		b = binary.AppendUvarint(b, uint64(n)<<3|2)
		b = binary.AppendUvarint(b, uint64(len(v)))
		return append(b, v...)
	}
	var out []byte
	for _, name := range slices.Sorted(maps.Keys(lists)) {
		entry := sized(nil, 1, []byte(strings.ToUpper(name)))
		for _, d := range lists[name] {
			entry = sized(entry, 2, sized([]byte{1 << 3, 2}, 2, []byte(d)))
		}
		out = sized(out, 1, entry)
	}
	return out
}

// mainlandData puts in dir a GeoSite.dat with every list the shipped rules
// name, which the core must find, a cn list of both.example and
// home.example and, with gfw, a gfw list of both.example, and has the
// rules read it.
func mainlandData(t *testing.T, dir string, gfw bool) {
	t.Helper()
	lists := map[string][]string{}
	for _, l := range routes.Lines(routes.Build(routes.Plan{}, nil), nil) {
		if name, ok := strings.CutPrefix(l.Text, "GEOSITE,"); ok {
			lists[name] = []string{name + ".invalid"}
		}
	}
	lists["cn"] = []string{"both.example", "home.example"}
	if gfw {
		lists["gfw"] = []string{"both.example"}
	}
	if err := os.WriteFile(filepath.Join(dir, geodata.SiteFile), siteData(lists), 0o644); err != nil {
		t.Fatal(err)
	}
	oldLists, oldHolds := routes.GeoLists, routes.GeoHolds
	t.Cleanup(func() { routes.GeoLists, routes.GeoHolds = oldLists, oldHolds })
	geodata.Use(dir)
}

// Through the real core, on data made here: a domain the cn list and the
// gfw list both hold leaves by the default route's node, and one of cn
// alone goes out direct. On data with no gfw list the core starts all the
// same, the config having no line that names it, and both go out direct.
//
// The names are the web server's in hosts, and the core gives a node the
// address a name has there: a request went by the node if the node was
// asked for the server's address once more. The node's health is checked
// by another server, so that those checks don't count.
func TestMainlandBlockedOnCore(t *testing.T) {
	bin, geo := bundledMihomo(t)
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	web, probe := httptest.NewServer(ok), httptest.NewServer(ok)
	defer web.Close()
	defer probe.Close()
	at := web.Listener.Addr().String()
	_, webPort, _ := net.SplitHostPort(at)
	for _, gfw := range []bool{true, false} {
		t.Run(fmt.Sprintf("gfw=%v", gfw), func(t *testing.T) {
			node, asked := connectProxy(t)
			dir := coreDir(t, geo)
			nodes := fmt.Sprintf("proxies:\n  - {name: hop, type: http, server: 127.0.0.1, port: %d}\n", node)
			if err := os.WriteFile(filepath.Join(dir, "nodes.yaml"), []byte(nodes), 0o600); err != nil {
				t.Fatal(err)
			}
			mainlandData(t, dir, gfw)

			in := devInput("rule", devnet.Overlay{})
			in.Routes, in.UserRules = routes.Build(routes.Plan{}, nil), nil
			in.FindProcess, in.TestURL = "off", probe.URL+"/"
			in.Providers = []ProviderRef{{ID: "a", Path: "nodes.yaml"}}
			in.Options.Hosts = []string{"www.both.example=127.0.0.1", "www.home.example=127.0.0.1"}
			port, log := runCore(t, bin, dir, in)

			proxy, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
			client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
			for _, c := range []struct {
				host   string
				byNode bool
			}{{"www.both.example", gfw}, {"www.home.example", false}} {
				before, answered := asked(at), false
				for i := 0; i < 40 && !answered; i++ {
					if res, err := client.Get("http://" + net.JoinHostPort(c.host, webPort) + "/"); err == nil {
						body, _ := io.ReadAll(res.Body)
						res.Body.Close()
						answered = string(body) == "ok"
					}
					if !answered {
						time.Sleep(200 * time.Millisecond)
					}
				}
				if !answered {
					t.Fatalf("%s wasn't answered:\n%s", c.host, log.String())
				}
				if got := asked(at) > before; got != c.byNode {
					t.Errorf("%s went by the node: %v, want %v\n%s", c.host, got, c.byNode, log.String())
				}
			}
		})
	}
}

// Through the real core, with a node that carries UDP: once the default
// route refuses its QUIC, UDP 443 to a domain 国内网站 leaves to that route
// is refused as the rest of the route's is, and its UDP to another port
// still goes by the node. The core names the line as the refusals have it,
// and the line's own rule is the one 国内网站's exception is found by.
func TestMainlandBlockedQUIC(t *testing.T) {
	bin, geo := bundledMihomo(t)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") }))
	defer web.Close()
	_, webPort, _ := net.SplitHostPort(web.Listener.Addr().String())
	node, _ := socksNode(t, udpEcho(t))
	const host = "www.both.example"
	for _, block := range []bool{false, true} {
		t.Run(fmt.Sprintf("blockQuic=%v", block), func(t *testing.T) {
			dir := coreDir(t, geo)
			nodes := fmt.Sprintf("proxies:\n  - {name: hop, type: socks5, server: 127.0.0.1, port: %d, udp: true}\n", node)
			if err := os.WriteFile(filepath.Join(dir, "nodes.yaml"), []byte(nodes), 0o600); err != nil {
				t.Fatal(err)
			}
			mainlandData(t, dir, true)
			var p routes.Plan
			p.ChangePolicy(routes.Default, func(q *routes.Policy) { q.BlockQUIC = block })
			api, err := FreePort()
			if err != nil {
				t.Fatal(err)
			}
			in := devInput("rule", devnet.Overlay{})
			in.Routes, in.UserRules, in.Refused = routes.Build(p, nil), nil, Refusals{}
			in.FindProcess, in.TestURL = "off", web.URL+"/"
			in.Providers = []ProviderRef{{ID: "a", Path: "nodes.yaml"}}
			in.Options.Hosts = []string{host + "=127.0.0.1"}
			in.Finish = func(cfg map[string]any) error {
				cfg["external-controller"] = fmt.Sprintf("127.0.0.1:%d", api)
				return nil
			}
			port, log := runCore(t, bin, dir, in)

			proxy, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
			client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
			answered := false
			for i := 0; i < 40 && !answered; i++ {
				if res, err := client.Get("http://" + net.JoinHostPort(host, webPort) + "/"); err == nil {
					body, _ := io.ReadAll(res.Body)
					res.Body.Close()
					answered = string(body) == "ok"
				}
				if !answered {
					time.Sleep(200 * time.Millisecond)
				}
			}
			if !answered {
				t.Fatalf("TCP by the node wasn't answered:\n%s", log.String())
			}
			send := func(toPort int, msg string) string {
				got := ""
				for i := 0; i < 3 && got == ""; i++ {
					got = udpToName(t, port, host, toPort, msg, time.Second)
				}
				return got
			}
			switch got := send(443, "quic"); {
			case block && got != "":
				t.Errorf("its UDP 443 got out: %q\n%s", got, log.String())
			case !block && got != "quic":
				t.Errorf("without the option its UDP 443 didn't go by the node: %q\n%s", got, log.String())
			}
			if got := send(8443, "other"); got != "other" {
				t.Errorf("its UDP to another port didn't go by the node: %q\n%s", got, log.String())
			}
			if !block {
				return
			}
			var got struct {
				Rules []struct{ Type, Payload, Proxy string }
			}
			res, err := (&http.Client{Timeout: 5 * time.Second}).Get(fmt.Sprintf("http://127.0.0.1:%d/rules", api))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			named := false
			for _, r := range got.Rules {
				if r.Proxy != "REJECT" || !strings.Contains(r.Payload, "GeoSite,gfw") {
					continue
				}
				named = true
				why, ok := in.Refused.Find(r.Type, r.Payload)
				if !ok || why != (Refusal{routes.Default, WhyQUIC}) {
					t.Errorf("%s(%s) is refused for %v, %v", r.Type, r.Payload, why, ok)
				}
				rule, payload := OwnRule(WhyQUIC, r.Type, r.Payload)
				if sv, ok := routes.FindMatched(in.Routes, rule, payload); !ok || sv.ID != "cn" {
					t.Errorf("%s(%s), the own rule of %s(%s), is %q's, %v", rule, payload, r.Type, r.Payload, sv.ID, ok)
				}
			}
			if !named {
				t.Errorf("the core has no line that refuses the gfw list's:\n%s", log.String())
			}
		})
	}
}
