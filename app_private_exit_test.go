package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/locate"
)

// TestPrivateNodesNotLocated: a node whose config lets it reach a private
// network only is asked for no exit IP (#730), wherever the config has it:
// its own nodes, or a proxy-provider that is inline, a local file or
// downloaded, by the names its own groups use and by bowel's.
func TestPrivateNodesNotLocated(t *testing.T) {
	a, _ := routingApp(t, nil)
	ctx := context.Background()
	mesh := func(name, more string) string {
		return `{name: ` + name + `, type: easytier, network-name: bowel-test, network-secret: x, ipv4: 10.144.0.9/24, peers: ["tcp://127.0.0.1:1"]` + more + `}`
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "proxies:\n  - "+mesh("Web", "")+"\n  - "+mesh("WebExit", ", exit-nodes: [10.144.0.1]")+"\n")
	}))
	t.Cleanup(web.Close)
	file := t.TempDir() + "/disk.yaml"
	if err := os.WriteFile(file, []byte("proxies:\n  - "+mesh("Disk", "")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.addFileAs(file, "disk"); err != nil {
		t.Fatal(err)
	}
	v, err := a.addProvider(ctx, `proxies:
  - `+mesh("Own", "")+`
  - `+mesh("OwnExit", ", exit-nodes: [10.144.0.1]")+`
  - {name: Office, type: wireguard, ip: 10.9.0.2, private-key: "eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=", peers: [{server: 127.0.0.1, port: 2, public-key: "Cr8hWlKvtDt7nrvf+f0brNQQzabAqrjfBvas9pmowjo=", allowed-ips: [10.9.0.0/24]}]}
proxy-providers:
  inline: {type: inline, payload: [`+mesh("Inline", "")+`]}
  disk: {type: file, path: ./disk.yaml}
  web: {type: http, url: "`+web.URL+`/nodes", interval: 3600}
proxy-groups:
  - {name: G, type: select, proxies: [Own, OwnExit, Office], use: [inline, disk, web]}
rules:
  - MATCH,G
`)
	if err != nil {
		t.Fatal(err)
	}
	check := func(node string, private bool) {
		t.Helper()
		if got := a.staysPrivate(node); got != private {
			t.Errorf("%s: private = %v, want %v", node, got, private)
		}
		if !private {
			return
		}
		// A lookup would fail: nothing answers behind these nodes.
		if r, err := a.probeErr(ctx, node); err != nil || r.Source != locate.SourceUnknown {
			t.Errorf("%s was looked up: %+v, %v", node, r, err)
		}
	}
	for _, name := range []string{"Own", "Office", "Inline"} {
		check(name+core.NodeSep+v.ID, true)
	}
	check("OwnExit"+core.NodeSep+v.ID, false)

	for _, below := range []bool{false, true} {
		if err := a.setRouting(v.ID, below); err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool {
			px := coreProxies(t, a)
			return len(px["G"].All) == 7 && slices.Contains(px[core.ProbeGroup].All, "Web")
		})
		for _, name := range []string{"Own", "Office", "Inline", "Disk", "Web"} {
			check(name, true)
		}
		for _, name := range []string{"OwnExit", "WebExit", "DIRECT"} {
			check(name, false)
			// Those that do reach the internet can be looked up: the core
			// takes only the probe group's members.
			if all := coreProxies(t, a)[core.ProbeGroup].All; !slices.Contains(all, name) {
				t.Errorf("below %v: no lookup can leave by %s: %v", below, name, all)
			}
		}
	}
}
