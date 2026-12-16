package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestAnaPhone: the map's page on a phone is one column that scrolls — 明细's
// head, 按分组, 按出口 and 流量最多的网站 one under another, none over
// another's rows.
func TestAnaPhone(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 390, 800)
	actPhoneSettle(tt)
	u.phoneOpenCell("map", "")
	actPhoneSettle(tt)
	shot(t, tt, "ana-phone")
	var last ui.Rect
	for i, s := range []string{"明细", "按分组", "按出口", "流量最多的网站"} {
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q: %q", s, tt.Texts())
		}
		if i > 0 && r.Y < last.Y+last.H+20 {
			t.Errorf("%q at %v is over what is above it, from %v", s, r, last)
		}
		last = r
	}
	// Each group's row is under 按分组 and over 按出口.
	g, _ := tt.Find("按分组")
	e, _ := tt.Find("按出口")
	for _, r := range u.snap.Peek().Routes {
		if b, ok := tt.Find(r.Name); ok && (b.Y < g.Y+g.H || b.Y > e.Y) {
			t.Errorf("row %q at %v is not between 按分组 %v and 按出口 %v", r.Name, b, g, e)
		}
	}
	// Scrolled down, the tables show; the range is there to change.
	tt.Wheel(ui.Point{X: 200, Y: 300}, 0, 900, false, 0) // in the open map: the strips of the other cells are under it
	actPhoneSettle(tt)
	shot(t, tt, "ana-phone-scrolled")
	if r, ok := tt.Find("按出口"); !ok || r.H <= 0 {
		t.Errorf("按出口 is not in sight after a scroll: %v", r)
	}
	if !tt.HasText("24 小时") {
		t.Errorf("no range control: %q", tt.Texts())
	}
	noUntracked(t, tt)
}
