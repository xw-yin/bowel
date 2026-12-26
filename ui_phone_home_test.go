package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// phoneFixture is the window at a phone's width, 390×800 under a status
// bar and over a home indicator, settled.
func phoneFixture(t *testing.T) (*UI, *ui.Tester) {
	t.Helper()
	u := fixtureUI()
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	phoneSettle(tt)
	return u, tt
}

// phoneSettle lets a second of frames go by, for what moves to rest.
func phoneSettle(tt *ui.Tester) {
	for range 60 {
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
	}
}

// phonePart is a tester of what view makes in p's palette, on a phone's
// screen, settled.
func phonePart(view func(p *pal)) *ui.Tester {
	tt := ui.NewTester(func() {
		p := windowPal(palette())
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper)).Children(func() { view(p) })
	}, phoneW, phoneH)
	tt.SetInsets(32, 0, 16, 0)
	phoneSettle(tt)
	return tt
}

// TestPhoneDevNetsIdle: on the board 路由组 lists 开发者网络 only while
// something is connected; idle, the line goes to a group of the user's.
func TestPhoneDevNetsIdle(t *testing.T) {
	u, tt := phoneFixture(t)
	u.editSnap(func(s *Snapshot) {
		s.Dev.Env.Tailscale = devnet.Tailscale{Installed: true, State: "Running", Iface: "utun4"}
	})
	u.tick.Set(Tick{ByRoute: map[string]int64{}})
	phoneSettle(tt)
	if tt.HasText("开发者网络") {
		t.Errorf("idle board lists 开发者网络: %q", tt.Texts())
	}
	if !tt.HasText("6 组") {
		t.Errorf("idle board counts the hidden 开发者网络 line: %q", tt.Texts())
	}
	u.tick.Set(Tick{ByRoute: map[string]int64{}, Active: 1})
	phoneSettle(tt)
	if !tt.HasText("开发者网络") {
		t.Errorf("board with a connection lacks 开发者网络: %q", tt.Texts())
	}
	if !tt.HasText("7 组") {
		t.Errorf("board with a connection doesn't count 开发者网络: %q", tt.Texts())
	}
}

// TestPhoneShortBoardKeepsAGroup: on a short phone (390×680), on Android
// and in a phone-wide window on a computer, 路由组 still shows a line of
// a group under its head, and the mode row and 接管 are still on screen.
func TestPhoneShortBoardKeepsAGroup(t *testing.T) {
	for _, mobile := range []bool{true, false} {
		t.Run(fmt.Sprintf("mobile=%v", mobile), func(t *testing.T) {
			was := onMobile
			onMobile = mobile
			defer func() { onMobile = was }()
			u := fixtureUI()
			tt := ui.NewTester(u.view, 390, 680)
			defer tt.Close()
			tt.SetInsets(32, 0, 16, 0)
			phoneSettle(tt)
			phoneShots(t, tt, fmt.Sprintf("phone-home-680-mobile-%v", mobile))
			routes, _ := tt.Find(phoneCellName("routes"))
			// The first line: 开发者网络 while something is connected, as
			// in the fixture, else the first group.
			first := u.phoneGroupsShown()[0].Name
			if ui.Untrack(func() bool { return u.tick.Get().Active > 0 && u.devNetsShown() }) {
				first = "开发者网络"
			}
			if g, ok := tt.Find(first); !ok || g.Y < routes.Y || g.Y+g.H > routes.Y+routes.H {
				t.Errorf("no group line in 路由组 %v: %q at %v %v; %q", routes, first, g, ok, tt.Texts())
			}
			bottom := float32(680 - 16 - phoneTabBarH)
			for _, s := range []string{panelModeName("rule"), "接管"} {
				if r, ok := tt.Find(s); !ok || r.Y+r.H > bottom+.5 {
					t.Errorf("%q off the first screen: %v %v", s, r, ok)
				}
			}
		})
	}
}

// TestPhoneHomeTwistedBorders: the line between 谁在用 and 刚刚 on the
// phone's home follows 边框 as the desktop's board does: straight, it is
// the gap, one column all the way down; twisted, it bends to either side of
// the gap, leaving it paper in places (#521).
func TestPhoneHomeTwistedBorders(t *testing.T) {
	was := onMobile
	onMobile = true
	defer func() { onMobile = was }()
	for _, borders := range []string{"straight", "twisted"} {
		t.Run(borders, func(t *testing.T) {
			u := fixtureUI()
			u.editSnap(func(s *Snapshot) { s.Settings.Borders = borders })
			tt := ui.NewTester(u.view, 390, 800)
			defer tt.Close()
			tt.SetInsets(32, 0, 16, 0)
			phoneSettle(tt)
			phoneShots(t, tt, "phone-home-borders-"+borders)
			apps, ok := tt.Find(phoneCellName("apps"))
			if !ok || apps.W < 100 || apps.H < 60 {
				t.Fatalf("no 谁在用 cell: %v %v", apps, ok)
			}
			img := tt.Image()
			gap := int(apps.X + apps.W + .5) // the 1 DIP between 谁在用 and 刚刚
			paper := img.RGBAAt(gap-6, int(apps.Y+apps.H/2))
			// Along the gap, away from the lines across it, the column of
			// the line: the pixel least like the paper within 4 of the gap.
			cols := map[int]bool{}
			for y := int(apps.Y) + 8; y < int(apps.Y+apps.H)-8; y++ {
				best, far := 0, -1
				for x := gap - 4; x <= gap+4; x++ {
					c := img.RGBAAt(x, y)
					d := absDiff(c.R, paper.R) + absDiff(c.G, paper.G) + absDiff(c.B, paper.B)
					if d > far {
						best, far = x, d
					}
				}
				if far == 0 {
					t.Fatalf("no line at y %d by the gap at x %d", y, gap)
				}
				cols[best] = true
			}
			if borders == "straight" && (len(cols) != 1 || !cols[gap]) {
				t.Errorf("straight: the line is in columns %v, want the gap %d alone", cols, gap)
			}
			if borders == "twisted" && len(cols) < 3 {
				t.Errorf("twisted: the line is in columns %v by the gap %d: it doesn't bend", cols, gap)
			}
		})
	}
}

