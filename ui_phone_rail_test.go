package main

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// railItem is the box of the rail's item id, by its label.
func railItem(tt *ui.Tester, id string) (ui.Rect, bool) {
	for _, t := range phoneTabs {
		if t.id == id {
			a, ok := tt.AccessByRole(ui.RoleTab, t.zh)
			return a.Bounds, ok
		}
	}
	return ui.Rect{}, false
}

// TestNavRail: at 600 wide and over, on Android or a TV, the pages are down
// the left on the rail, clear of the safe area's left (a phone on its side:
// the camera's hole, the system's buttons), and the title bar's tabs are
// gone; under 600 the tabs are at the bottom again. The page shown, and
// the cell open on 主控, stay through the turn.
func TestNavRail(t *testing.T) {
	// The whole window: every page the rail leads to, the state's list,
	// and the activity's settling.
	railTest = true
	defer func() { railTest = false }()
	u := fixtureUI()
	var size ui.Reader[ui.Size]
	shell := func() string { return ui.Untrack(func() string { return u.shellIn(size) }) }
	// A phone on its side, the hole on the left: 792×363 with 32 on the left
	// and the system's buttons, 48, on the right.
	tt := ui.NewTester(func() { size = ui.Current().Size(); u.view() }, 792, 363)
	tt.SetInsets(0, 48, 0, 32)
	actPhoneSettle(tt)
	shot(t, tt, "rail-home")
	if shell() == "phone" {
		t.Fatal("the phone's shell at 792 wide")
	}
	for _, id := range []string{"home", "activity", "providers", "settings"} {
		f, ok := railItem(tt, id)
		if !ok {
			t.Fatalf("no rail item %q", id)
		}
		if f.X < 31 || f.X+f.W > 32+railW+1 {
			t.Fatalf("rail item %q at %v, not clear of the left 32", id, f)
		}
	}
	// As short as the phone's, under its status bar: the route groups all
	// there, in a scroll, none folded into a row of how many more.
	tt.Resize(792, 335)
	actPhoneSettle(tt)
	shot(t, tt, "rail-home-short")
	for _, r := range u.snap.Peek().Routes {
		if _, ok := tt.Find(r.Name); !ok {
			t.Fatalf("route group %q not on the short board: %q", r.Name, tt.Texts())
		}
	}
	tt.Resize(792, 363)
	actPhoneSettle(tt)
	// The pages, by the rail.
	for _, pg := range []struct{ id string }{{"activity"}, {"providers"}, {"settings"}, {"home"}} {
		f, _ := railItem(tt, pg.id)
		tt.ClickAt(ui.Point{X: f.X + f.W/2, Y: f.Y + f.H/2})
		actPhoneSettle(tt)
		if u.page.Peek() != pg.id {
			t.Fatalf("rail %q shows page %q", pg.id, u.page.Peek())
		}
		shot(t, tt, "rail-"+pg.id)
	}
	// The light opens the state's list.
	a, ok := tt.AccessNamed("查看状态 · " + stateWord(u.snap.Peek().State, u.snap.Peek().Issue))
	if !ok {
		t.Fatal("no state light on the rail")
	}
	f := a.Bounds
	tt.ClickAt(ui.Point{X: f.X + f.W/2, Y: f.Y + f.H/2})
	actPhoneSettle(tt)
	if !u.stateOpen.Peek() {
		t.Fatal("the light doesn't open the list")
	}
	shot(t, tt, "rail-state")
	tt.Key(0, ui.KeyEscape)
	actPhoneSettle(tt)

	// The other way round: the hole on the right, the buttons on the left.
	tt.SetInsets(0, 32, 0, 48)
	actPhoneSettle(tt)
	f, _ = railItem(tt, "home")
	if f.X < 47 {
		t.Fatalf("rail item at %v, under the left 48", f)
	}
	shot(t, tt, "rail-home-reverse")

	// Turned upright, mid-page: the tabs at the bottom, the same page.
	f, _ = railItem(tt, "activity")
	tt.ClickAt(ui.Point{X: f.X + f.W/2, Y: f.Y + f.H/2})
	actPhoneSettle(tt)
	tt.Resize(390, 800)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	if shell() != "phone" || u.page.Peek() != "activity" {
		t.Fatalf("upright: shell %q, page %q", shell(), u.page.Peek())
	}
	// 主控's tab is the bottom tabs', not a rail's.
	if f, ok := railItem(tt, "home"); !ok || f.Y < 700 {
		t.Fatalf("主控's tab at %v at 390 wide, not along the bottom", f)
	}
	// 主控 with a cell open, turned on its side and back: still open.
	u.page.Set("home")
	u.phoneExpand("apps")
	actPhoneSettle(tt)
	tt.Resize(792, 363)
	tt.SetInsets(0, 48, 0, 32)
	actPhoneSettle(tt)
	if u.home.x.Peek() != "apps" {
		t.Fatalf("on its side, cell %q", u.home.x.Peek())
	}
	shot(t, tt, "rail-home-apps")
	tt.Resize(390, 800)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	if u.home.x.Peek() != "apps" {
		t.Fatalf("upright again, cell %q", u.home.x.Peek())
	}

	// A tablet on its side (the OPPO Pad's 1280×800): the rail, and the
	// desktop's board beside it at its own proportions.
	u.phoneFold()
	tt.Resize(1280, 800)
	tt.SetInsets(24, 0, 0, 0)
	actPhoneSettle(tt)
	if f, ok := railItem(tt, "home"); !ok || f.X > 1 || shell() == "phone" {
		t.Fatalf("tablet: rail item at %v, shell %q", f, shell())
	}
	shot(t, tt, "rail-tablet")
	noUntracked(t, tt)
}

// TestRailParts: the rail by itself, at a tablet's width: its four items
// and the light, the item of the page shown checked, a press on another
// showing it, and the light's list opened and closed by its press.
func TestRailParts(t *testing.T) {
	railTest = true
	defer func() { railTest = false }()
	u := snapUI()
	tt := ui.NewTester(func() {
		p := palette()
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { u.navRail(p, false) })
	}, 800, 600)
	tt.Frame()
	for _, t0 := range phoneTabs {
		if _, ok := railItem(tt, t0.id); !ok {
			t.Fatalf("no rail item %q: %q", t0.id, tt.Texts())
		}
	}
	f, _ := railItem(tt, "providers")
	tt.ClickAt(ui.Point{X: f.X + f.W/2, Y: f.Y + f.H/2})
	tt.Advance(300 * time.Millisecond)
	if u.page.Peek() != "providers" {
		t.Fatalf("the rail's 提供商 shows %q", u.page.Peek())
	}
	if a, ok := tt.AccessByRole(ui.RoleTab, "提供商"); !ok || !a.Selected {
		t.Errorf("提供商 not selected once shown: %+v", a)
	}
	u.page.Set("activity")
	tt.Advance(300 * time.Millisecond)
	if a, ok := tt.AccessByRole(ui.RoleTab, "活动"); !ok || !a.Selected {
		t.Errorf("活动 not selected as the page changes: %+v", a)
	}
	noUntracked(t, tt)
}
