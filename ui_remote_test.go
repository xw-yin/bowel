package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
)

// remoteFixture is the app's window on page as a TV shows it with a
// tablet's pages, driven by a remote.
func remoteFixture(t *testing.T, page string, setup func(u *UI)) (*UI, *ui.Tester) {
	t.Helper()
	railTest = true
	tvRemote.Store(true)
	t.Cleanup(func() { railTest = false; tvRemote.Store(false) })
	u := snapUI()
	u.page.Set(page)
	if setup != nil {
		setup(u)
	}
	tt := ui.NewTester(u.view, 960, 540)
	remoteRun(tt, time.Second)
	return u, tt
}

func remoteRun(tt *ui.Tester, d time.Duration) {
	for ; d > 0; d -= 50 * time.Millisecond {
		tt.Advance(50 * time.Millisecond)
	}
}

func remoteKeys(t *testing.T, tt *ui.Tester, want string, keys ...ui.Key) {
	t.Helper()
	for _, k := range keys {
		tt.Key(0, k)
		remoteRun(tt, 600*time.Millisecond)
	}
	if got := tvFocused(tt); got != want {
		t.Fatalf("after %v the focus is on %q, want %q", keys, got, want)
	}
}

func remoteHold(tt *ui.Tester) {
	tt.KeyPress(0, ui.KeyEnter)
	tt.Advance(500 * time.Millisecond)
	tt.KeyRelease(0, ui.KeyEnter)
	remoteRun(tt, 200*time.Millisecond)
}

// TestRemoteProviders walks 提供商: from the list into the source chosen
// and back, and moves a source by holding OK on it.
func TestRemoteProviders(t *testing.T) {
	u, tt := remoteFixture(t, "providers", nil)
	ids := func() []string { return provIDs(u.snap.Peek().Providers) }
	was := ids()
	first, second := u.snap.Peek().Providers[0], u.snap.Peek().Providers[1]
	// Into the list, on the source shown.
	remoteKeys(t, tt, first.Name, ui.KeyDown, ui.KeyEnter)
	remoteKeys(t, tt, second.Name, ui.KeyDown)
	if got := u.prov.open.Peek(); got != second.ID {
		t.Fatalf("resting on %s shows %q", second.Name, got)
	}
	tt.Key(0, ui.KeyRight)
	remoteRun(tt, 300*time.Millisecond)
	if got := tvFocused(tt); got == second.Name || got == "启用" {
		t.Fatalf("→ went to %q: want the source's first action, not its switch", got)
	}
	remoteKeys(t, tt, second.Name, ui.KeyEscape)
	remoteHold(tt)
	if _, ok := tt.Find("放下"); !ok {
		t.Error("nothing says how to put it down")
	}
	remoteKeys(t, tt, second.Name, ui.KeyUp)
	if got := ids(); !slices.Equal(got, was) {
		t.Fatalf("moved before it was put down: %v", got)
	}
	remoteKeys(t, tt, second.Name, ui.KeyEscape)
	if got := ids(); !slices.Equal(got, was) {
		t.Fatalf("Back kept the move: %v", got)
	}
	remoteHold(tt)
	remoteKeys(t, tt, second.Name, ui.KeyUp, ui.KeyEnter)
	if got := ids(); got[0] != second.ID || got[1] != first.ID {
		t.Fatalf("put down, the order is %v", got)
	}
}

// TestRemoteHome opens each cell of 总控 from the board, and folds it up
// again with Back, which then goes to the navigation.
func TestRemoteHome(t *testing.T) {
	for _, way := range [][]ui.Key{
		{ui.KeyDown},
		{ui.KeyDown, ui.KeyRight},
		{ui.KeyDown, ui.KeyRight, ui.KeyRight},
		{ui.KeyDown, ui.KeyDown},
	} {
		u, tt := remoteFixture(t, "home", nil)
		for _, k := range append([]ui.Key{ui.KeyRight}, way...) {
			tt.Key(0, k)
			remoteRun(tt, 300*time.Millisecond)
		}
		at, _ := focusedRect(tt)
		tt.Key(0, ui.KeyEnter)
		remoteRun(tt, 1500*time.Millisecond)
		open := u.home.x.Peek()
		if open == "" {
			t.Errorf("%v: OK on the cell at %v opened nothing", way, at)
			tt.Close()
			continue
		}
		for i := 0; i < 3 && u.home.x.Peek() != ""; i++ {
			tt.Key(0, ui.KeyEscape)
			remoteRun(tt, time.Second)
		}
		if got := u.home.x.Peek(); got != "" {
			t.Errorf("Back left %q open", got)
		}
		remoteKeys(t, tt, "总控", ui.KeyEscape)
		tt.Close()
	}
}