// TestPhoneMobileNoWayRow: on Android and iOS the way is always TUN, which
// 接管's switch already turns: the controls show no read-only 方式 TUN row
// under it, and 接管 stays on the first screen.
func TestPhoneMobileNoWayRow(t *testing.T) {
	was := onMobile
	onMobile = true
	defer func() { onMobile = was }()
	_, tt := phoneFixture(t)
	if tt.HasText("方式") || tt.HasText("TUN") {
		t.Errorf("the controls still show the way: %q", tt.Texts())
	}
	if r, ok := tt.Find("接管"); !ok || r.Y+r.H > 800-16-phoneTabBarH {
		t.Errorf("接管 isn't on the first screen: %v %v", r, ok)
	}
}

// TestPhoneTakeoverTunError: with 接管 on and TUN failing to start, the
// word beside 接管 says so in the warning color, now that the home has no
// row of its own for TUN, unless the core itself is down; once TUN runs it
// is the state again.
func TestPhoneTakeoverTunError(t *testing.T) {
	was := onMobile
	onMobile = true
	defer func() { onMobile = was }()
	u, tt := phoneFixture(t)
	u.editSnap(func(s *Snapshot) {
		s.Takeover.On = true
		s.Takeover.Tun = Entry{Wanted: true, Status: "error", Detail: "VPN 权限被拒绝"}
	})
	phoneSettle(tt)
	var st phoneTakeover
	var warn style.Color
	phonePart(func(p *pal) {
		st, warn = ui.Untrack(func() phoneTakeover { return u.phoneTakeoverState(p) }), p.warn
	})
	if st.word != "TUN 没有启动" || st.col != warn || st.dot != warn {
		t.Errorf("TUN failing: %q in %v, dot %v; want TUN 没有启动 in the warning color %v", st.word, st.col, st.dot, warn)
	}
	if !tt.HasText("TUN 没有启动") {
		t.Errorf("the home doesn't say TUN failed: %q", tt.Texts())
	}
	// The core down is the worse news: it stays the red error, TUN or not.
	u.editSnap(func(s *Snapshot) {
		s.State = StateError
		s.Issue = &Issue{Level: "error", Text: "内核未运行"}
	})
	phoneSettle(tt)
	var signal style.Color
	phonePart(func(p *pal) {
		st, signal = ui.Untrack(func() phoneTakeover { return u.phoneTakeoverState(p) }), p.signal
	})
	if st.word != "异常" || st.col != signal {
		t.Errorf("core error under a failing TUN: %q in %v; want 异常 in the error color %v", st.word, st.col, signal)
	}
	u.editSnap(func(s *Snapshot) {
		s.State, s.Issue = StateOK, nil
		s.Takeover.Tun = Entry{Wanted: true, Status: "on"}
	})
	phoneSettle(tt)
	if tt.HasText("TUN 没有启动") {
		t.Errorf("TUN runs but the home still says it failed: %q", tt.Texts())
	}
}

// TestPhoneBoardLayout: with no cell open the board is one screen, the map
// at least phoneMapMin and the controls at the bottom; on a short board
// (390×680) 路由组 keeps a line and the map gives way below phoneMapMin
// (118 on a phone, 82 in a phone-wide window on a computer); with one open,
// it takes what the strips leave, each strip a line.
func TestPhoneBoardLayout(t *testing.T) {
	const w, h = 390, 800 - 32 - phoneTabBarH
	for _, mobile := range []bool{true, false} {
		was := onMobile
		onMobile = mobile
		const short = 680 - 32 - 16 - phoneTabBarH
		b := phoneBoardN(w, short, "", 7)
		m, r := b["map"], b["routes"]
		want := map[bool]float32{true: 118, false: 82}[mobile]
		if r.H < phoneRoutesH(1, 0) || m.H != want || m.H+1+r.H+1+100+1+b["hero"].H != short {
			t.Errorf("mobile=%v at 680: the map %v (want %v), 路由组 %v (want at least a line, %v)", mobile, m.H, want, r.H, phoneRoutesH(1, 0))
		}
		onMobile = was
	}
	for _, groups := range []int{1, 6, 30} {
		b := phoneBoardN(w, h, "", groups)
		if b["map"].H < phoneMapMin {
			t.Errorf("%d groups: the map is %v high", groups, b["map"].H)
		}
		if hero := b["hero"]; hero.Y+hero.H != h || hero.H < phoneHeroHeight() {
			t.Errorf("%d groups: the controls at %v on a board %v high", groups, hero, h)
		}
		if a, e := b["apps"], b["events"]; a.Y != e.Y || a.W+e.W+1 != w {
			t.Errorf("%d groups: 谁在用 %v and 刚刚 %v not side by side", groups, a, e)
		}
	}
	for _, open := range phoneCellIDs {
		b := phoneBoardN(w, h, open, 6)
		for _, id := range phoneCellIDs {
			r := b[id]
			if open == "routes" {
				if id == "routes" {
					if r != (ui.Rect{W: w, H: h}) {
						t.Errorf("routes open is %v, want full board %v", r, ui.Rect{W: w, H: h})
					}
				} else if r.H != 0 {
					t.Errorf("routes open: %s has height %v, want 0", id, r.H)
				}
				continue
			}
			if id == open {
				if r.H < h/2 {
					t.Errorf("%s open is %v high", id, r.H)
				}
			} else if r.H != phoneStripH {
				t.Errorf("%s open: %s's strip is %v high", open, id, r.H)
			}
		}
	}
}

// TestPhoneBack: back steps out of what is open, one thing at a time: a
// group shown from the list to the list, a cell to the board, another tab
// to 主控; on 主控 with nothing open it is the system's.
func TestPhoneBack(t *testing.T) {
	u := snapUI()
	if u.phoneTakesBack() {
		t.Fatal("back taken on 主控 with nothing open")
	}
	u.phoneExpand("routes")
	u.home.x.Set("routes")
	u.home.sub.Set("ai") // as a press in the list leaves it
	if !u.phoneTakesBack() {
		t.Fatal("back not taken with a cell open")
	}
	u.phoneEscape()
	if u.home.sub.Peek() != "" || u.home.x.Peek() != "routes" {
		t.Fatalf("back from a group of the list: open %q sub %q", u.home.x.Peek(), u.home.sub.Peek())
	}
	u.phoneEscape()
	if u.home.x.Peek() != "" {
		t.Fatalf("back left %q open (home.x %q)", u.home.x.Peek(), u.home.x.Peek())
	}
	u.page.Set("activity")
	if !u.phoneTakesBack() {
		t.Fatal("back not taken on 活动")
	}
	u.phoneEscape()
	if u.page.Peek() != "home" || u.phoneTakesBack() {
		t.Fatalf("back from 活动 went to %q", u.page.Peek())
	}
}

