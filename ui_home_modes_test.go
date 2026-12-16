package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestHomeTabletPortraitDoesNotCapHero: a one-column tablet lays out its
// hero from columnBoxes. The desktop grid heroH must not cap that content.
func TestHomeTabletPortraitDoesNotCapHero(t *testing.T) {
	onTablet(t)
	for _, dark := range []bool{false, true} {
		var nameY, buttonY float32
		for _, h := range []float32{600, 760} {
			u := fixtureUI()
			tt := ui.NewTesterWith(u.view, 680, h, ui.TesterOptions{Dark: dark})
			tt.Advance(time.Second)
			shot(t, tt, fmt.Sprintf("home-680x%v%s", h, map[bool]string{false: "", true: "-dark"}[dark]))
			if l := u.home.layout(); !l.column {
				t.Fatalf("%v: portrait board is not one column", h)
			} else if l.heroH != 0 {
				t.Errorf("%v: one-column board has desktop heroH %v", h, l.heroH)
			}
			name, ok := tt.Find("香港 03 IPLC")
			btn, ok2 := tt.Find("换节点")
			if !ok || !ok2 {
				t.Fatalf("%v: no hero name %v or button %v: %q", h, ok, ok2, tt.Texts())
			}
			if h == 600 {
				nameY, buttonY = name.Y, btn.Y
			} else if name.Y != nameY || btn.Y != buttonY {
				t.Errorf("%v: hero moved between portrait heights: name %v → %v, button %v → %v", h, nameY, name.Y, buttonY, btn.Y)
			}
			u.home.devOpen.Set(true)
			tt.Advance(time.Second)
			shot(t, tt, fmt.Sprintf("home-680x%v-open%s", h, map[bool]string{false: "", true: "-dark"}[dark]))
			if name2, _ := tt.Find("香港 03 IPLC"); name2 != name {
				t.Errorf("%v: unfolding moved the hero name %v → %v", h, name, name2)
			}
		}
	}
}