// TestRemoteRoutes goes into the list of 路由组, moves a group and goes into
// one and back.
func TestRemoteRoutes(t *testing.T) {
	u, tt := remoteFixture(t, "routes", nil)
	defer tt.Close()
	order := func() []string {
		return slices.DeleteFunc(u.shownSettings().Routing.GroupOrder(), func(id string) bool { return !routes.Movable(id) })
	}
	was := order()
	name := u.listedRoute(was[1]).Name
	tt.Key(0, ui.KeyRight)
	remoteRun(tt, 300*time.Millisecond)
	for i := 0; i < 12 && !strings.HasPrefix(tvFocused(tt), name); i++ {
		t.Logf("%q", tvFocused(tt))
		if i == 1 && tvFocused(tt) == "" {
			tt.Key(0, ui.KeyEnter)
		} else {
			tt.Key(0, ui.KeyDown)
		}
		remoteRun(tt, 500*time.Millisecond)
	}
	if got := u.shownGroup(); got != was[1] {
		t.Fatalf("resting on %s (%q) shows %s", was[1], tvFocused(tt), got)
	}
	remoteHold(tt)
	remoteKeys(t, tt, name, ui.KeyUp, ui.KeyEnter)
	if got := order(); got[0] != was[1] {
		t.Fatalf("put down, the order is %v", got)
	}
	tt.Key(0, ui.KeyEnter)
	remoteRun(tt, 500*time.Millisecond)
	if got := tvFocused(tt); got == name {
		t.Fatal("OK on a group did not go into it")
	}
	remoteKeys(t, tt, name, ui.KeyEscape)
	remoteKeys(t, tt, "路由组", ui.KeyEscape)
	remoteKeys(t, tt, "总控", ui.KeyEscape) // and from there home
}

// TestRemoteSettings checks that the section the focus rests on is the one
// shown, and that → goes into its options.
func TestRemoteSettings(t *testing.T) {
	u, tt := remoteFixture(t, "settings", nil)
	for range 5 {
		tt.Key(0, ui.KeyDown)
		remoteRun(tt, 400*time.Millisecond)
		if got, want := tvFocused(tt), u.settingsSection().name(); got != want {
			t.Fatalf("the focus is on %q with %q shown", got, want)
		}
	}
	at := tvFocused(tt)
	tt.Key(0, ui.KeyRight)
	remoteRun(tt, 200*time.Millisecond)
	if tvFocused(tt) == at {
		t.Fatal("→ did not go into the options")
	}
	remoteKeys(t, tt, at, ui.KeyEscape)
	tt.Key(0, ui.KeyEnter)
	remoteRun(tt, 200*time.Millisecond)
	if tvFocused(tt) == at {
		t.Fatal("OK did not go into the options")
	}
	remoteKeys(t, tt, at, ui.KeyEscape)
	remoteKeys(t, tt, "设置", ui.KeyEscape)
	tt.Key(0, ui.KeyEscape)
	remoteRun(tt, 500*time.Millisecond)
	if got := u.page.Peek(); got != "home" {
		t.Fatalf("Back on the rail shows %q", got)
	}
}

