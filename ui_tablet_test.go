package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// asTablet runs the test as on a tablet: the desktop's pages beside the rail.
func asTablet(t *testing.T) {
	onTablet(t)
	tabletTest = true
	t.Cleanup(func() { tabletTest = false })
}

// tabletSizes are an OPPO Pad Mini's two ways round, and an iPad's.
var tabletSizes = [][2]float32{{960, 640}, {640, 960}, {1133, 744}, {744, 1133}, {1024, 1366}}

// TestTabletControl: a tablet's home is 总控, its cells whole and clear of
// each other, also with one opened, which leaves the others in sight.
func TestTabletControl(t *testing.T) {
	asTablet(t)
	for _, sz := range tabletSizes {
		for _, x := range append([]string{""}, controlCells[:]...) {
			u := fixtureUI()
			tt := ui.NewTester(u.view, sz[0], sz[1])
			tt.SetInsets(40, 0, 16, 0)
			tt.Advance(time.Second)
			u.home.open(x, "")
			tt.Advance(time.Second)
			shot(t, tt, fmt.Sprintf("tablet-%gx%g-%s", sz[0], sz[1], x))
			if r, ok := tt.Find(linesWord()); !ok || r.W < 10 || r.X > sz[0] {
				t.Errorf("%v, %s open: no map in sight", sz, x)
			}
			l := u.home.layout()
			if bar := l.h + phoneTabBarH + 56; l.w <= 0 || railUnder(sz[0], sz[1]) && (l.w != sz[0] || bar != sz[1]) {
				t.Errorf("%v: the board is %gx%g", sz, l.w, l.h)
			}
			if !l.control || l.ids != controlCells {
				t.Fatalf("%v: not 总控: %q", sz, l.ids)
			}
			for i, a := range l.normal {
				if a.W < 200 || a.H < 110 || a.X+a.W > l.w+1 || a.Y+a.H > l.contentH+1 {
					t.Errorf("%v: %s at %v", sz, l.ids[i], a)
				}
				for j, b := range l.normal[:i] {
					if overlap(a, b) > 1 {
						t.Errorf("%v: %s %v over %s %v", sz, l.ids[i], a, l.ids[j], b)
					}
				}
			}
			top := float32(0)
			if l.column && x != "" {
				top = u.home.colY.Peek()
			}
			for i, a := range l.final {
				if a.W < 120 || a.H < 60 || x != "" && (a.Y < top || a.X+a.W > l.w+1 || a.Y+a.H > top+l.h+1) {
					t.Errorf("%v, %s open: %s at %v of %gx%g", sz, x, l.ids[i], a, l.w, l.h)
				}
				for j, b := range l.final[:i] {
					if overlap(a, b) > 1 {
						t.Errorf("%v, %s open: %s %v over %s %v", sz, x, l.ids[i], a, l.ids[j], b)
					}
				}
			}
			if r, ok := tt.Find("换节点"); x == "" && sz[0] < sz[1] && (!ok || r.Y+r.H > 40+l.normal[0].H-8) {
				t.Errorf("%v: 换节点 at %v, cut off by %v", sz, r, l.normal[0])
			}
			if i := slices.Index(l.ids[:], x); x != "" && l.final[i].H < l.h*.4 {
				t.Errorf("%v: %s opens at %v of %gx%g", sz, x, l.final[i], l.w, l.h)
			}
			noUntracked(t, tt)
			tt.Close()
		}
	}
}

// TestTabletPages: the rail leads to every page, 路由组 among them, and the
// hero opens the node drawer.
func TestTabletPages(t *testing.T) {
	asTablet(t)
	for _, sz := range tabletSizes[:2] {
		u := fixtureUI()
		tt := ui.NewTester(u.view, sz[0], sz[1])
		tt.SetInsets(40, 0, 16, 0)
		tt.Advance(time.Second)
		for _, pg := range railTabs(true) {
			a, ok := tt.AccessByRole(ui.RoleTab, pg.zh)
			if !ok {
				t.Fatalf("no %s on the rail", pg.zh)
			}
			tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
			tt.Advance(time.Second)
			if u.page.Peek() != pg.id {
				t.Errorf("%s shows %q", pg.zh, u.page.Peek())
			}
			if a, _ := tt.AccessByRole(ui.RoleTab, pg.zh); !a.Selected {
				t.Errorf("%s not selected", pg.zh)
			}
			shot(t, tt, fmt.Sprintf("tablet-%gx%g-page-%s", sz[0], sz[1], pg.id))
			if pg.id == "routes" {
				for _, tab := range []string{"", "rules"} {
					u.openGroup("ai")
					u.cellTab().Set(tab)
					tt.Advance(time.Second)
					shot(t, tt, fmt.Sprintf("tablet-%gx%g-page-routes-ai%s", sz[0], sz[1], tab))
				}
			}
		}
		// The drawer leaves the keyboard down: its search waits for a tap.
		was := unaskedFocus
		unaskedFocus = false
		t.Cleanup(func() { unaskedFocus = was })
		u.page.Set("home")
		tt.Advance(time.Second)
		u.openDrawer(u.heroRoute())
		tt.Advance(time.Second)
		shot(t, tt, fmt.Sprintf("tablet-%gx%g-drawer", sz[0], sz[1]))
		noUntracked(t, tt)
		tt.Close()
	}
}

