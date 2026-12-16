package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// tvTextUI is a TV's UI with 13 groups and 32 nodes, more of both than a
// screen holds, in 标准 or 大字.
func tvTextUI(t *testing.T, large bool) *UI {
	asTV(t)
	t.Cleanup(func() { useTVText(false) })
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		s.Settings.LargeText = large
		for i := len(s.Routes); i < 13; i++ {
			s.Routes = append(s.Routes, RouteView{ID: fmt.Sprintf("extra-%d", i), Name: fmt.Sprintf("分组 %d", i), Direct: true})
		}
		for i := len(s.Nodes); i < 32; i++ {
			n := s.Nodes[0]
			n.Name, n.Display, n.Routes = fmt.Sprintf("node-%d", i), fmt.Sprintf("节点 %d", i), nil
			n.Tested, n.Delay = true, 800+i // after those the fixture has
			s.Nodes = append(s.Nodes, n)
		}
	})
	return u
}

// tvGroupCards are the bounds of 主页's group cards, as laid out on the
// screen: those past its foot have none.
func tvGroupCards(u *UI, tt *ui.Tester) []ui.Rect {
	names := map[string]bool{}
	for _, g := range u.phoneGroupsShown() {
		names[g.Name] = true
	}
	var out []ui.Rect
	for _, a := range tt.AccessAll() {
		if name, _, ok := strings.Cut(a.Name, " · "); ok && names[name] && a.Role == ui.RoleButton && a.Bounds.H > 0 {
			out = append(out, a.Bounds)
		}
	}
	return out
}

// tvNodeRows are the bounds of the open list's nodes on the screen.
func tvNodeRows(u *UI, tt *ui.Tester) []ui.Rect {
	names := map[string]bool{}
	for _, n := range u.snap.Peek().Nodes {
		names[n.Display] = true
	}
	var out []ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleRadio && names[a.Name] && a.Bounds.H > 0 {
			out = append(out, a.Bounds)
		}
	}
	return out
}

func tvTallest(rs []ui.Rect) (whole int, h float32) {
	for _, r := range rs {
		h = max(h, r.H)
	}
	for _, r := range rs {
		if r.H > h-.5 {
			whole++
		}
	}
	return
}

// TestTVTextShowsMore: 标准, the default, shows more of the groups and
// more whole nodes on the first screen than 大字, while what the remote
// lands on is as large in both.
func TestTVTextShowsMore(t *testing.T) {
	if settings.Defaults.LargeText {
		t.Fatal("大字 is the default")
	}
	type seen struct {
		groups, nodes int
		third         float32 // how much of the third row of groups shows
		groupH, nodeH float32
		targets       map[string]float32
	}
	look := func(large bool) seen {
		name := map[bool]string{false: "standard", true: "large"}[large]
		u := tvTextUI(t, large)
		tt := tvShot(t, u, "tvt-home-"+name)
		defer tt.Close()
		var s seen
		cards := tvGroupCards(u, tt)
		s.groups, s.groupH = tvTallest(cards)
		for _, r := range cards {
			if r.H < s.groupH-.5 {
				s.third = r.H
			}
		}
		s.targets = map[string]float32{}
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleTab || a.Role == ui.RoleSwitch || a.Role == ui.RoleRadio {
				s.targets[a.Name] = a.Bounds.H
			}
		}
		u.tvs().pick.Set("ai")
		tvSettle(tt)
		tt.Advance(time.Second)
		shot(t, tt, "tvt-nodes-"+name)
		s.nodes, s.nodeH = tvTallest(tvNodeRows(u, tt))
		for _, page := range []string{"providers", "settings", "activity"} {
			u := tvTextUI(t, large)
			u.page.Set(page)
			tt := tvShot(t, u, "tvt-"+page+"-"+name)
			for _, a := range tt.AccessAll() {
				if b := a.Bounds; b.H > 0 && b.Y+b.H < 480 && (a.Role == ui.RoleButton || a.Role == ui.RoleSwitch) {
					s.targets[page+": "+a.Name] = b.H
				}
			}
			tt.Close()
		}
		return s
	}
	std, large := look(false), look(true)
	t.Logf("标准 %+v", std)
	t.Logf("大字 %+v", large)
	if std.groups < large.groups || std.third < 40 || std.third <= large.third {
		t.Errorf("groups: 标准 %d whole and %v of the next row, 大字 %d and %v", std.groups, std.third, large.groups, large.third)
	}
	if std.nodes <= large.nodes { // how many more is up to the system's font
		t.Errorf("nodes: 标准 %d whole, 大字 %d", std.nodes, large.nodes)
	}
	if std.groupH != large.groupH || std.nodeH != large.nodeH {
		t.Errorf("a group's card %v and a node %v high, in 大字 %v and %v", std.groupH, std.nodeH, large.groupH, large.nodeH)
	}
	for name, h := range large.targets {
		if got, ok := std.targets[name]; ok && got < h-1 {
			t.Errorf("%s is %v high, less than 大字's %v", name, got, h)
		}
	}
}