// TestPhoneTabBar: a press on a tab shows it, the bar marking it; the tab
// shown pressed again folds 主控's open cell. The bar follows the page
// as it changes from elsewhere, and goes while the keyboard is up.
func TestPhoneTabBar(t *testing.T) {
	u := snapUI()
	tt := phonePart(func(p *pal) {
		ui.Box().Style(style.Grow(1))
		ui.Show(phoneTabBarShown, func() { u.phoneTabBar(p) })
	})
	shot(t, tt, "phone-tabbar")
	if err := tt.Click("活动"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if u.page.Peek() != "activity" || !tt.Checked("活动") || tt.Checked("主控") {
		t.Fatalf("活动 pressed: page %q", u.page.Peek())
	}
	u.page.Set("home")
	phoneSettle(tt)
	if !tt.Checked("主控") {
		t.Error("the bar didn't follow the page")
	}
	u.phoneExpand("apps")
	if err := tt.Click("主控"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if u.home.x.Peek() != "" {
		t.Errorf("主控 pressed again left %q open", u.home.x.Peek())
	}
	tt.SetInsets(32, 0, 300, 0) // the keyboard
	phoneSettle(tt)
	if tt.HasText("活动") {
		t.Error("the bar shows over the keyboard")
	}
	noUntracked(t, tt)
}

// TestPhoneTabFace: the tab chosen grows its indicator from its middle,
// through the widths between, and the one left fades where it is.
func TestPhoneTabFace(t *testing.T) {
	on := ui.NewSignal(false)
	u := snapUI()
	tt := phonePart(func(p *pal) {
		b := ui.ButtonBase().Style(style.Direction(style.Vertical), style.Width(96), style.Height(80), style.Align(style.Center))
		u.phoneTabFace(p, b, "activity", tabActivity, "活动", on.Get)
	})
	// The indicator's box, 64 by 32, sits on the label, centered over it:
	// across its middle row, the pill's left edge, left of the icon, gives
	// its width.
	pill := func() float32 {
		l, ok := tt.Find("活动")
		if !ok {
			t.Fatalf("no label: %q", tt.Texts())
		}
		mid, row := l.X+l.W/2, l.Y-16
		img := tt.Image()
		sx := float32(img.Bounds().Dx()) / phoneW
		y := int(row * sx)
		bg := img.RGBAAt(int((mid-40)*sx), y)
		for x := int((mid - 36) * sx); x < int((mid-12)*sx); x++ {
			if img.RGBAAt(x, y) != bg {
				return 2 * (mid - float32(x)/sx)
			}
		}
		return 0
	}
	if w := pill(); w > 1 {
		t.Fatalf("off, an indicator %v wide shows", w)
	}
	on.Set(true)
	var ws []float32
	for range 16 {
		tt.Frame()
		ws = append(ws, pill())
		tt.Advance(16 * time.Millisecond)
	}
	between := 0
	for _, w := range ws {
		if w > 4 && w < 60 {
			between++
		}
	}
	if last := ws[len(ws)-1]; last < 60 || between < 2 {
		t.Errorf("the indicator didn't grow to 64: %v", ws)
	}
	on.Set(false)
	phoneSettle(tt)
	if w := pill(); w > 1 {
		t.Errorf("left, an indicator %v wide stays", w)
	}
	noUntracked(t, tt)
}

// TestPhoneHomeBoard: the home is one screen of cells; a press on one
// grows it in place, the desktop's way: the others squeeze into strips
// that stay on the board, one of which opens in its turn; the boxes move,
// and turned back they go back from where they are; back folds the cell.
func TestPhoneHomeBoard(t *testing.T) {
	u, tt := phoneFixture(t)
	shot(t, tt, "phone-board")
	for _, s := range []string{"路由组", "谁在用", "刚刚", "接管"} {
		if !tt.HasText(s) {
			t.Fatalf("no %q on the board: %q", s, tt.Texts())
		}
	}
	// The board is where the cells are, none open.
	m, _ := tt.Find(phoneCellName("map"))
	hero, _ := tt.Find(phoneCellName("hero"))
	board := ui.Rect{X: m.X, Y: m.Y, W: m.W, H: hero.Y + hero.H - m.Y}
	if m.H < phoneMapMin || hero.Y+hero.H > 800 {
		t.Fatalf("board doesn't fit one screen: map %v controls %v", m, hero)
	}
	at := func(open, id string) ui.Rect {
		r := phoneBoard(board.W, board.H, open)[id]
		r.X += board.X
		r.Y += board.Y
		return r
	}
	inside := func(s string, r ui.Rect) bool {
		f, ok := tt.Find(s)
		return ok && f.Y >= r.Y-1 && f.Y+f.H <= r.Y+r.H+1
	}

	// A press on the map opens it in place: the rest are strips under it,
	// still there and still saying what they are.
	tt.ClickAt(ui.Point{X: 200, Y: at("", "map").Y + at("", "map").H/2})
	var ys []float32
	for i := 0; i < 45; i++ {
		tt.Frame()
		if i%3 == 0 && i <= 30 {
			shot(t, tt, fmt.Sprintf("phone-map-open-%02d", i))
		}
		if f, ok := tt.Find("路由组"); ok {
			ys = append(ys, f.Y)
		}
		tt.Advance(16 * time.Millisecond)
	}
	shot(t, tt, "phone-map-open")
	if u.home.x.Peek() != "map" {
		t.Fatalf("map not open: %q", u.home.x.Peek())
	}
	for _, c := range []struct{ text, id string }{{"路由组", "routes"}, {"谁在用", "apps"}, {"刚刚", "events"}} {
		if !inside(c.text, at("map", c.id)) {
			f, _ := tt.Find(c.text)
			t.Errorf("%q at %v, not in its strip %v", c.text, f, at("map", c.id))
		}
	}
	// The strip went there, through the places between.
	if len(ys) < 3 || ys[1] == ys[len(ys)-1] {
		t.Errorf("路由组 didn't move to its strip: %v", ys)
	}
	if u.phoneRouter().CanGoBack() {
		t.Error("opening a cell pushed a page")
	}

	// A strip opens in its turn, the map going to a strip.
	r := at("map", "routes")
	tt.ClickAt(ui.Point{X: r.X + r.W - 40, Y: r.Y + r.H/2})
	phoneSettle(tt)
	shot(t, tt, "phone-strip-routes")
	if u.home.x.Peek() != "routes" {
		t.Fatalf("a press on the groups' strip opened %q", u.home.x.Peek())
	}

	// Back folds it.
	tt.Key(0, ui.KeyEscape)
	phoneSettle(tt)
	if u.home.x.Peek() != "" {
		t.Fatalf("still open after back: %q", u.home.x.Peek())
	}

	// Turned back on its way: it goes back from where it was, no jump.
	u.phoneExpand("apps")
	for i := 0; i < 8; i++ {
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
	}
	mid, _ := tt.Find("刚刚")
	u.phoneFold()
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	now, _ := tt.Find("刚刚")
	phoneSettle(tt)
	// A frame on, it is on its way back from where it was: toward where it
	// folds to and a short part of the way (the curve's first frame, a
	// sixth, under a fifth), not there at once.
	end, _ := tt.Find("刚刚")
	if way, step := end.Y-mid.Y, now.Y-mid.Y; way*step < 0 || step*step > way*way/25 {
		t.Errorf("turned back, it went from %v to %v, folding to %v", mid, now, end)
	}

	for _, id := range []string{"routes", "hero", "apps", "events"} {
		u.phoneExpand(id)
		phoneSettle(tt)
		shot(t, tt, "phone-open-"+id)
		u.phoneFold()
		phoneSettle(tt)
	}
	shot(t, tt, "phone-board-after")

	// The controls' cell opens from a press on its paper, not only its
	// corner: here between whose exit it is and 换节点, on their line.
	h := at("", "hero")
	tt.ClickAt(ui.Point{X: h.X + h.W*.6, Y: h.Y + 20})
	phoneSettle(tt)
	if u.home.x.Peek() != "hero" {
		t.Errorf("a press on the controls' cell didn't open it: %q", u.home.x.Peek())
	}
	noUntracked(t, tt)
}

// TestPhoneTabIndicatorColors: in every skin, dark and light, the tab
// bar's indicator stands apart from the bar, and the chosen tab's ink
// reads on it.
func TestPhoneTabIndicatorColors(t *testing.T) {
	ratio := contrast
	accents := []string{""}
	for _, a := range accentPresets {
		accents = append(accents, a.hex)
	}
	for _, k := range allSkins() {
		for _, dark := range []bool{false, true} {
			sp := k.pal(dark)
			if sp == nil || sp.dark != dark {
				continue
			}
			for _, a := range accents {
				p := *sp
				if a != "" {
					p.setAccent(a)
				}
				ind := phoneTabIndicator(&p)
				bar, ink := ratio(ind, p.card), ratio(p.ink, ind)
				if a == "" {
					t.Logf("%-10s dark=%-5v indicator/bar %.2f  ink/indicator %.2f", k.id, dark, bar, ink)
				}
				if bar < 1.4 || ink < 4.5 {
					t.Errorf("%s dark=%v accent %q: indicator/bar %.2f, ink/indicator %.2f", k.id, dark, a, bar, ink)
				}
			}
		}
	}
}

// TestPhoneTabSwitch: the tab pressed grows its indicator from its middle
// and the one left fades out; nothing slides between them.
func TestPhoneTabSwitch(t *testing.T) {
	u, tt := phoneFixture(t)
	tt.ClickAt(ui.Point{X: 147, Y: 740})
	for i := 0; i < 16; i++ {
		tt.Frame()
		if i%2 == 0 {
			shot(t, tt, fmt.Sprintf("phone-tab-%02d", i))
		}
		tt.Advance(16 * time.Millisecond)
	}
	if u.page.Peek() != "activity" {
		t.Fatalf("activity tab press went to %q", u.page.Peek())
	}
	tt.ClickAt(ui.Point{X: 55, Y: 740})
	phoneSettle(tt)
	if u.page.Peek() != "home" {
		t.Fatalf("home tab press went to %q", u.page.Peek())
	}
	noUntracked(t, tt)
}

// TestPhoneHeroGroup: in the global mode the controls show and change
// 其他流量's exit, whatever group was chosen, and can't be pointed at
// another; in the rule mode a group other than 其他流量 is named on the
// button; in the direct mode there is no node to change. The takeover's
// switch is on the first screen.
func TestPhoneHeroGroup(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings.HeroRoute = "ai" })
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	phoneSettle(tt)
	shot(t, tt, "phone-hero-rule-ai")
	if !tt.HasText("换「AI 服务」") {
		t.Errorf("rule mode, AI shown: the button doesn't name it: %q", tt.Texts())
	}
	if u.phoneHeroRoute() != "ai" || !u.phoneHeroPicks() {
		t.Errorf("rule mode: shows %q, picks %v", u.phoneHeroRoute(), u.phoneHeroPicks())
	}
	// The switches are the controls', on the first screen, over the tabs.
	for _, w := range []string{"接管", "TUN"} {
		if r, ok := tt.Find(w); !ok || r.Y < 400 || r.Y+r.H > 800-16-phoneTabBarH {
			t.Errorf("%s isn't in the controls on the first screen: %v %v", w, r, ok)
		}
	}

	u.editSnap(func(s *Snapshot) { s.Mode = "global" })
	phoneSettle(tt)
	shot(t, tt, "phone-hero-global")
	if u.phoneHeroRoute() != routes.Default {
		t.Errorf("global shows %q", u.phoneHeroRoute())
	}
	// 换节点 is a button under the exit that names the group in words.
	if !tt.HasText("全局模式 · 所有流量走这里") || hasTextPart(tt, "换「AI 服务」") || !tt.HasText("换「其他流量」的节点") {
		t.Errorf("global mode: %q", tt.Texts())
	}
	// The name keeps the line; the button, wider than an icon for its
	// words, is under it (its touch reaches over the gap above).
	if name, ok := tt.Find("香港 03 IPLC"); ok {
		if b, _ := tt.Find("换「其他流量」的节点"); b.W <= phoneTap || b.Y+b.H/2 < name.Y+name.H || name.W < 150 {
			t.Errorf("the exit's name %v, its button %v", name, b)
		}
	}
	u.phone.heroPick.Set(true)
	phoneSettle(tt)
	if u.phone.heroPick.Peek() {
		t.Errorf("global mode: the group sheet opened")
	}

	u.editSnap(func(s *Snapshot) { s.Mode = "direct" })
	phoneSettle(tt)
	shot(t, tt, "phone-hero-direct")
	if hasTextPart(tt, "的节点") || !tt.HasText("直连模式 · 所有流量不经过节点") {
		t.Errorf("direct mode still offers a node change")
	}
	noUntracked(t, tt)
}