// TestTabletShell: a phone on its side keeps its own board, and turning a
// tablet keeps the page and the open cell.
func TestTabletShell(t *testing.T) {
	asTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 640)
	defer tt.Close()
	tt.Advance(time.Second)
	u.home.open("groups", "")
	tt.Advance(time.Second)
	tt.Resize(640, 960)
	tt.Advance(time.Second)
	if u.shell != "tablet" || u.home.x.Peek() != "groups" {
		t.Errorf("turned: shell %q, cell %q", u.shell, u.home.x.Peek())
	}
	tt.Resize(792, 363)
	tt.Advance(time.Second)
	if u.shell != "rail" || u.home.layout().control {
		t.Errorf("a phone on its side: shell %q", u.shell)
	}
}

// TestTabletActivity: upright, the connections' rows fit the page, and with
// a filter the statuses are clear of what is beside them.
func TestTabletActivity(t *testing.T) {
	asTablet(t)
	u := actData()
	u.page.Set("activity")
	tt := ui.NewTester(u.view, 640, 960)
	defer tt.Close()
	tt.SetInsets(40, 0, 16, 0)
	tt.Advance(time.Second)
	shot(t, tt, "tablet-activity-rows")
	if tt.HasText("命中规则") || !tt.HasText("目标") {
		t.Errorf("the upright table's columns: %q", tt.Texts())
	}
	u.act.showConnsOf("app", "Arc")
	u.act.status.Set(0)
	tt.Advance(time.Second)
	shot(t, tt, "tablet-activity-filtered")
	clr, ok := tt.Find("清除筛选")
	if !ok {
		t.Fatalf("no 清除筛选: %q", tt.Texts())
	}
	for _, w := range tt.Texts() {
		if r, ok := tt.Find(w); ok && w != "" && w != "清除筛选" && overlap(clr, r) > 1 {
			t.Errorf("%q at %v under 清除筛选 at %v", w, r, clr)
		}
	}
}

// TestTabletSkinFoot: what a skin sets along the bottom (Christmas's snow)
// stands on the rail's tabs, and the page ends above it.
func TestTabletSkinFoot(t *testing.T) {
	asTablet(t)
	u, _ := skinned(fixtureUI(), "christmas")
	tt := ui.NewTester(u.view, 640, 960)
	defer tt.Close()
	tt.SetInsets(40, 0, 16, 0)
	tt.Advance(time.Second)
	shot(t, tt, "tablet-christmas")
	if h := u.home.layout().h; h > 960-56-phoneTabBarH-30 {
		t.Errorf("the board is %g high, under the snow", h)
	}
}

// TestRailSkinClear: beside the navigation rail, a tablet's on its side and
// a TV's, what a skin hangs from a title bar is left out, for it would hang
// over the page's own buttons, and a page ends above what it sets along the
// bottom.
func TestRailSkinClear(t *testing.T) {
	asTablet(t)
	u, _ := skinned(fixtureUI(), "christmas")
	u.page.Set("providers")
	tt := ui.NewTester(u.view, 960, 640)
	defer tt.Close()
	tt.Advance(time.Second)
	shot(t, tt, "tablet-christmas-providers")
	// The garland's tinsel and bows are green and red, of which the add
	// bar, under it, has none.
	img := tt.Image()
	k := float32(img.Bounds().Dx()) / 960
	for y := 0; y < int(40*k); y++ {
		for x := int(340 * k); x < int(690*k); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if lo, hi := min(r, g, b)>>8, max(r, g, b)>>8; hi-lo > 90 {
				t.Fatalf("the garland is over the add bar, at %d,%d", x, y)
			}
		}
	}
	u.page.Set("home")
	tt.Advance(time.Second)
	shot(t, tt, "tablet-christmas-home")
	if h := u.home.layout().h; h > 640-50 {
		t.Errorf("the board is %g high, under the snow", h)
	}
}

// TestTabletSettings: every section's controls are a finger's size and stay
// inside the page, both ways round.
func TestTabletSettings(t *testing.T) {
	asTablet(t)
	for _, sz := range tabletSizes[:2] {
		for _, sec := range settingsSections {
			u := fixtureUI()
			u.page.Set("settings")
			u.set.section.Set(sec.id)
			tt := ui.NewTester(u.view, sz[0], sz[1])
			tt.SetInsets(40, 0, 16, 0)
			tt.Advance(time.Second)
			shot(t, tt, fmt.Sprintf("tablet-%gx%g-set-%s", sz[0], sz[1], sec.id))
			n := 0
			for _, a := range tt.AccessAll() {
				if a.Role != ui.RoleSwitch || a.Bounds.H < phoneSwitchH-.1 { // scrolled out of sight
					continue
				}
				n++
				if b := a.Bounds; b.W < phoneSwitchW || b.X+b.W > sz[0]-optCardX {
					t.Errorf("%v, %s: the switch %q at %v", sz, sec.id, a.Name, b)
				}
			}
			if sec.id == "tun" && n == 0 {
				t.Errorf("%v: no switch in %s", sz, sec.id)
			}
			noUntracked(t, tt)
			tt.Close()
		}
	}
}
