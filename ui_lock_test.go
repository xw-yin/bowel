package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/settings"
)

// lockFixture is the board with route group ai's detail open.
func lockFixture(t *testing.T) *UI {
	u := windowFixture(t)
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	u.home.open("routes", "ai")
	return u
}

// windowFixture is the board, once the window's files are ported.
func windowFixture(t *testing.T) *UI {
	return fixtureUI()
}

// setRoute changes route group id in u's snapshot.
func setRoute(u *UI, id string, fn func(r *RouteView)) {
	u.editSnap(func(s *Snapshot) {
		for i := range s.Routes {
			if s.Routes[i].ID == id {
				fn(&s.Routes[i])
			}
		}
	})
}

// The first lock waits for the dialog saying what it does; the lock is on
// once that is confirmed.
func TestFirstLockAsks(t *testing.T) {
	u := lockFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if err := tt.Click("锁定出口"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	if u.lockAsk.Peek() != "ai" {
		t.Fatalf("lockAsk %q, want ai", u.lockAsk.Peek())
	}
	if u.shownSettings().Routing.Locked("ai") {
		t.Fatal("locked before the dialog was answered")
	}
	if !hasTextPart(tt, "关闭接管时") {
		t.Errorf("the dialog doesn't say what the lock does: %q", tt.Texts())
	}
	shot(t, tt, "lock-ask")
	defer func() { shot(t, tt, "lock-detail") }()
	if err := tt.Click("锁定"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	if u.lockAsk.Peek() != "" || !u.shownSettings().Routing.Locked("ai") {
		t.Errorf("after 锁定: ask %q, locked %v", u.lockAsk.Peek(), u.shownSettings().Routing.Locked("ai"))
	}
}

// Cancelling the dialog leaves the group as it was.
func TestFirstLockCancel(t *testing.T) {
	u := lockFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if err := tt.Click("锁定出口"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.lockAsk.Peek() != "" || u.shownSettings().Routing.Locked("ai") {
		t.Errorf("after 取消: ask %q, locked %v", u.lockAsk.Peek(), u.shownSettings().Routing.Locked("ai"))
	}
}

// Once a group is locked, another is locked with a click.
func TestLaterLockIsAClick(t *testing.T) {
	u := lockFixture(t)
	setRoute(u, "ai", func(r *RouteView) { r.Locked = true })
	u.home.sub.Set("media")
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if err := tt.Click("锁定出口"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.lockAsk.Peek() != "" || !u.shownSettings().Routing.Locked("media") {
		t.Errorf("ask %q, media locked %v", u.lockAsk.Peek(), u.shownSettings().Routing.Locked("media"))
	}
}

// With takeover off, the board says which locked groups are refused, and
// their row says why their connections fail.
func TestLockedBoardWhenOff(t *testing.T) {
	onTablet(t)
	u := windowFixture(t)
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = false, StateOff })
	u.editSnap(func(s *Snapshot) { s.Takeover.Lock = &Entry{Wanted: true, Status: "on"} })
	setRoute(u, "ai", func(r *RouteView) { r.Locked, r.Refused = true, true })
	name := u.route("ai").Name
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if !hasTextPart(tt, "出口锁定 · 经系统代理拦下 "+name) {
		t.Errorf("the takeover cell doesn't say the lock holds: %q", tt.Texts())
	}
	if _, ok := tt.Find(refusedSay()); !ok {
		t.Errorf("no mark saying the group is refused: %q", tt.Texts())
	}
	shot(t, tt, "lock-off-board")
	u.home.x.Set("routes")
	tt.Advance(2 * time.Second)
	if !hasTextPart(tt, refusedSay()) {
		t.Errorf("the route list doesn't say why the group fails: %q", tt.Texts())
	}

}

// A lock that can't hold, the system proxy being elsewhere, says so.
func TestLockThatCantHold(t *testing.T) {
	u := windowFixture(t)
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = false, StateOff })
	u.editSnap(func(s *Snapshot) {
		s.Takeover.Lock = &Entry{Wanted: true, Status: "error", Detail: "系统代理没有指向 Bowel，锁定的路由组这时拦不住"}
	})
	setRoute(u, "ai", func(r *RouteView) { r.Locked, r.Refused = true, true })
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if !hasTextPart(tt, "拦不住") {
		t.Errorf("a lock that can't hold isn't said: %q", tt.Texts())
	}
}

