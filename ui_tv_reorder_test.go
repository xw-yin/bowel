package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// tvKeys presses keys on the remote in turn, then wants the focus on want.
func tvKeys(t *testing.T, tt *ui.Tester, want string, keys ...ui.Key) {
	t.Helper()
	for _, k := range keys {
		tvPress(tt, k)
	}
	if got := tvFocused(tt); got != want {
		t.Fatalf("after %v: focus on %q, want %q", keys, got, want)
	}
}

// tvFullFixture is a TV's window on page's desktop page (tvFull), the
// remote's focus on; setup runs on the UI before its first frame.
func tvFullFixture(t *testing.T, page string, setup func(u *UI)) (*UI, *ui.Tester) {
	t.Helper()
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := fixtureUI()
	u.page.Set(page)
	u.tvs().full.Set(page)
	if setup != nil {
		setup(u)
	}
	tt := ui.NewTester(u.view, 960, 540)
	tt.Frame()
	tt.Advance(time.Second)
	return u, tt
}

// The providers' order by the remote, on 管理提供商: → from a provider
// reaches its ↑ and ↓, OK moves it, the focus staying with it, on ↓ once ↑
// has nowhere to go.
func TestTVReorderProviders(t *testing.T) {
	u, tt := tvFullFixture(t, "providers", nil)
	ids := func() []string {
		var out []string
		for _, pv := range u.snap.Peek().Providers {
			out = append(out, pv.ID)
		}
		return out
	}
	if got := ids(); !slices.Equal(got, []string{"a", "b", "c", "d"}) {
		t.Fatalf("the fixture's providers are %v", got)
	}
	tvKeys(t, tt, "全部更新", ui.KeyDown, ui.KeyLeft, ui.KeyLeft, ui.KeyDown)
	tvKeys(t, tt, "服务商 B", ui.KeyDown, ui.KeyDown)
	tvKeys(t, tt, "上移 服务商 B", ui.KeyRight)
	tvKeys(t, tt, "下移 服务商 B", ui.KeyEnter) // first now: ↑ has gone
	if got := ids(); !slices.Equal(got, []string{"b", "a", "c", "d"}) {
		t.Fatalf("up: the order is %v", got)
	}
	tvKeys(t, tt, "下移 服务商 B", ui.KeyEnter, ui.KeyEnter)
	if got := ids(); !slices.Equal(got, []string{"a", "c", "b", "d"}) {
		t.Fatalf("down twice: the order is %v", got)
	}
}

// Route groups and rule sets by the remote, on 全部分组与规则: → from a
// group in the list reaches its ↑ and ↓, and from there the open group's
// rule sets and theirs; each moves by OK, the focus staying with it.
func TestTVReorderGroupsAndRuleSets(t *testing.T) {
	u, tt := tvFullFixture(t, "home", func(u *UI) {
		u.editSnap(func(s *Snapshot) {
			st := &s.Settings
			st.Routing.AddRuleSet(st.Rules, "ai", "规则集一", "https://example.com/one.list")
			st.Routing.AddRuleSet(st.Rules, "ai", "规则集二", "https://example.com/two.list")
		})
		u.openGroup("ai")
		u.home.x.Set("routes")
		u.home.dtab.Set("rules")
	})
	order := func() []string { return u.shownSettings().Routing.GroupOrder() }
	if got := order(); !slices.Equal(got, []string{"default", "reject", "ai", "media", "dev", "direct"}) {
		t.Fatalf("the fixture's groups are %v", got)
	}
	tvKeys(t, tt, "流媒体", ui.KeyDown, ui.KeyDown, ui.KeyRight)
	tvKeys(t, tt, "上移 流媒体", ui.KeyRight)
	tvKeys(t, tt, "上移 流媒体", ui.KeyEnter)
	if got := order(); !slices.Equal(got, []string{"default", "reject", "media", "ai", "dev", "direct"}) {
		t.Fatalf("up: the order is %v", got)
	}
	// Above 拦截 is 其他流量's place, which stays last: ↑ goes, ↓ has it.
	tvKeys(t, tt, "下移 流媒体", ui.KeyEnter)
	if got := order(); !slices.Equal(got, []string{"default", "media", "reject", "ai", "dev", "direct"}) {
		t.Fatalf("up twice: the order is %v", got)
	}

	sets := func() []string {
		var out []string
		for _, s := range u.shownSettings().Routing.Services {
			if s.Source != "" {
				out = append(out, s.Name)
			}
		}
		return out
	}
	tvKeys(t, tt, "出口", ui.KeyRight)
	for i := 0; i < 4 && tvFocused(tt) != "规则集一"; i++ {
		tvPress(tt, ui.KeyDown)
	}
	tvKeys(t, tt, "下移 规则集一", ui.KeyRight)
	tvKeys(t, tt, "上移 规则集一", ui.KeyEnter) // last now: ↓ has gone
	if got := sets(); !slices.Equal(got, []string{"规则集二", "规则集一"}) {
		t.Fatalf("down: the rule sets are %v", got)
	}
}

// A row's ↑ and ↓ on their own: OK moves the row, made anew where it
// went, with the focus on the button pressed, or on the other once the
// row reaches the end.
func TestTVMovesKeepFocus(t *testing.T) {
	u := snapUI()
	order := ui.NewSignal("A B C")
	move := func(i, j int) func() {
		return func() {
			o := strings.Fields(order.Peek())
			o[i], o[j] = o[j], o[i]
			order.Set(strings.Join(o, " "))
		}
	}
	tt := ui.NewTester(func() {
		u.tvs().c = ui.Current()
		p := palette()
		ui.DynamicOn(order.Get, func(key string) {
			o := strings.Fields(key)
			ui.Column().Children(func() {
				for i, name := range o {
					var up, down func()
					if i > 0 {
						up = move(i, i-1)
					}
					if i < len(o)-1 {
						down = move(i, i+1)
					}
					ui.Row().Key(name).Children(func() {
						ui.Text(name)
						u.tvMoves(p, name, name, up, down)
					})
				}
			})
		})
	}, 400, 400)
	tt.Advance(time.Second)
	if err := tt.Click("下移 A"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	if order.Peek() != "B A C" || tvFocused(tt) != "下移 A" {
		t.Fatalf("down: order %q, focus on %q", order.Peek(), tvFocused(tt))
	}
	if err := tt.Click("下移 A"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if order.Peek() != "B C A" || tvFocused(tt) != "上移 A" {
		t.Fatalf("down to the end: order %q, focus on %q, want 上移 A", order.Peek(), tvFocused(tt))
	}
	noUntracked(t, tt)
}
