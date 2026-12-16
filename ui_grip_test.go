package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// gripBars is whether the three bars show on the row at r, its left edge at
// r.X, in window w wide.
func gripBars(tt *ui.Tester, r ui.Rect, in, w float32) bool {
	img := tt.Image()
	px := float32(img.Bounds().Dx()) / w
	seen := map[any]bool{}
	for y := r.Y + r.H/2 - 4; y < r.Y+r.H/2+4; y += .5 {
		seen[img.At(int((r.X+in+4)*px), int(y*px))] = true
	}
	return len(seen) > 1
}

// TestGripsDrag: on a tablet, the handle of 路由组's and 提供商's rows is
// there without a pointer on the row, takes the row's left edge up to its words, by the
// mouse and by a finger, and clicked opens the row as the rest of it does.
// No tip covers the rows while one is dragged.
func TestGripsDrag(t *testing.T) {
	asTablet(t)
	for _, page := range []string{"routes", "providers"} {
		u := windowFixture(t)
		u.page.Set(page)
		tt := ui.NewTester(u.view, 1133, 744)
		tt.Advance(2 * time.Second)
		order := func() []string {
			if page == "routes" {
				return slices.Clone(u.shownSettings().Routing.GroupOrder())
			}
			return provIDs(u.snap.Peek().Providers)
		}
		a, b, open := "服务商 A", "服务商 B", u.prov.open.Peek
		if page == "routes" {
			a, b = "AI 服务", "开发"
			open = func() string { return u.routes.group.Peek() }
		}
		at := func(name string) ui.Rect {
			t.Helper()
			r, ok := tt.AccessByRole(ui.RoleButton, name)
			if !ok {
				t.Fatalf("%s: no row %q: %q", page, name, tt.Texts())
			}
			return r.Bounds
		}

		r := at(b)
		if !gripBars(tt, r, sideGripIn, 1133) {
			t.Errorf("%s: no handle at rest", page)
		}
		shot(t, tt, "grip-"+page)

		p := ui.Point{X: r.X + 20, Y: r.Y + r.H/2}
		was := open()
		tt.Press(p, 0)
		tt.Release(p)
		tt.Advance(time.Second)
		if open() == was {
			t.Errorf("%s: a click on the handle opens nothing", page)
		}

		for _, x := range []float32{2, 8, 20, sideGripW - 2} {
			for _, finger := range []bool{false, true} {
				before, from, to := order(), at(a), at(b)
				p := ui.Point{X: from.X + x, Y: from.Y + from.H/2}
				down, move, up := func(p ui.Point) { tt.Press(p, 0) }, tt.MoveTo, tt.Release
				if finger {
					down, move, up = tt.FingerDown, tt.FingerMove, tt.FingerUp
				}
				down(p)
				for i := 1; i <= 20; i++ {
					p.Y = from.Y + from.H/2 + (to.Y-from.Y)*float32(i)/20
					move(p)
					tt.Advance(50 * time.Millisecond)
				}
				if tt.HasText(sortHint()) {
					t.Errorf("%s: a tip shows over the rows as one is dragged", page)
				}
				up(p)
				tt.Advance(time.Second)
				if slices.Equal(order(), before) {
					t.Errorf("%s: dragged from +%g, finger %v: nothing moved", page, x, finger)
				}
			}
		}
	}
}

// TestGripsDesktop: on a desktop the handle shows with the pointer on the
// row.
func TestGripsDesktop(t *testing.T) {
	u := windowFixture(t)
	u.page.Set("routes")
	tt := ui.NewTester(u.view, 1060, 700)
	tt.Advance(2 * time.Second)
	a, ok := tt.AccessByRole(ui.RoleButton, "开发")
	if !ok {
		t.Fatalf("no row: %q", tt.Texts())
	}
	if gripBars(tt, a.Bounds, sideGripIn, 1060) {
		t.Error("the handle shows with the pointer elsewhere")
	}
	tt.MoveTo(a.Bounds.Center())
	tt.Advance(time.Second)
	if !gripBars(tt, a.Bounds, sideGripIn, 1060) {
		t.Error("no handle with the pointer on the row")
	}
}

// TestPhoneGripsDrag: a phone's lists of groups and of sources have the
// handle too, always there, which a finger drags; a tap on it opens the row.
func TestPhoneGripsDrag(t *testing.T) {
	for _, page := range []string{"routes", "providers"} {
		clear(phoneSheets)
		u := providersUIFixture(t)
		a, b := "服务商 A", "服务商 B"
		order := func() []string { return provIDs(u.snap.Peek().Providers) }
		if page == "routes" {
			u = fixtureUI()
			u.page.Set("settings")
			a, b = "AI 服务", "开发"
			order = func() []string { return slices.Clone(u.shownSettings().Routing.GroupOrder()) }
		}
		tt := ui.NewTester(u.view, phoneW, phoneH)
		defer tt.Close()
		phoneSettle(tt)
		if page == "routes" {
			u.phonePush("/settings/routes")
			phoneSettle(tt)
		}
		at := func(name string) ui.Rect {
			t.Helper()
			r, ok := tt.AccessByRole(ui.RoleButton, name)
			if !ok {
				t.Fatalf("%s: no row %q: %q", page, name, tt.Texts())
			}
			return r.Bounds
		}
		shot(t, tt, "grip-phone-"+page)
		if r := at(b); r.X != 0 || !gripBars(tt, r, 4, phoneW) {
			t.Errorf("%s: no handle at rest, the row at %v", page, r)
		}
		for _, x := range []float32{6, phoneGripW - 3} {
			before, from, to := order(), at(a), at(b)
			y0, y1 := from.Y+from.H/2, to.Y+to.H/2
			tt.FingerDown(ui.Point{X: x, Y: y0})
			for i := 1; i <= 20; i++ {
				tt.FingerMove(ui.Point{X: x, Y: y0 + (y1-y0)*float32(i)/20})
				tt.Advance(16 * time.Millisecond)
			}
			tt.FingerUp(ui.Point{X: x, Y: y1})
			phoneSettle(tt)
			if slices.Equal(order(), before) {
				t.Errorf("%s: dragged from %g: nothing moved", page, x)
			}
		}
		r := at(a)
		p := ui.Point{X: 8, Y: r.Y + r.H/2}
		tt.FingerDown(p)
		tt.FingerUp(p)
		phoneSettle(tt)
		if !u.phoneRouter().CanGoBack() || page == "routes" && u.home.sub.Peek() != "ai" {
			t.Errorf("%s: a tap on the handle opens nothing", page)
		}
		noUntracked(t, tt)
	}
}