// The first-lock dialog says what the lock can't do without TUN.
func TestFirstLockSaysProxyOnly(t *testing.T) {
	u := lockFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if err := tt.Click("锁定出口"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	for _, part := range []string{"只管得住跟随系统代理的程序", "命令行工具、SDK 和应用仍会直连", "请开着 TUN"} {
		if !hasTextPart(tt, part) {
			t.Errorf("the dialog doesn't say %q: %q", part, tt.Texts())
		}
	}
}

// With takeover off there is no TUN: the board's line doesn't claim more
// than the system proxy can hold.
func TestLockedBoardSaysProxyOnly(t *testing.T) {
	onTablet(t)
	u := windowFixture(t)
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = false, StateOff })
	u.editSnap(func(s *Snapshot) { s.Takeover.Lock = lockEntry(true, true, false, true, "") })
	setRoute(u, "ai", func(r *RouteView) { r.Locked, r.Refused = true, true })
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if !hasTextPart(tt, "经系统代理拦下") || hasTextPart(tt, "正在拦下") {
		t.Errorf("the line claims every program is held: %q", tt.Texts())
	}
}

// Takeover by TUN alone whose TUN is lost: the board says the system proxy
// stands in, or that nothing holds the lock, and the group's row and
// padlock say so when it is not held.
func TestLockWhenTunIsLost(t *testing.T) {
	u := windowFixture(t)
	u.editSnap(func(s *Snapshot) { s.Takeover.Lock = lockEntry(true, false, true, true, "") })
	setRoute(u, "ai", func(r *RouteView) { r.Locked = true })
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if !hasTextPart(tt, "系统代理暂时指向 Bowel") || hasTextPart(tt, "拦下") {
		t.Errorf("the board doesn't say the system proxy stands in for TUN: %q", tt.Texts())
	}
	shot(t, tt, "lock-tun-lost-fallback")

	u = windowFixture(t)
	u.editSnap(func(s *Snapshot) { s.Takeover.Lock = lockEntry(true, false, true, false, "") })
	setRoute(u, "ai", func(r *RouteView) { r.Locked, r.Unheld = true, true })
	tt = ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if !hasTextPart(tt, "现在没有守住") {
		t.Errorf("a lock nothing holds isn't said: %q", tt.Texts())
	}
	if _, ok := tt.Find(unheldSay()); !ok {
		t.Errorf("the padlock doesn't say the lock isn't holding: %q", tt.Texts())
	}
	shot(t, tt, "lock-tun-lost-unheld")
	u.home.x.Set("routes")
	tt.Advance(2 * time.Second)
	if !hasTextPart(tt, unheldSay()) {
		t.Errorf("the group's row doesn't say the lock isn't holding: %q", tt.Texts())
	}
}

// A locked group with no node that works: its row and detail say the lock
// refuses its connections, and the ways out.
func TestLockedGroupWithoutNodeSaysRefusing(t *testing.T) {
	u := lockFixture(t)
	u.editSnap(func(s *Snapshot) { s.Settings.Routing.SetLocked("ai", true) })
	setRoute(u, "ai", func(r *RouteView) { r.Locked, r.Broken = true, "all" })
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if !hasTextPart(tt, "没有可用节点，正在拦下") {
		t.Errorf("the lock's chip doesn't say it is refusing: %q", tt.Texts())
	}
	if !hasTextPart(tt, lockedOutSay()) {
		t.Errorf("the detail doesn't say the lock refuses, and the ways out: %q", tt.Texts())
	}
	shot(t, tt, "lock-no-node")
}

// The parts of the lock, each on its own: they run while the window's
// other files wait to be ported.

// lockParts is group rid's lock chip with the first-lock dialog, as a
// group's detail has them.
func lockParts(u *UI, rid string) *ui.Tester {
	return ui.NewTester(func() {
		p := palette()
		ui.Column().Children(func() { u.lockChip(p, rid) })
		u.lockDialog(p)
	}, 900, 700)
}

// The padlock follows its group: quiet while held, saying why while
// refused, and back once the group is held again.
func TestLockMarkFollowsGroup(t *testing.T) {
	r := ui.NewStore(RouteView{ID: "ai", Locked: true})
	tt := ui.NewTester(func() { lockMark(palette(), r.Get, 14) }, 300, 100)
	tt.Advance(time.Second)
	held := "出口锁定：" + lockSay()
	if _, ok := tt.Find(held); !ok {
		t.Fatalf("held: no padlock saying %q", held)
	}
	r.Update(func(v *RouteView) { v.Refused = true })
	tt.Advance(time.Second)
	if _, ok := tt.Find(refusedSay()); !ok {
		t.Errorf("refused: the padlock doesn't say why")
	}
	r.Update(func(v *RouteView) { v.Refused = false })
	tt.Advance(time.Second)
	if _, ok := tt.Find(held); !ok {
		t.Errorf("held again: the padlock still says it refuses")
	}
	noUntracked(t, tt)
}