// TestHomeModesApartFromDevSetup: on the desktop's board the modes and the
// ways sit under a title of their own (模式与接管), not under 开发者配置;
// 开发者配置 is one folded row under them, its rows (局域网, 网关, 开发工具,
// 下载源, 开发者网络) shown only once it is pressed, and pressed again
// folded, the board staying as it is.
func TestHomeModesApartFromDevSetup(t *testing.T) {
	onTablet(t)
	for _, sz := range [][2]float32{{960, 660}, {1060, 760}, {1440, 900}} {
		u := fixtureUI()
		tt := ui.NewTester(u.view, sz[0], sz[1])
		tt.Advance(time.Second)
		shot(t, tt, fmt.Sprintf("home-%vx%v", sz[0], sz[1]))
		k, ok := tt.Find("模式与接管")
		if !ok {
			t.Fatalf("%v: no 模式与接管 title: %q", sz, tt.Texts())
		}
		dev, ok := tt.Find("开发者配置")
		if !ok {
			t.Fatalf("%v: no 开发者配置 row: %q", sz, tt.Texts())
		}
		for _, s := range []string{"规则模式", "全局模式", "直连模式", "系统代理", "TUN"} {
			r, ok := tt.Find(s)
			if !ok {
				t.Errorf("%v: no %q on the board", sz, s)
				continue
			}
			if r.Y < k.Y+k.H {
				t.Errorf("%v: %q at %v, not under 模式与接管 %v", sz, s, r, k)
			}
		}
		// 开发者配置's fold is on the title's line.
		if d := abs32(dev.Y + dev.H/2 - (k.Y + k.H/2)); d > 4 {
			t.Errorf("%v: 开发者配置 %v is not on 模式与接管's line %v", sz, dev, k)
		}
		// The rows' own words: the fold's summary may name what is on.
		rows := []string{"允许局域网连接", "开发工具", "自动直连 · Tailscale 未发现"}
		for _, s := range rows {
			if tt.HasText(s) {
				t.Errorf("%v: %q shows with 开发者配置 folded", sz, s)
			}
		}
		if err := tt.Click("开发者配置"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		shot(t, tt, fmt.Sprintf("home-%vx%v-dev-open", sz[0], sz[1]))
		if u.home.x.Peek() != "" {
			t.Errorf("%v: pressing 开发者配置 opened the cell %q", sz, u.home.x.Peek())
		}
		for _, s := range rows {
			if !tt.HasText(s) {
				t.Errorf("%v: %q not shown with 开发者配置 unfolded: %q", sz, s, tt.Texts())
			}
		}
		if err := tt.Click("开发者配置"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		for _, s := range rows {
			if tt.HasText(s) {
				t.Errorf("%v: %q still shows, folded again", sz, s)
			}
		}
		noUntracked(t, tt)
	}
}

// TestHomeTakeoverFoldedGivesHero: with 开发者配置 folded, 模式与接管 is
// the board's last row, its top on the line over 流量 and 连接, with what it
// shows inside it, and 主控 above it has the rest of the column; unfolded,
// the board is the grid again, 模式与接管 beside 路由组, with its rows
// inside it.
func TestHomeTakeoverFoldedGivesHero(t *testing.T) {
	onTablet(t)
	for _, sz := range [][2]float32{{960, 660}, {1060, 760}, {1440, 900}} {
		u := fixtureUI()
		tt := ui.NewTester(u.view, sz[0], sz[1])
		tt.Advance(time.Second)
		l := u.home.layout()
		hero, tk, rt, tr := l.final[0], l.final[2], l.final[3], l.final[4]
		if abs32(tk.Y-tr.Y) > .01 || abs32(tk.H-tr.H) > .01 {
			t.Errorf("%v: 模式与接管 %v is not in 流量's row %v", sz, tk, tr)
		}
		if hero.Y != 0 || abs32(hero.Y+hero.H+1-tk.Y) > .5 {
			t.Errorf("%v: 主控 %v and 模式与接管 %v don't fill the column", sz, hero, tk)
		}
		// 50: the board's top in the window.
		if m, ok := tt.Find("直连模式"); !ok || m.Y+m.H-50 > tk.Y+tk.H-18 {
			t.Errorf("%v: the modes %v %v run into 模式与接管's foot %v", sz, m, ok, tk)
		}
		u.home.devOpen.Set(true)
		tt.Advance(time.Second)
		l = u.home.layout()
		open, oh := l.final[2], l.final[0]
		if open.Y != rt.Y || oh.H >= hero.H {
			t.Errorf("%v: unfolded, 模式与接管 at %v beside 路由组 %v, 主控 %v (folded %v)", sz, open, rt, oh, hero)
		}
		if d, ok := tt.Find(devnetWord()); !ok || d.Y+d.H-50 > open.Y+open.H {
			t.Errorf("%v: unfolded, 开发者网络 at %v %v, out of 模式与接管 %v", sz, d, ok, open)
		}
	}
}

// TestHomeHeroSameFoldedOrNot: folded, 主控 is taller, and what it shows
// stays as the grid has it, at the top: the gap between the node's name and
// its buttons is the grid's, not the extra height, and folding or unfolding
// changes neither the name's size nor where it is.
func TestHomeHeroSameFoldedOrNot(t *testing.T) {
	onTablet(t)
	for _, sz := range [][2]float32{{960, 660}, {1060, 760}, {1440, 900}} {
		u := fixtureUI()
		tt := ui.NewTester(u.view, sz[0], sz[1])
		tt.Advance(time.Second)
		name, ok := tt.Find("香港 03 IPLC")
		btn, ok2 := tt.Find("换节点")
		if !ok || !ok2 {
			t.Fatalf("%v: no name %v or buttons %v: %q", sz, ok, ok2, tt.Texts())
		}
		if gap := btn.Y - (name.Y + name.H); gap > 260 {
			t.Errorf("%v: folded, %v between the name and the buttons", sz, gap)
		}
		// Under the buttons, the route's last 90 seconds take the height
		// the fold gave, down to the cell's foot.
		hero := u.home.layout().final[0]
		bars, ok := tt.Find("其他流量 · 最近 90 秒")
		if !ok || bars.Y-(btn.Y+btn.H) > 80 || hero.H+50-(bars.Y+bars.H) < 40 {
			t.Errorf("%v: folded, 主控 %v has no bars under its buttons %v: %v %v", sz, hero, btn, bars, ok)
		}
		u.home.devOpen.Set(true)
		tt.Advance(time.Second)
		name2, _ := tt.Find("香港 03 IPLC")
		btn2, _ := tt.Find("换节点")
		if name2 != name || btn2.Y != btn.Y {
			t.Errorf("%v: unfolding moved the name %v → %v, the buttons %v → %v", sz, name, name2, btn.Y, btn2.Y)
		}
	}
}

// TestHomeShortBoardFolded: on a short board, folded, the cell keeps its
// own layout, with the ways, the modes and the fold's row in it.
func TestHomeShortBoardFolded(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 660)
	tt.Advance(time.Second)
	shot(t, tt, "home-960x660")
	for s, id := range map[string]string{"系统代理": "takeover", "规则": "mode", "局域网共享 · 关 ›": "takeover"} {
		c := u.home.layout().final[slices.Index(controlCells[:], id)]
		r, ok := tt.Find(s)
		if !ok || r.Y-50 < c.Y || r.Y+r.H-50 > c.Y+c.H {
			t.Errorf("%q at %v %v, out of %s %v", s, r, ok, id, c)
		}
	}
	noUntracked(t, tt)
}

// TestHomeTrafficAppsFootsAligned: along the bottom, 流量's last line and
// 连接's end on one line, at the smallest window and larger, up to where
// 流量 has its bars beside the speed.
func TestHomeTrafficAppsFootsAligned(t *testing.T) {
	onTablet(t)
	for _, sz := range [][2]float32{{960, 660}, {1060, 760}, {1440, 900}, {1920, 1080}} {
		u := fixtureUI()
		tt := ui.NewTester(u.view, sz[0], sz[1])
		tt.Advance(time.Second)
		tr, ok := tt.Find("最近 90 秒 · 颜色 = 路由")
		ap, ok2 := tt.Find("完整日志 →")
		if !ok || !ok2 {
			t.Fatalf("%v: 流量's %v or 连接's foot %v missing: %q", sz, ok, ok2, tt.Texts())
		}
		if d := abs32(tr.Y + tr.H - (ap.Y + ap.H)); d > 1 {
			t.Errorf("%v: 流量 ends at %v, 连接 at %v: %v apart", sz, tr.Y+tr.H, ap.Y+ap.H, d)
		}
	}
}