// TestPhoneExitNamePicksNode: a press on the exit's name opens its group's
// nodes, as 换节点 does, and back puts the home back; in the direct mode,
// with no node to change, it doesn't.
func TestPhoneExitNamePicksNode(t *testing.T) {
	u, tt := phoneFixture(t)
	h := u.phoneHeroNow()
	at, ok := tt.Find(h.headline)
	if !ok {
		t.Fatalf("no exit name %q: %q", h.headline, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: at.X + at.W/2, Y: at.Y + at.H/2})
	phoneSettle(tt)
	if u.home.x.Peek() != "routes" || u.home.sub.Peek() != h.rid || u.cellTab().Peek() != "" {
		t.Fatalf("the name opened x %q sub %q tab %q, not %s's nodes", u.home.x.Peek(), u.home.sub.Peek(), u.cellTab().Peek(), h.rid)
	}
	u.phoneEscape()
	phoneSettle(tt)
	if u.home.x.Peek() != "" {
		t.Errorf("back left the cell %q open", u.home.x.Peek())
	}

	// The name reads 直接连接 there, as a group on the board does: press
	// where it starts.
	u.editSnap(func(s *Snapshot) { s.Mode = "direct" })
	phoneSettle(tt)
	tt.ClickAt(ui.Point{X: at.X + 8, Y: at.Y + at.H/2})
	phoneSettle(tt)
	if u.home.x.Peek() == "routes" {
		t.Errorf("direct mode: the name opened the nodes")
	}
}

