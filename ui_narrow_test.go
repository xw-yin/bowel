package main

// Words that must stay on one line, whole, where the desktop is as narrow
// as it is checked at: found by running the app (PR 475's verification).

import (
	"fmt"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// TestActivityNoMatchOneLine: with connections listed and none matching
// the filter, 没有符合条件的连接 is one line under the table's head, not a
// letter a line at the window's foot.
func TestActivityNoMatchOneLine(t *testing.T) {
	for _, sz := range [][2]float32{{1060, 760}, {1280, 800}, {820, 1100}} {
		u := fixtureUI()
		u.page.Set("activity")
		u.act.apply(actFixtureConns(), nil)
		tt := ui.NewTester(u.view, sz[0], sz[1])
		tt.Advance(time.Second)
		u.act.q.Set("nothing-like-this")
		tt.Advance(time.Second)
		shot(t, tt, fmt.Sprintf("narrow-activity-empty-%.0fx%.0f", sz[0], sz[1]))
		r, ok := tt.Find("没有符合条件的连接")
		if !ok {
			t.Fatalf("%v: no empty state: %q", sz, tt.Texts())
		}
		head, _ := tt.Find("目标")
		if r.H > 24 || r.W < 80 {
			t.Errorf("%v: 没有符合条件的连接 is %.0f×%.0f: more than a line", sz, r.W, r.H)
		}
		if r.Y > head.Y+140 {
			t.Errorf("%v: 没有符合条件的连接 at y %.0f, the table's head at %.0f: not under it", sz, r.Y, head.Y)
		}
		if mid := r.X + r.W/2; mid < sz[0]/2-40 || mid > sz[0]/2+40 {
			t.Errorf("%v: 没有符合条件的连接 centered on x %.0f in a window %.0f wide", sz, mid, sz[0])
		}
		noUntracked(t, tt)
		tt.Close()
	}
}

// TestRouteGroupsHeadOneLine: in English, the open route groups' column
// says ROUTE GROUPS on one line, and ＋ New stays whole in the
// column.
func TestRouteGroupsHeadOneLine(t *testing.T) {
	onTablet(t)
	for _, lang := range []string{"en", "zh"} {
		i18n.Set(lang)
		u := fixtureUI()
		u.home.x.Set("routes")
		u.home.sub.Set("media")
		tt := ui.NewTester(u.view, 1060, 760)
		tt.Advance(2 * time.Second)
		shot(t, tt, "narrow-route-groups-"+lang)
		title := i18n.T("路由组", "Route groups")
		var head ui.Rect
		found := false
		for _, a := range tt.AccessAll() {
			if a.Name == title && a.Role != ui.RoleGroup && a.Bounds.Y > barH && a.Bounds.H > 0 && (!found || a.Bounds.Y < head.Y) {
				head, found = a.Bounds, true
			}
		}
		if !found {
			t.Fatalf("%s: no %q among %q", lang, title, tt.Texts())
		}
		if head.H > 20 {
			t.Errorf("%s: %q is %.0f high: more than a line", lang, title, head.H)
		}
		list, _ := tt.AccessByRole(ui.RoleGroup, title)
		add := i18n.T("＋ 新建路由组", "＋ New")
		b, ok := tt.AccessByRole(ui.RoleButton, add)
		if !ok {
			t.Fatalf("%s: no %q", lang, add)
		}
		if end := b.Bounds.X + b.Bounds.W; end > list.Bounds.X+list.Bounds.W+0.5 {
			t.Errorf("%s: %q ends at x %.0f, past the column's edge at %.0f", lang, add, end, list.Bounds.X+list.Bounds.W)
		}
		noUntracked(t, tt)
		tt.Close()
	}
	i18n.Set("zh")
}

// TestBoardRouteNamesWhole: in every skin, the board's column of route
// groups' names is as wide as the longest of them in the skin's own
// face: Streaming is not cut to Stream… where that face is wider than the
// toolkit's.
func TestBoardRouteNamesWhole(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("en")
	for _, id := range []string{"paper", "blueprint", "phosphor", "machine"} {
		u, dark := skinned(fixtureUI(), id)
		// Not taken over, the map has no legend, so the name is the board's
		// alone.
		u.editSnap(func(s *Snapshot) {
			s.Takeover.On, s.State = false, StateOff
			for i := range s.Routes {
				if s.Routes[i].ID == "ai" {
					s.Routes[i].Name = "Streaming"
				}
			}
		})
		p := palOf(id, dark)
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		tt.Advance(2 * time.Second)
		shot(t, tt, "narrow-board-names-"+id)
		face := routeNameStyle
		if p.font != "" {
			face = mygostyle.Of(routeNameStyle, mygostyle.Font(p.font))
		}
		r, ok := tt.Find("Streaming")
		if !ok {
			t.Fatalf("%s: no Streaming among %q", id, tt.Texts())
		}
		if need := ui.ShapeText("Streaming", face, 0).Width; need > r.W+0.5 {
			t.Errorf("%s: Streaming needs %.1f in %q and its column is %.1f", id, need, p.font, r.W)
		}
		tt.Close()
	}
}

// TestActivityPhoneNoMatchOneLine: on a phone too, 没有符合条件的连接 is
// one line, centered, in the list's place under the head.
func TestActivityPhoneNoMatchOneLine(t *testing.T) {
	u := actPhoneUI(t)
	const W, H = 360, 780
	tt := ui.NewTester(u.view, W, H)
	actPhoneSettle(tt)
	u.act.q.Set("nothing-like-this")
	actPhoneSettle(tt)
	shot(t, tt, "narrow-activity-phone-empty")
	r, ok := tt.Find("没有符合条件的连接")
	if !ok {
		t.Fatalf("no empty state: %q", tt.Texts())
	}
	if r.H > 24 || r.W < 80 {
		t.Errorf("没有符合条件的连接 is %.0f×%.0f: more than a line", r.W, r.H)
	}
	if mid := r.X + r.W/2; mid < W/2-20 || mid > W/2+20 {
		t.Errorf("没有符合条件的连接 centered on x %.0f in a window %d wide", mid, W)
	}
	if r.Y > H/2 {
		t.Errorf("没有符合条件的连接 at y %.0f: not in the list's place", r.Y)
	}
	noUntracked(t, tt)
	tt.Close()
}