// TestTVTextFollowsTheSetting: OK on 大字, by the remote, draws the window
// in it at once with the focus where it was, keeps it for the next start,
// and 标准 takes it back; the desktop's 125% is laid over neither.
func TestTVTextFollowsTheSetting(t *testing.T) {
	asTV(t)
	t.Cleanup(func() { useTVText(false) })
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	a, _, _ := mcpApp(t)
	open := func() (*UI, *ui.Tester, *ui.Context) {
		saved, err := settings.Open(a.dataDir) // as a start reads it
		if err != nil {
			t.Fatal(err)
		}
		u := fixtureUI()
		u.app = a
		u.editSnap(func(s *Snapshot) { s.Settings = saved.Get() })
		u.page.Set("settings")
		var c *ui.Context
		tt := ui.NewTester(func() { c = ui.Current(); u.view() }, 960, 540)
		tt.Advance(time.Second)
		return u, tt, c
	}
	title := func(tt *ui.Tester) float32 {
		r, ok := tt.Find("在手机上设置")
		if !ok {
			t.Fatalf("no row: %q", tt.Texts())
		}
		return r.H
	}
	var base float32
	for i, want := range []struct {
		word  string
		key   ui.Key
		large bool
	}{{"大字", ui.KeyRight, true}, {"标准", ui.KeyLeft, false}} {
		u, tt, c := open()
		if i == 0 {
			base = title(tt)
		}
		from := map[bool]string{true: "标准", false: "大字"}[want.large]
		got := ""
		for range 14 {
			if got = tvWalk(tt, ui.KeyDown)[0]; got == from {
				break
			}
		}
		if got != from {
			t.Fatalf("down never reached %q, the size in use: on %q", from, got)
		}
		if got := tvWalk(tt, want.key)[0]; got != want.word {
			t.Fatalf("from %q to %q, want %q", from, got, want.word)
		}
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		waitFor(t, func() bool { return a.settings.Get().LargeText == want.large && !a.busy("settings") })
		tvSettle(tt)
		if got := tvFocused(tt); got != want.word {
			t.Errorf("the focus went to %q, want it left on %q", got, want.word)
		}
		if r, ok := tt.Find(want.word); !ok || r.Y < 0 || r.Y+r.H > 540 {
			t.Errorf("%q at %v, off the screen once picked", want.word, r)
		}
		if s := c.Theme().TextScale; s > 1 {
			t.Errorf("the desktop's scale, %v, is laid over the TV's", s)
		}
		if (tvBody == 18) != want.large {
			t.Errorf("%s drawn with a body of %v", want.word, tvBody)
		}
		shot(t, tt, "tvt-picked-"+map[bool]string{true: "large", false: "standard"}[want.large])
		// Back to 主页, as ever.
		tvWalk(tt, ui.KeyEscape)
		if u.page.Peek() != "home" {
			t.Errorf("back from 设置 to %q", u.page.Peek())
		}
		tt.Close()

		// The next start.
		_, tt, _ = open()
		if h := title(tt); (h > base) != want.large {
			t.Errorf("started again after %s: a title %v high, %v in 标准", want.word, h, base)
		}
		tt.Close()
	}
}