// The first lock asks; 锁定 puts it on, and the chip says so.
func TestLockChipAsksThenLocks(t *testing.T) {
	u := snapUI()
	tt := lockParts(u, "ai")
	tt.Advance(time.Second)
	if !hasTextPart(tt, "只走节点，不改走直连") {
		t.Fatalf("the chip doesn't say what the lock does: %q", tt.Texts())
	}
	if err := tt.Click("出口锁定"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := u.lockAsk.Peek(); got != "ai" || u.shownSettings().Routing.Locked("ai") {
		t.Fatalf("after the chip: ask %q, locked %v", got, u.shownSettings().Routing.Locked("ai"))
	}
	for _, part := range []string{"锁定「AI 服务」的出口", "关闭接管时", "请开着 TUN"} {
		if !hasTextPart(tt, part) {
			t.Errorf("the dialog doesn't say %q: %q", part, tt.Texts())
		}
	}
	if err := tt.Click("锁定"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := u.lockAsk.Peek(); got != "" || !u.shownSettings().Routing.Locked("ai") {
		t.Errorf("after 锁定: ask %q, locked %v", got, u.shownSettings().Routing.Locked("ai"))
	}
	if hasTextPart(tt, "关闭接管时") {
		t.Errorf("the dialog stays open after 锁定")
	}
	if !hasTextPart(tt, "已锁定 · 走不了就断开") {
		t.Errorf("the chip doesn't say the group is locked: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// 取消, or Escape, closes the dialog and leaves the group unlocked; the
// chip asks again after.
func TestLockDialogCancels(t *testing.T) {
	for _, how := range []string{"取消", "Escape"} {
		u := snapUI()
		tt := lockParts(u, "ai")
		tt.Advance(time.Second)
		if err := tt.Click("出口锁定"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if how == "Escape" {
			tt.Key(0, ui.KeyEscape)
		} else if err := tt.Click(how); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if got := u.lockAsk.Peek(); got != "" || u.shownSettings().Routing.Locked("ai") || hasTextPart(tt, "关闭接管时") {
			t.Errorf("%s: ask %q, locked %v, dialog %v", how, got, u.shownSettings().Routing.Locked("ai"), hasTextPart(tt, "关闭接管时"))
		}
		if err := tt.Click("出口锁定"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if !hasTextPart(tt, "关闭接管时") {
			t.Errorf("%s: the chip doesn't ask again", how)
		}
		noUntracked(t, tt)
	}
}

// With a group locked already, the next is a click, and a second click
// takes it off.
func TestLockChipLaterIsAClick(t *testing.T) {
	u := snapUI()
	setRoute(u, "ai", func(r *RouteView) { r.Locked = true })
	tt := lockParts(u, "media")
	tt.Advance(time.Second)
	for _, want := range []bool{true, false} {
		if err := tt.Click("出口锁定"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if got := u.lockAsk.Peek(); got != "" || u.shownSettings().Routing.Locked("media") != want {
			t.Errorf("click: ask %q, locked %v, want %v", got, u.shownSettings().Routing.Locked("media"), want)
		}
	}
	noUntracked(t, tt)
}

// The chip says a locked group with no node is refused, and goes when an
// imported setup is used, and back when it is not.
func TestLockChipFollowsSnapshot(t *testing.T) {
	u := snapUI()
	u.editSnap(func(s *Snapshot) { s.Settings.Routing.SetLocked("ai", true) })
	tt := lockParts(u, "ai")
	tt.Advance(time.Second)
	setRoute(u, "ai", func(r *RouteView) { r.Locked, r.Broken = true, "all" })
	tt.Advance(time.Second)
	if !hasTextPart(tt, "没有可用节点，正在拦下") {
		t.Errorf("the chip doesn't say it is refusing: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.Imported = &ImportedView{} })
	tt.Advance(time.Second)
	if _, ok := tt.Find("出口锁定"); ok {
		t.Errorf("an imported setup still has the chip")
	}
	u.editSnap(func(s *Snapshot) { s.Imported = nil })
	tt.Advance(time.Second)
	if _, ok := tt.Find("出口锁定"); !ok {
		t.Errorf("the chip doesn't come back")
	}
	noUntracked(t, tt)
}