// TestRemoteActivity goes down the connections as they change: the focus
// stays on its row and in view, and Back closes a row's detail first.
func TestRemoteActivity(t *testing.T) {
	u, tt := remoteFixture(t, "activity", nil)
	now := time.Now()
	feed := func() { now = now.Add(time.Second); u.act.apply(demoConns(now), nil); tt.Frame() }
	feed()
	tt.Key(0, ui.KeyRight)
	for range 3 {
		tt.Key(0, ui.KeyDown)
	}
	tt.Key(0, ui.KeyEnter)
	remoteRun(tt, 300*time.Millisecond)
	for i := range 6 {
		tt.Key(0, ui.KeyDown)
		feed()
		remoteRun(tt, 600*time.Millisecond)
		r, ok := focusedRect(tt)
		t.Logf("%d: %q at %v", i, tvFocused(tt), r)
		if !ok || r.Y < 140 || r.Y+r.H > 540 {
			t.Errorf("step %d: the row with the focus is at %v", i, r)
		}
	}
	row := tvFocused(tt)
	// The numbers change while OK is down: it opens the row all the same.
	tt.KeyPress(0, ui.KeyEnter)
	feed()
	tt.KeyRelease(0, ui.KeyEnter)
	remoteRun(tt, 300*time.Millisecond)
	if u.act.open.Peek() == "" {
		t.Fatalf("OK on %q opened nothing", row)
	}
	// Into the detail, made again each second as its numbers change.
	for i := range 5 {
		was := tvFocused(tt)
		if i%2 == 0 {
			tt.Key(0, ui.KeyDown)
			remoteRun(tt, 130*time.Millisecond)
			was = tvFocused(tt)
		}
		feed()
		for range 12 {
			tt.Advance(16 * time.Millisecond)
			if got := tvFocused(tt); got != was {
				t.Fatalf("round %d: the focus went from %q to %q as the row was made again", i, was, got)
			}
		}
		t.Logf("in the detail: %q, open %q", was, u.act.open.Peek())
	}
	feed()
	tt.Key(0, ui.KeyEscape)
	remoteRun(tt, 300*time.Millisecond)
	if got := tvFocused(tt); got != row || u.act.open.Peek() != "" {
		t.Fatalf("Back from the detail: on %q with %q open, want %q", got, u.act.open.Peek(), row)
	}
}

// TestRemoteChoices passes over a segmented control's choices with the
// arrows: only OK chooses.
func TestRemoteChoices(t *testing.T) {
	u, tt := remoteFixture(t, "settings", func(u *UI) { u.set.section.Set("look") })
	was := u.shownSettings()
	tt.Key(0, ui.KeyRight)
	remoteRun(tt, 200*time.Millisecond)
	tt.Key(0, ui.KeyRight)
	remoteRun(tt, 200*time.Millisecond)
	for _, k := range []ui.Key{ui.KeyRight, ui.KeyRight, ui.KeyDown, ui.KeyDown, ui.KeyRight, ui.KeyDown, ui.KeyUp, ui.KeyUp, ui.KeyUp} {
		at := tvFocused(tt)
		tt.Key(0, k)
		remoteRun(tt, 100*time.Millisecond)
		t.Logf("%v: %q to %q", k, at, tvFocused(tt))
	}
	if now := u.shownSettings(); !reflect.DeepEqual(now, was) {
		t.Fatal("the arrows changed the settings")
	}
}

// TestRemoteNodeOrder moves a node of 顺序选择 by holding OK on it, with no
// ↑ and ↓ on its row.
func TestRemoteNodeOrder(t *testing.T) {
	u, tt := remoteFixture(t, "home", func(u *UI) {
		u.openGroup("ai")
		u.home.x.Set("routes")
		u.draftPolicy("ai", func(q *routes.Policy) {
			n := u.snap.Peek().Nodes
			q.Mode, q.Order = routes.ModeOrder, []string{n[0].Name, n[1].Name, n[2].Name}
		})
	})
	order := func() []string { return u.policyNow("ai").Order }
	was := order()
	second := u.snap.Peek().Nodes[1].Display
	// Past the bar and the list, into the detail.
	for _, k := range []ui.Key{ui.KeyRight, ui.KeyDown, ui.KeyRight, ui.KeyEnter} {
		tt.Key(0, k)
		remoteRun(tt, 500*time.Millisecond)
		t.Logf("%q", tvFocused(tt))
	}
	for i := 0; i < 12 && !strings.HasPrefix(tvFocused(tt), second); i++ {
		tt.Key(0, ui.KeyDown)
		remoteRun(tt, 300*time.Millisecond)
		t.Logf("%q", tvFocused(tt))
	}
	second = tvFocused(tt)
	remoteHold(tt)
	remoteKeys(t, tt, second, ui.KeyUp)
	if got := order(); !slices.Equal(got, was) {
		t.Fatalf("moved before it was put down: %v", got)
	}
	remoteKeys(t, tt, second, ui.KeyEnter)
	if got := order(); got[0] != was[1] || got[1] != was[0] {
		t.Fatalf("put down, the order is %v", got)
	}
}
