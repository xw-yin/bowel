package main

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
)

// framePlaces are where the parts of the page shown stand: its list, the
// list's name and first row, the bar's field and the open one's title.
func framePlaces(t *testing.T, tt *ui.Tester, list, row, field, title string) map[string]ui.Rect {
	t.Helper()
	out := map[string]ui.Rect{}
	var side ui.Rect
	for _, a := range tt.AccessAll() {
		b := a.Bounds
		switch {
		case b.W <= 0 || b.H <= 0:
		case a.Role == ui.RoleGroup && a.Name == list && side.W == 0:
			side = b
			out["list"] = ui.Rect{X: b.X, Y: b.Y, W: b.W}
		case side.W > 0 && a.Name == list && b.Y < side.Y+sideHeadH && out["list's name"].W == 0:
			out["list's name"] = ui.Rect{X: b.X, Y: b.Y, H: b.H, W: 1}
		case side.W > 0 && a.Role == ui.RoleButton && a.Name == row && out["first row"].W == 0:
			out["first row"] = b
		}
	}
	f, ok := tt.AccessNamed(field)
	if !ok {
		t.Fatalf("no field %q", field)
	}
	// Its middle: the field in 测试's box is shorter than the box.
	out["bar's middle"] = ui.Rect{Y: f.Bounds.Y + f.Bounds.H/2, W: 1}
	// The name is in the list too: the title is the one after it.
	for _, a := range tt.AccessAll() {
		b := a.Bounds
		if a.Name == title && b.H > 0 && (b.X > side.X+side.W-1 || b.Y+b.H < side.Y) {
			out["title's middle"] = ui.Rect{Y: b.Y + b.H/2, W: 1}
			break
		}
	}
	// The strip has no name of its own: the cards say what they are.
	want := 5
	if side.Y > out["title's middle"].Y {
		want = 4
	}
	if len(out) != want {
		t.Fatalf("%s: found only %v", list, out)
	}
	return out
}

// TestPageFramesAgree: going between 提供商 and 路由组 moves nothing of the
// frame, on a desktop and on a tablet either way round.
func TestPageFramesAgree(t *testing.T) {
	agree := func(t *testing.T, w, h float32) {
		u := windowFixture(t)
		tt := ui.NewTester(u.view, w, h)
		u.page.Set("providers")
		tt.Advance(time.Second)
		first := u.snap.Peek().Providers[0].Name
		a := framePlaces(t, tt, "提供商", first, "添加提供商", "重命名")
		shot(t, tt, "frame-providers-"+t.Name()[len("TestPageFramesAgree/"):])
		u.page.Set("routes")
		tt.Advance(time.Second)
		group := u.listedRoute(u.shownGroup()).Name
		b := framePlaces(t, tt, "路由组", group, "测试地址", group)
		shot(t, tt, "frame-routes-"+t.Name()[len("TestPageFramesAgree/"):])
		for part, x := range a {
			y := b[part]
			for _, d := range []float32{x.X - y.X, x.Y - y.Y, x.W - y.W, x.H - y.H} {
				if math.Abs(float64(d)) > 1 {
					t.Errorf("%gx%g: %s is at %v on 提供商, %v on 路由组", w, h, part, x, y)
					break
				}
			}
		}
	}
	for name, s := range map[string][2]float32{"desk": {1060, 760}, "desk-small": {960, 660}} {
		t.Run(name, func(t *testing.T) { agree(t, s[0], s[1]) })
	}
	for name, s := range map[string][2]float32{"tablet": {960, 640}, "tablet-up": {640, 960}, "ipad-up": {744, 1133}, "ipad": {1133, 744}} {
		t.Run(name, func(t *testing.T) { asTablet(t); agree(t, s[0], s[1]) })
	}
}

// TestPageStrip: held upright, a tablet has the list in one line under the
// detail, by the thumbs; its cards take a finger, the one open is in sight,
// and a held card moves.
func TestPageStrip(t *testing.T) {
	asTablet(t)
	for _, sz := range [][2]float32{{640, 960}, {744, 1133}} {
		u := windowFixture(t)
		tt := ui.NewTester(u.view, sz[0], sz[1])
		u.page.Set("routes")
		u.openGroup("default")
		tt.Advance(2 * time.Second)
		list, ok := tt.AccessByRole(ui.RoleGroup, "路由组")
		if !ok {
			t.Fatal("no strip")
		}
		l := list.Bounds
		if l.H > 80 || l.Y < sz[1]/2 || l.Y+l.H > sz[1]-phoneTabBarH+1 {
			t.Errorf("%v: the strip is at %v", sz, l)
		}
		ids := append(u.listedIDs(), "default")
		last, lastX := ui.Rect{}, float32(-1e6)
		for _, id := range ids {
			a, ok := tt.AccessByRole(ui.RoleButton, u.listedRoute(id).Name)
			if !ok {
				t.Fatalf("no card %s", id)
			}
			if b := a.Bounds; b.H > 0 && (b.H < ctlTouch || b.Y < l.Y || b.Y+b.H > l.Y+l.H || b.X <= lastX) {
				t.Errorf("%v: card %s at %v", sz, id, b)
			}
			last, lastX = a.Bounds, a.Bounds.X
		}
		if last.X < 0 || last.X+last.W > sz[0] {
			t.Errorf("%v: the group open is out of sight, at %v", sz, last)
		}
		shot(t, tt, fmt.Sprintf("strip-end-%g", sz[0]))
		before := slices.Clone(u.listedIDs())
		i := slices.IndexFunc(before, routes.Movable)
		u.shiftGroup(before[i], 1)
		tt.Advance(time.Second)
		if after := u.listedIDs(); slices.Index(after, before[i]) != i+1 {
			t.Errorf("moved %s: %q, was %q", before[i], after, before)
		}
	}
}
