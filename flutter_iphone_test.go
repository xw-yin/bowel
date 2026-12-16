package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/geodata"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// flutterIPhone is an iPhone the Flutter app ran on: its App Group's
// folder, which is this app's data folder too, with everything at its
// root (the bridge's folder and the tunnel's core's home were the same),
// and the app's own Application Support with a gallery skin.
func flutterIPhone(t *testing.T) (group, appSupport string) {
	t.Helper()
	group, appSupport = t.TempDir(), t.TempDir()
	for name, body := range map[string]string{
		"settings.json":        `{"language":"zh-Hant","systemProxy":true}`,
		"providers/index.json": `[]`,
		"stats.json":           `{}`,
		"cache.db":             "chosen nodes",
		geodata.SiteFile:       "site",
		geodata.IPFile:         "ip",
		filepath.Join(core.TsnetStateDir, "tailscaled"): "node key",
		"config.yaml": "mixed-port: 7890",
		"c.sock":      "",
		"tun.fd":      "7",
	} {
		p := filepath.Join(group, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pack := filepath.Join(appSupport, "skins", "blueprint")
	if err := os.MkdirAll(pack, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pack, "skin.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return group, appSupport
}

// The Flutter app's data on an iPhone comes over: the core's files (each
// group's chosen node, the rule data, a Tailscale node's state) go from
// the App Group's root into core/, where this app's tunnel has its home;
// what the bridge left for its own core goes; the gallery's skins come
// from the app's own Application Support; and the choices it kept in
// UserDefaults (the look, 断线后自动接管) go into the settings, beside what
// the settings file already says.
func TestMoveFlutterIOS(t *testing.T) {
	group, appSupport := flutterIPhone(t)
	prefs := map[string]string{"appearance": "dark", "skin": "blueprint", "accent": "#FF6A3D", "borders": "twisted", "skinStill": "1", "vpnOnDemand": "1", "setupDone": "1"}
	took, err := moveFlutterIOS(group, appSupport, prefs)
	if err != nil || !took {
		t.Fatalf("took %v, %v", took, err)
	}
	for name, want := range map[string]string{
		"cache.db": "chosen nodes", geodata.SiteFile: "site", geodata.IPFile: "ip", filepath.Join(core.TsnetStateDir, "tailscaled"): "node key",
	} {
		if b, err := os.ReadFile(filepath.Join(group, "core", name)); err != nil || string(b) != want {
			t.Errorf("core/%s: %q, %v", name, b, err)
		}
		if exists(filepath.Join(group, name)) {
			t.Errorf("%s is still at the group's root", name)
		}
	}
	for _, name := range []string{"config.yaml", "c.sock", "tun.fd"} {
		if exists(filepath.Join(group, name)) {
			t.Errorf("the bridge's %s is still there", name)
		}
	}
	for _, name := range []string{"settings.json", "providers/index.json", "stats.json"} {
		if !exists(filepath.Join(group, name)) {
			t.Errorf("%s, read where it is, is gone", name)
		}
	}
	if !exists(filepath.Join(group, "skins", "blueprint", "skin.json")) || exists(filepath.Join(appSupport, "skins")) {
		t.Errorf("the gallery's skin did not come over")
	}
	st, err := settings.Open(group)
	if err != nil {
		t.Fatal(err)
	}
	s := st.Get()
	if s.Appearance != "dark" || s.Skin != "blueprint" || s.Accent != "#FF6A3D" || s.Borders != "twisted" || !s.SkinStill {
		t.Errorf("the look: appearance %q skin %q accent %q borders %q still %v", s.Appearance, s.Skin, s.Accent, s.Borders, s.SkinStill)
	}
	if !s.VPNOnDemand {
		t.Errorf("断线后自动接管 did not come over")
	}
	if s.Language != "zh-Hant" {
		t.Errorf("the settings file's own language is %q", s.Language)
	}

	// Again, the choices taken and forgotten: nothing to take, nothing lost.
	if took, err := moveFlutterIOS(group, appSupport, nil); err != nil || took {
		t.Errorf("a second run: took %v, %v", took, err)
	}
	if b, _ := os.ReadFile(filepath.Join(group, "core", "cache.db")); string(b) != "chosen nodes" {
		t.Errorf("core/cache.db after a second run: %q", b)
	}
}

// What this app's core made first stays its own: the Flutter app's file is
// left at the root, not written over it.
func TestMoveFlutterIOSKeepsThisAppsOwn(t *testing.T) {
	group, appSupport := flutterIPhone(t)
	if err := os.MkdirAll(filepath.Join(group, "core"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(group, "core", "cache.db"), []byte("this app's"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := moveFlutterIOS(group, appSupport, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(group, "core", "cache.db")); string(b) != "this app's" {
		t.Errorf("core/cache.db: %q", b)
	}
	// A new install has nothing of the Flutter app's: nothing happens.
	fresh := t.TempDir()
	if took, err := moveFlutterIOS(fresh, t.TempDir(), nil); err != nil || took {
		t.Errorf("a new install: took %v, %v", took, err)
	}
	if exists(filepath.Join(fresh, "settings.json")) {
		t.Errorf("a new install got a settings file from the move")
	}
}

// With the VPN off an iPhone runs no core (core.ErrIdle), which is where
// the nodes were read from: every source said 0 节点 and 主控 还没有节点,
// while the Flutter app counted the sources' own files. They are read from
// the files then, by the names the core gives them.
func TestIdleCoreCountsTheFilesNodes(t *testing.T) {
	asIOS(t)
	t.Setenv("MOHO_CORE", os.Args[0]) // a file that is there, as the manager asks: none is run
	a, _, _ := mcpApp(t)
	p, err := a.providers.Add(context.Background(), nil, "trojan://pw@one.example:443#one\ntrojan://pw@two.example:443#two")
	if err != nil {
		t.Fatal(err)
	}
	// As platformSetup has it on iOS: no core in the app to check a config
	// with, and none to run while the VPN is off.
	a.core.Tester = func(string) error { return nil }
	a.core.Spawn = func(string) (core.Process, error) { return nil, core.ErrIdle }
	if err := a.applyConfig(); err != nil {
		t.Fatalf("no core to run is no error: %v", err)
	}
	if st := a.core.Status().State; st != core.Stopped {
		t.Fatalf("the core is %s, want stopped", st)
	}
	a.refresh()
	snap := a.snapshot()
	var got []string
	for _, n := range snap.Nodes {
		got = append(got, n.Display)
	}
	if len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Errorf("the nodes with no core: %q", got)
	}
	for _, v := range snap.Providers {
		if v.ID == p.ID && v.Nodes != 2 {
			t.Errorf("%s says %d nodes, want 2", v.ID, v.Nodes)
		}
	}
}

// With iOS's VPN off no core says which node a group is on: a group fixed
// to a node shows that node from the settings, as the Flutter app did, on
// 主控 and as 其他流量's exit, not 直接连接 · 国内 · 局域网.
func TestIdleCoreShowsTheFixedNodes(t *testing.T) {
	asIOS(t)
	t.Setenv("MOHO_CORE", os.Args[0])
	a, _, _ := mcpApp(t)
	p, err := a.providers.Add(context.Background(), nil, "trojan://pw@one.example:443#one\ntrojan://pw@two.example:443#two")
	if err != nil {
		t.Fatal(err)
	}
	a.core.Tester = func(string) error { return nil }
	a.core.Spawn = func(string) (core.Process, error) { return nil, core.ErrIdle }
	two := "two" + core.NodeSep + p.ID
	if _, err := a.settings.Update(func(s *settings.Settings) {
		s.Routing.PickNode("ai", "one"+core.NodeSep+p.ID)
		s.Routing.PickNode(routes.Default, two)
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.applyConfig(); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	snap := a.snapshot()
	for _, r := range snap.Routes {
		switch r.ID {
		case "ai":
			if r.Node != "one"+core.NodeSep+p.ID {
				t.Errorf("ai, fixed to one, is on %q", r.Node)
			}
		case routes.Default:
			if r.Node != two {
				t.Errorf("the rest, fixed to two, is on %q", r.Node)
			}
		case "media":
			if r.Node != "" {
				t.Errorf("media, fastest, is on %q with no core to choose", r.Node)
			}
		}
	}
	if snap.Exit == nil || snap.Exit.Node != two {
		t.Errorf("其他流量's exit %+v, want two", snap.Exit)
	}
	u := newUI(nil)
	u.snap.Set(snap)
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	for _, w := range []string{"one", "two"} {
		if !tt.HasText(w) {
			t.Errorf("主控 has no %q: %q", w, tt.Texts())
		}
	}
}