// TestPhoneExitIP: the exit's address is on the phone's controls under its
// delay, whole and clear of 换节点 on a narrow phone, and nothing under it
// moves when it comes, at either text size. It isn't there when it isn't
// known, no node is used, or nothing is taken over.
func TestPhoneExitIP(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	const ip = "203.198.117.245"
	fixture := func(ip string, w float32, large bool) (*UI, *ui.Tester) {
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) {
			s.Settings.LargeText = large
			s.Nodes = slices.Clone(s.Nodes)
			for i := range s.Nodes {
				s.Nodes[i].Where.IP = ip
			}
		})
		tt := ui.NewTester(u.view, w, 800)
		tt.SetInsets(32, 0, 16, 0)
		phoneSettle(tt)
		return u, tt
	}
	// moved is the page with the address, after checking that the mode,
	// under it, is where it is without it.
	moved := func(l string, w float32, large bool) (*UI, *ui.Tester) {
		t.Helper()
		_, without := fixture("", w, large)
		if without.HasText(ip) {
			t.Fatalf("%s: an unknown address is shown", l)
		}
		u, tt := fixture(ip, w, large)
		mode := i18n.T("规则模式", "Rule")
		was, ok1 := without.Find(mode)
		if is, ok2 := tt.Find(mode); !ok1 || !ok2 || max(is.Y-was.Y, was.Y-is.Y) > .5 {
			t.Errorf("%s, large text %v: the mode moved from %v to %v as the address came", l, large, was, is)
		}
		return u, tt
	}
	for _, l := range i18n.Languages {
		i18n.Set(l)
		// Japanese's 换节点 is the longest: beside it the address is whole
		// from 390 on in Linux's and Windows' face, whose digits are wider.
		for _, w := range []float32{360, 390} {
			u, tt := moved(l, w, false)
			if w == 360 {
				shot(t, tt, "phone-exit-ip-"+l)
			}
			at, ok := tt.Find(ip)
			if !ok {
				t.Fatalf("%s at %.0f: no exit address: %q", l, w, tt.Texts())
			}
			need := ui.ShapeText(ip, style.Of(style.Font(sans), style.FontSize(phoneTextLabel), style.FontFeatures("tnum")), 0).Width
			if at.W < need && (l != "ja" || w > 360) {
				t.Errorf("%s at %.0f: the address, %.1f wide, is cut to %.1f", l, w, need, at.W)
			}
			_, _, name := u.phoneSwap(u.phoneHeroRoute())
			if b, ok := tt.Find(fmt.Sprintf(i18n.T("换「%s」的节点", "Change %s's node"), name)); !ok || at.X+at.W > b.X {
				t.Errorf("%s at %.0f: the address %v runs into the button %v", l, w, at, b)
			}
			noUntracked(t, tt)
		}
	}

	i18n.Set("zh")
	moved("zh", 360, true)
	u, tt := fixture(ip, 360, false)
	u.editSnap(func(s *Snapshot) { s.Takeover.On = false })
	phoneSettle(tt)
	if tt.HasText(ip) {
		t.Errorf("not taken over: the exit's address reads as the phone's own")
	}
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.Mode = true, "direct" })
	phoneSettle(tt)
	if tt.HasText(ip) {
		t.Errorf("direct mode shows a node's address")
	}

	// A long group's 换节点 leaves less than the delay takes, in Japanese:
	// the delay keeps its own, clear of the button.
	i18n.Set("ja")
	const long = "香港节点自动选择组"
	u, tt = fixture(ip, 360, false)
	rid := u.phoneHeroRoute()
	ex, _ := u.phoneExit(rid)
	u.editSnap(func(s *Snapshot) {
		s.Routes, s.Nodes = slices.Clone(s.Routes), slices.Clone(s.Nodes)
		for i := range s.Routes {
			if s.Routes[i].ID == rid {
				s.Routes[i].Name = long
			}
		}
		for i := range s.Nodes {
			if s.Nodes[i].Name == ex.Name {
				s.Nodes[i].Delay, s.Nodes[i].Tested = 0, true
			}
		}
	})
	phoneSettle(tt)
	failed := fmtDelay(NodeView{Tested: true})
	d, ok1 := tt.Find(failed)
	b, ok2 := tt.Find(fmt.Sprintf(i18n.T("换「%s」的节点", "Change %s's node"), long))
	// The word's box is its column's: its own width says where it ends.
	need := ui.ShapeText(failed, style.Of(style.Font(sans), style.FontSize(14), style.FontWeight(600)), 0).Width
	if !ok1 || !ok2 || d.Y < b.Y || d.Y > b.Y+b.H || d.X+need > b.X+.5 {
		t.Errorf("a long group's button %v is over the failed delay %v, %.1f wide", b, d, need)
	}
}