// TestTVTextInAllSettings: 全部设置 › 外观 has the same choice, in the TV's
// words rather than the desktop's percents.
func TestTVTextInAllSettings(t *testing.T) {
	u := tvTextUI(t, false)
	u.page.Set("settings")
	u.tvs().full.Set("settings")
	u.tvs().setSec.Set("look")
	tt := tvShot(t, u, "tvt-all-look")
	defer tt.Close()
	if !tt.HasText("字号") || !tt.HasText("标准") || tt.HasText("125%") {
		t.Fatalf("%q", tt.Texts())
	}
	if err := tt.Click("字号, 标准"); err != nil {
		t.Fatal(err)
	}
	tvSettle(tt)
	if err := tt.Click("大字"); err != nil {
		t.Fatal(err)
	}
	tvSettle(tt)
	if !u.shownSettings().LargeText || optTVScale.desc != 15 {
		t.Errorf("大字 picked: set %v, drawn with %+v", u.shownSettings().LargeText, optTVScale)
	}
}

// TestTVTextFits: in both sizes and every language, long names end in an
// ellipsis inside their card or row, and no word of the pages runs past
// the screen's sides.
func TestTVTextFits(t *testing.T) {
	defer i18n.Set("zh")
	long := "Very Long Provider Name 超长的名称用来测试截断 ロサンゼルス専用回線 Premium 0001"
	for _, large := range []bool{false, true} {
		for _, lang := range i18n.Languages {
			i18n.Set(lang)
			at := fmt.Sprintf("%s large=%v", lang, large)
			make := func(page string) *UI {
				u := tvTextUI(t, large)
				u.editSnap(func(s *Snapshot) {
					s.Settings.Language = lang
					for i := range s.Routes {
						if id := s.Routes[i].ID; id == s.Routes[0].ID || id == "ai" && page == "pick" {
							s.Routes[i].Name = long
						}
					}
					for i := range s.Nodes {
						s.Nodes[i].Display = long + fmt.Sprint(i)
					}
					for i := range s.Providers {
						s.Providers[i].Name = long + fmt.Sprint(i)
					}
				})
				return u
			}
			for _, page := range []string{"home", "activity", "providers", "settings", "pick"} {
				u := make(page)
				left := float32(0)
				if page == "pick" {
					u.tvs().pick.Set("ai")
					left = 380
				} else {
					u.page.Set(page)
				}
				tt := tvShot(t, u, fmt.Sprintf("tvt-long-%s-%s-%v", page, lang, large))
				tt.Advance(time.Second)
				for _, a := range tt.AccessAll() {
					b := a.Bounds
					if b.W == 0 || b.H == 0 || b.X < left || strings.HasPrefix(page, "settings") && a.Role == ui.RoleRadio && b.H > 60 {
						continue // off the screen, under the list, or a skin in its sideways row
					}
					if b.X+b.W > 960-tvX+40 {
						t.Errorf("%s %s: %q at %v runs past the screen's side", at, page, a.Name, b)
					}
				}
				if page == "home" {
					if r := tvGroupCards(u, tt); len(r) < 8 {
						t.Errorf("%s: %d groups on 主页", at, len(r))
					} else if _, h := tvTallest(r); h > 97 {
						t.Errorf("%s: a group's card is %v high: a name wrapped", at, h)
					}
					tvCheckTrafficWords(t, tt, u, at)
				}
				if page == "pick" {
					for _, a := range tt.AccessAll() {
						if a.Name == long && a.Bounds.X > 380 && a.Bounds.H > 50 {
							t.Errorf("%s: the list's title is %v high: it wrapped", at, a.Bounds.H)
						}
					}
				}
				tt.Close()
			}
		}
	}
}

// tvCheckTrafficWords: the traffic card's foot stays in the card, and each
// group the legend names keeps some of its name.
func tvCheckTrafficWords(t *testing.T, tt *ui.Tester, u *UI, at string) {
	t.Helper()
	var card ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == i18n.T("活动", "Activity") {
			card = a.Bounds
		}
	}
	if r, ok := tt.Find(i18n.T("颜色 = 路由", "Color = route")); !ok || r.X+r.W > card.X+card.W-19 {
		t.Errorf("%s: the colors' hint at %v runs out of the card at %v", at, r, card)
	}
	items, _ := tvLegendItems(u.phoneGroupsShown(), u.tvLegendTraffic())
	for _, l := range items {
		// The legend's is the first of the name: the cards come after it.
		if b, ok := tt.Find(l.name); !ok || b.X < card.X || b.X+b.W > card.X+card.W-19 || b.Y+b.H > card.Y+card.H || b.W < 20 {
			t.Errorf("%s: the legend has no room for %q: %v", at, l.name, b)
		}
	}
}
