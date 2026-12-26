package main

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
)

// endsConfig is issue #735's: its default group, Mode, can be switched to
// groups that end in one of the core's own words, not a node. Empty and
// Fell have no node left, which the core fills in for.
const endsConfig = `proxies:
  - {name: A, type: direct}
proxy-providers:
  p: {type: inline, payload: [{name: B, type: direct}]}
proxy-groups:
  - {name: Mode, type: select, proxies: [Bypass, Straight, Cut, Nodes, Empty, Fell]}
  - {name: Bypass, type: select, proxies: [PASS]}
  - {name: Straight, type: select, proxies: [Inner]}
  - {name: Inner, type: select, proxies: [DIRECT]}
  - {name: Cut, type: select, proxies: [REJECT]}
  - {name: Nodes, type: select, proxies: [A]}
  - {name: Empty, type: select, use: [p], filter: nothing}
  - {name: Fell, type: select, use: [p], filter: nothing, empty-fallback: REJECT}
  - {name: Video, type: select, proxies: [Bypass, Straight, Cut, Nodes, Empty, Fell]}
rules:
  - DOMAIN-SUFFIX,video.example,Video
  - MATCH,Mode
  - SUB-RULE,(NETWORK,TCP),Later
sub-rules:
  Later: ['MATCH,Nodes']
`

// TestGroupEndsWithoutNode: a config's group switched to PASS, DIRECT or
// REJECT says so on every screen, and not that its nodes don't work, which
// is said only of a group that has no node left (#735).
func TestGroupEndsWithoutNode(t *testing.T) {
	a, _ := routingApp(t, nil)
	v, err := a.addProvider(context.Background(), endsConfig)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.setImportedRouting(v.ID); err != nil {
		t.Fatal(err)
	}
	const broken, none = "范围内的节点都不可用", "没有可用节点"
	for _, tc := range []struct{ choice, headline, deck string }{
		{"Bypass", "按后面的规则", "由后面的规则决定出口"},
		{"Straight", "直接连接", "不经过节点"},
		{"Cut", "已拦截", "会被断开"},
		{"Nodes", "A", ""},
		{"Empty", "", broken},
		{"Fell", "", broken},
	} {
		t.Run(tc.choice, func(t *testing.T) {
			for _, g := range []string{"Mode", "Video"} {
				if err := a.selectMember(g, tc.choice); err != nil {
					t.Fatal(err)
				}
			}
			a.refresh()
			s := a.snapshot()
			s.Takeover.On = true
			s.You = nil // this machine's address, once known
			fontsOnce.Do(registerFonts)
			show := func(w, h float32) *ui.Tester {
				u := newUI(nil)
				u.setSnapshot(s)
				tt := ui.NewTester(u.view, w, h)
				t.Cleanup(tt.Close)
				phoneSettle(tt)
				return tt
			}

			tt := show(1120, 760)
			shot(t, tt, "ends-desktop-"+tc.choice)
			if !hasTextPart(tt, tc.headline) || !hasTextPart(tt, tc.deck) {
				t.Errorf("no %q and %q: %q", tc.headline, tc.deck, tt.Texts())
			}
			if tc.deck != broken && hasTextPart(tt, broken) {
				t.Errorf("says its nodes don't work: %q", tt.Texts())
			}
			tt = show(390, 800)
			shot(t, tt, "ends-phone-"+tc.choice)
			if tc.deck != broken && (!hasTextPart(tt, tc.headline) || hasTextPart(tt, none)) {
				t.Errorf("phone: no %q: %q", tc.headline, tt.Texts())
			}
			if tc.deck != broken && hasTextPart(tt, "国内 · 局域网") {
				t.Errorf("phone: says it is domestic: %q", tt.Texts())
			}

			asTV(t)
			tt = show(960, 540)
			shot(t, tt, "ends-tv-"+tc.choice)
			if got := hasTextPart(tt, none); got != (tc.deck == broken) {
				t.Errorf("TV: says it has no node: %v: %q", got, tt.Texts())
			}
			if tc.deck != broken && !hasTextPart(tt, tc.headline) {
				t.Errorf("TV: no %q: %q", tc.headline, tt.Texts())
			}
		})
	}
}

// TestRouteEnds: RouteView.Ends with the config routing alone and below
// bowel's rules, and in the global mode, where the core has no later rules
// to go on to and refuses what PASS gets. No word of the core's own is an
// exit to look up or show.
func TestRouteEnds(t *testing.T) {
	a, _ := routingApp(t, nil)
	v, err := a.addProvider(context.Background(), endsConfig)
	if err != nil {
		t.Fatal(err)
	}
	for _, below := range []bool{false, true} {
		if err := a.setRouting(v.ID, below); err != nil {
			t.Fatal(err)
		}
		for _, mode := range []string{"rule", "global"} {
			if err := a.setMode(mode); err != nil {
				t.Fatal(err)
			}
			pass := "PASS"
			if mode == "global" {
				pass = "REJECT"
			}
			for _, tc := range [][2]string{{"Bypass", pass}, {"Straight", "DIRECT"}, {"Cut", "REJECT"}, {"Nodes", ""}, {"Empty", ""}, {"Fell", ""}} {
				if err := a.selectMember("Mode", tc[0]); err != nil {
					t.Fatal(err)
				}
				a.refresh()
				s := a.snapshot()
				r := s.route(routes.Default)
				if r.Group != "Mode" || r.Ends != tc[1] || r.Direct {
					t.Errorf("below %v, %s, %s: %+v, want it to end in %q", below, mode, tc[0], r, tc[1])
				}
				if node := tc[0] == "Nodes"; (s.Exit != nil) != node || (r.Node != "") != node {
					t.Errorf("below %v, %s, %s: exit %+v, node %q", below, mode, tc[0], s.Exit, r.Node)
				}
			}
		}
	}
}