// TestPhoneStateBar: the top of the home, in each state, with no switch;
// a press on the state opens the controls' cell.
func TestPhoneStateBar(t *testing.T) {
	u, tt := phoneFixture(t)
	shot(t, tt, "phone-state-on")
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State, s.Issue, s.More = false, StateOff, nil, nil })
	phoneSettle(tt)
	shot(t, tt, "phone-state-off")
	if !tt.HasText("未接管") || !tt.HasText("没设代理的应用直接上网") {
		t.Errorf("off: %q", tt.Texts())
	}
	// Turned on: the settings say on while the switch applies.
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.Pending = true, append(s.Pending, "takeover") })
	phoneSettle(tt)
	shot(t, tt, "phone-state-starting")
	if !tt.HasText("正在开启") {
		t.Errorf("starting: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) {
		s.Pending = nil
		s.Takeover.On, s.State = true, StateError
		s.Issue = &Issue{Level: "error", Text: "内核没有启动", Short: "内核出错"}
	})
	phoneSettle(tt)
	shot(t, tt, "phone-state-error")
	if !tt.HasText("异常") || !tt.HasText("内核没有启动") {
		t.Errorf("error: %q", tt.Texts())
	}
	// The issue is a chip in the controls; a press lists what is wrong.
	r, ok := tt.Find("内核没有启动")
	if !ok {
		t.Fatal("no issue chip")
	}
	if top := 800 - 16 - phoneTabBarH - phoneHeroHeight(); r.Y < top {
		t.Errorf("the issue chip is at %v, above the controls (%v)", r.Y, top)
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	phoneSettle(tt)
	if !u.stateOpen.Peek() {
		t.Error("a press on the issue chip didn't open the state")
	}
	noUntracked(t, tt)
}

// TestPhoneGroupPage: the group pushed from the settings' list is the
// settings' detail of it, its policy and its rules, titled by its name.
func TestPhoneGroupPage(t *testing.T) {
	u, tt := phoneFixture(t)
	u.page.Set("settings")
	u.routesPhoneOpen("ai")
	phoneSettle(tt)
	shot(t, tt, "phone-group-ai")
	if !ui.Untrack(u.phoneRouter().CanGoBack) {
		t.Fatal("from the settings, the group wasn't pushed")
	}
	for _, s := range []string{"AI 服务", "规则"} {
		if !tt.HasText(s) {
			t.Errorf("the group's page lacks %q: %q", s, tt.Texts())
		}
	}
	if u.home.sub.Peek() != "ai" {
		t.Errorf("the group opened is %q", u.home.sub.Peek())
	}
	noUntracked(t, tt)
}

// TestPhoneCellsInPlace: nothing in an open cell pushes a page. 换节点 opens
// 路由组 on its group; a group chosen in the list shows under a strip of
// the groups, where another is chosen in place and 全部 brings the list
// back; back folds the cell. An app's or an event's row opens in its place.
func TestPhoneCellsInPlace(t *testing.T) {
	u, tt := phoneFixture(t)
	pushed := func() bool { return ui.Untrack(u.phoneRouter().CanGoBack) }

	// 换节点 on the board.
	u.editSnap(func(s *Snapshot) { s.Mode = "rule" })
	u.phoneOpenCell("routes", "ai")
	phoneSettle(tt)
	shot(t, tt, "phone-routes-ai")
	if pushed() || u.home.x.Peek() != "routes" || u.home.sub.Peek() != "ai" {
		t.Fatalf("pushed %v x %q sub %q", pushed(), u.home.x.Peek(), u.home.sub.Peek())
	}
	for _, s := range []string{"全部", "AI 服务", "流媒体", "规则"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in the group's place: %q", s, tt.Texts())
		}
	}
	// Another group from the strip, in place.
	if err := tt.Click("流媒体"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(160 * time.Millisecond)
	tt.Frame()
	shot(t, tt, "phone-routes-swap-mid")
	phoneSettle(tt)
	if u.home.sub.Peek() == "ai" || pushed() {
		t.Errorf("the chip didn't show its group in place: sub %q", u.home.sub.Peek())
	}
	// 全部: the list again, going down from the strip.
	if err := tt.Click("全部"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	shot(t, tt, "phone-routes-list-mid")
	phoneSettle(tt)
	shot(t, tt, "phone-routes-list")
	if u.home.sub.Peek() != "" || !tt.HasText("按顺序匹配") {
		t.Errorf("全部 left sub %q", u.home.sub.Peek())
	}
	// A group from the list: in place too.
	if err := tt.Click("AI 服务"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	shot(t, tt, "phone-routes-group-mid")
	phoneSettle(tt)
	if u.home.sub.Peek() != "ai" || pushed() {
		t.Errorf("a group of the list: sub %q pushed %v", u.home.sub.Peek(), pushed())
	}
	if !u.phoneTakesBack() {
		t.Error("back has nothing to do")
	}
	// Back goes to the list it came from, then folds the cell.
	if err := tt.Click("返回分组列表"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if u.home.x.Peek() != "routes" || u.home.sub.Peek() != "" || !tt.HasText("按顺序匹配") {
		t.Errorf("back from a group of the list: x %q sub %q", u.home.x.Peek(), u.home.sub.Peek())
	}
	u.phoneEscape()
	phoneSettle(tt)
	if u.home.x.Peek() != "" {
		t.Errorf("back left %q open", u.home.x.Peek())
	}
	// From 换节点, back goes to the controls at once.
	u.phoneOpenCell("routes", "ai")
	phoneSettle(tt)
	if !tt.HasText("返回主控") {
		t.Errorf("换节点's group has no back to the controls: %q", tt.Texts())
	}
	u.phoneEscape()
	phoneSettle(tt)
	if u.home.x.Peek() != "" {
		t.Errorf("back from 换节点's group left %q open", u.home.x.Peek())
	}

	// 谁在用: an app's row opens in place.
	app := u.tick.Peek().Apps[0]
	u.phoneExpand("apps")
	phoneSettle(tt)
	if err := tt.Click(app.App); err != nil {
		t.Fatalf("no %q in 谁在用: %q", app.App, tt.Texts())
	}
	phoneSettle(tt)
	shot(t, tt, "phone-apps-row")
	if u.phone.row.Peek() != "app:"+app.App || u.page.Peek() != "home" || pushed() || !tt.HasText("最忙的去处") {
		t.Errorf("app row: %q page %q", u.phone.row.Peek(), u.page.Peek())
	}
	u.phoneFold()
	phoneSettle(tt)

	// 刚刚: an event's row, and its group opening 路由组 on it.
	evs := ui.Untrack(u.events)
	u.phoneExpand("events")
	phoneSettle(tt)
	if err := tt.Click(evs[0].Text); err != nil {
		t.Fatalf("no %q in 刚刚: %q", evs[0].Text, tt.Texts())
	}
	phoneSettle(tt)
	shot(t, tt, "phone-events-row")
	if !tt.HasText("结果") || pushed() {
		t.Errorf("event row not open: %q", u.phone.row.Peek())
	}
	if rv := u.snap.Peek().route(evs[0].Route); rv.ID != "" {
		// The row's, not the cell's behind it.
		var g ui.Rect
		for _, a := range tt.AccessAll() {
			if strings.HasPrefix(a.Name, "路由组 ") && a.Bounds.Y > g.Y {
				g = a.Bounds
			}
		}
		if g.H == 0 {
			t.Fatal("no group in the event's row")
		}
		tt.ClickAt(ui.Point{X: g.X + 100, Y: g.Y + g.H/2})
		phoneSettle(tt)
		if u.home.x.Peek() != "routes" || u.home.sub.Peek() != rv.ID {
			t.Errorf("the event's group: x %q sub %q", u.home.x.Peek(), u.home.sub.Peek())
		}
	}
	noUntracked(t, tt)
}

// TestPhoneMapGrows: the map opens on a phone as on the desktop: its pane
// grows from the board's height to the page's, through the heights between,
// and 明细 fades in after it; folded, it shrinks back the same way.
func TestPhoneMapGrows(t *testing.T) {
	u, tt := phoneFixture(t)
	from := u.hero.ana.paneH
	if from <= 0 {
		t.Fatalf("no map pane on the board: %v", from)
	}
	u.phoneExpand("map")
	var hs []float32
	for i := range 30 {
		tt.Frame()
		hs = append(hs, u.hero.ana.paneH)
		if i == 4 || i == 10 {
			shot(t, tt, fmt.Sprintf("phone-map-grow-%02d", i))
		}
		tt.Advance(16 * time.Millisecond)
	}
	to := hs[len(hs)-1]
	if to <= from {
		t.Fatalf("pane didn't grow: %v → %v", from, to)
	}
	between := 0
	for _, h := range hs {
		if h > from+2 && h < to-2 {
			between++
		}
	}
	if between < 3 {
		t.Fatalf("pane jumped rather than grew: %v", hs)
	}
	shot(t, tt, "phone-map-open")
	// Back folds it: it shrinks from the page's height.
	u.phoneFold()
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if h := u.hero.ana.paneH; h < from+20 {
		t.Fatalf("folding, the pane is %v at once (board %v, page %v)", h, from, to)
	}
	phoneSettle(tt)
}

// TestPhoneModeOneTap: the three modes sit directly on the phone home screen;
// tapping any mode switches App's mode in one tap without opening a sheet or
// expanding a cell, highlights the chosen segment, and keeps the global/direct
// hints intact.
func TestPhoneModeOneTap(t *testing.T) {
	a, _, _ := takeoverApp(t)
	if _, err := a.settings.Update(func(s *settings.Settings) { s.Mode = "rule" }); err != nil {
		t.Fatal(err)
	}
	u := fixtureUI()
	u.app = a
	u.editSnap(func(s *Snapshot) { s.Mode = "rule" })
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	phoneSettle(tt)
	defer tt.Close()

	// All three modes must be directly tappable at the first level.
	for _, m := range []string{"rule", "global", "direct"} {
		r, ok := tt.Find(panelModeName(m))
		if !ok {
			t.Fatalf("missing one-tap mode button %q on phone home: %q", panelModeName(m), tt.Texts())
		}
		if r.H < ctlTouch-0.5 {
			t.Errorf("mode %q height %.1f < %d", m, r.H, ctlTouch)
		}
	}
	if !tt.Checked(panelModeName("rule")) || tt.Checked(panelModeName("global")) || tt.Checked(panelModeName("direct")) {
		t.Fatalf("initial checked state wrong: rule=%v global=%v direct=%v",
			tt.Checked(panelModeName("rule")), tt.Checked(panelModeName("global")), tt.Checked(panelModeName("direct")))
	}

	waitMode := func(want string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if a.settings.Get().Mode == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("mode in app settings = %q, want %q", a.settings.Get().Mode, want)
	}

	// Tap Global -> switches immediately, no sheet or expanded cell, global hint shown.
	if err := tt.Click(panelModeName("global")); err != nil {
		t.Fatalf("click global: %v", err)
	}
	waitMode("global")
	phoneSettle(tt)
	if u.home.x.Peek() != "" || ui.Untrack(u.phoneRouter().CanGoBack) {
		t.Fatalf("tapping global opened cell=%q back=%v", u.home.x.Peek(), ui.Untrack(u.phoneRouter().CanGoBack))
	}
	if tt.HasText(u.modeNoteNow("direct")) {
		t.Fatalf("tapping global opened mode sheet: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.Mode = a.settings.Get().Mode })
	phoneSettle(tt)
	shot(t, tt, "phone-mode-onetap-global")
	if !tt.Checked(panelModeName("global")) || tt.Checked(panelModeName("rule")) {
		t.Errorf("after global tap: global=%v rule=%v", tt.Checked(panelModeName("global")), tt.Checked(panelModeName("rule")))
	}
	if !tt.HasText("全局模式 · 所有流量走这里") {
		t.Errorf("global hint missing: %q", tt.Texts())
	}

	// Tap Direct -> switches immediately, no sheet or expanded cell, direct hint shown.
	if err := tt.Click(panelModeName("direct")); err != nil {
		t.Fatalf("click direct: %v", err)
	}
	waitMode("direct")
	phoneSettle(tt)
	if u.home.x.Peek() != "" || ui.Untrack(u.phoneRouter().CanGoBack) {
		t.Fatalf("tapping direct opened cell=%q back=%v", u.home.x.Peek(), ui.Untrack(u.phoneRouter().CanGoBack))
	}
	u.editSnap(func(s *Snapshot) { s.Mode = a.settings.Get().Mode })
	phoneSettle(tt)
	shot(t, tt, "phone-mode-onetap-direct")
	if !tt.Checked(panelModeName("direct")) || tt.Checked(panelModeName("global")) {
		t.Errorf("after direct tap: direct=%v global=%v", tt.Checked(panelModeName("direct")), tt.Checked(panelModeName("global")))
	}
	if !tt.HasText("直连模式 · 所有流量不经过节点") || hasTextPart(tt, "的节点") {
		t.Errorf("direct hint or node swap wrong: %q", tt.Texts())
	}

	// Tap Rule -> back to rule mode in one tap.
	if err := tt.Click(panelModeName("rule")); err != nil {
		t.Fatalf("click rule: %v", err)
	}
	waitMode("rule")
	phoneSettle(tt)
	u.editSnap(func(s *Snapshot) { s.Mode = a.settings.Get().Mode })
	phoneSettle(tt)
	shot(t, tt, "phone-mode-onetap-rule")
	if !tt.Checked(panelModeName("rule")) || u.home.x.Peek() != "" {
		t.Errorf("after rule tap: checked=%v cell=%q", tt.Checked(panelModeName("rule")), u.home.x.Peek())
	}
	// Tapping the already active mode does not open any sheet or cell.
	if err := tt.Click(panelModeName("rule")); err != nil {
		t.Fatalf("click active rule: %v", err)
	}
	phoneSettle(tt)
	if a.settings.Get().Mode != "rule" || u.home.x.Peek() != "" {
		t.Errorf("re-tapping active mode changed state: mode=%q cell=%q", a.settings.Get().Mode, u.home.x.Peek())
	}
	noUntracked(t, tt)
}

// TestPhoneModeNarrowAndLang: at 360dp and 390dp across all languages (including
// Japanese) and dark/console skins, all three one-tap mode segments sit on one
// row with 44dp touch targets, single-line text, no clipping, and no overlap.
func TestPhoneModeNarrowAndLang(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	check := func(t *testing.T, lang string, w float32, skinID string, dark bool) {
		t.Helper()
		i18n.Set(lang)
		u := fixtureUI()
		if skinID != "" {
			u, dark = skinned(u, skinID)
		}
		u.editSnap(func(s *Snapshot) { s.Mode = "rule" })
		tt := ui.NewTesterWith(u.view, w, 800, ui.TesterOptions{Dark: dark})
		defer tt.Close()
		tt.SetInsets(32, 0, 16, 0)
		phoneSettle(tt)

		skinKey := settings.Defaults.Skin
		if skinID != "" {
			skinKey = skinID
		}
		p := palOf(skinKey, dark)
		segW := (w - 2*phoneX - 2*ctlSegPad) / 3
		fit := phoneModeFit(p, segW)

		var btns [3]ui.Rect
		for i, m := range phoneModeIDs {
			name := panelModeName(m)
			r, ok := tt.Find(name)
			if !ok {
				t.Fatalf("lang=%s w=%.0f skin=%s: missing mode button %q: %q", lang, w, skinID, name, tt.Texts())
			}
			btns[i] = r
			if r.H < ctlTouch-0.5 {
				t.Errorf("lang=%s w=%.0f skin=%s mode=%s: height %.1f < %d", lang, w, skinID, m, r.H, ctlTouch)
			}
			if r.X < -0.5 || r.X+r.W > w+0.5 {
				t.Errorf("lang=%s w=%.0f skin=%s mode=%s: out of bounds %v", lang, w, skinID, m, r)
			}
			label := fit.labels[i]
			if !tt.HasText(label) {
				t.Errorf("lang=%s w=%.0f skin=%s mode=%s: missing visible label %q in %q", lang, w, skinID, m, label, tt.Texts())
			}
			face := []style.Attr{style.FontSize(fit.fontSize), style.FontWeight(600)}
			if f := p.labelFace(); f != "" {
				face = append(face, style.Font(f))
			}
			if p.caps {
				face = append(face, style.LetterSpacing(.6))
			}
			textW := ui.ShapeText(p.cap(label), style.Of(face...), 0).Width
			usedW := textW + 8 // horizontal padding inside the segment row
			if fit.showIcon {
				usedW += 16 // 12dp icon + 4dp gap
			}
			if usedW > r.W+0.5 {
				t.Errorf("lang=%s w=%.0f skin=%s mode=%s: content %.1f > button width %.1f (label=%q size=%.0f icon=%v)",
					lang, w, skinID, m, usedW, r.W, label, fit.fontSize, fit.showIcon)
			}
		}
		for i := 1; i < 3; i++ {
			if d := btns[i].Y - btns[0].Y; d > 1 || d < -1 {
				t.Errorf("lang=%s w=%.0f skin=%s: buttons not on one row: %v", lang, w, skinID, btns)
			}
			if btns[i-1].X+btns[i-1].W > btns[i].X+1 {
				t.Errorf("lang=%s w=%.0f skin=%s: segments overlap: %v", lang, w, skinID, btns)
			}
		}
		// Global and direct hints stay visible at narrow widths too.
		for _, mode := range []string{"global", "direct"} {
			u.editSnap(func(s *Snapshot) { s.Mode = mode })
			phoneSettle(tt)
			if !tt.Checked(panelModeName(mode)) {
				t.Errorf("lang=%s w=%.0f skin=%s: mode=%s not checked", lang, w, skinID, mode)
			}
			if !tt.HasText(u.phoneHeroLabel()) {
				t.Errorf("lang=%s w=%.0f skin=%s: mode=%s missing hero hint %q", lang, w, skinID, mode, u.phoneHeroLabel())
			}
		}
		if w == 360 {
			u.editSnap(func(s *Snapshot) { s.Mode = "rule" })
			phoneSettle(tt)
			tag := lang
			if skinID != "" {
				tag += "-" + skinID
			} else if dark {
				tag += "-dark"
			}
			shot(t, tt, "phone-mode-360-"+tag)
		}
		noUntracked(t, tt)
	}
	for _, lang := range i18n.Languages {
		for _, w := range []float32{360, 390} {
			t.Run(fmt.Sprintf("%s-%.0f", lang, w), func(t *testing.T) {
				check(t, lang, w, "", false)
			})
		}
	}
	t.Run("ja-360-dark", func(t *testing.T) { check(t, "ja", 360, "", true) })
	t.Run("ja-360-machine", func(t *testing.T) { check(t, "ja", 360, "machine", true) })
}
