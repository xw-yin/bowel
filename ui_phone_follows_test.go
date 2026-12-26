package main

// What a phone's and a TV's views show must follow the data after they are
// made (ui_follows_test.go says why): each test here changes what the app
// knows once the view is there, and looks at what is drawn.

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/sysproxy"
)

// takeoverApp is an app in a directory of its own that takes over by TUN
// alone, as a phone's does, and touches nothing of the system. Its core's
// check of a config waits: each one sends on checking, and goes on once
// something is sent on release.
func takeoverApp(t *testing.T) (a *App, checking, release chan struct{}) {
	t.Helper()
	savedProxy, savedNone, savedDNS := osProxy, noSystemProxy, osDNS
	osProxy.enable = func(string, int, []string) error { return nil }
	osProxy.disable = func() error { return nil }
	osProxy.snapshot = func() (sysproxy.Saved, error) { return sysproxy.Saved{}, nil }
	osProxy.restore = func(context.Context, sysproxy.Saved) error { return nil }
	noSystemProxy, osDNS.supported = true, false
	dir, err := os.MkdirTemp("", "mh")
	if err != nil {
		t.Fatal(err)
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() {
		mygo.App.SetPath(mygo.PathUserData, "")
		os.RemoveAll(dir)
		osProxy, noSystemProxy, osDNS = savedProxy, savedNone, savedDNS
	})
	a, err = newApp()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.settings.Update(func(s *settings.Settings) { s.Tun, s.SystemProxy, s.Paused = true, false, false }); err != nil {
		t.Fatal(err)
	}
	checking, release = make(chan struct{}), make(chan struct{})
	a.core.Tester = func(string) error {
		checking <- struct{}{}
		<-release
		return nil
	}
	a.core.Spawn = func(string) (core.Process, error) { return nil, errors.New("no core in this test") }
	return a, checking, release
}

// TestPhoneSaysWhichWayTakeoverTurns: while the app turns takeover off the
// phone's state says it is stopping, and while it turns it on, starting.
// What is drawn is drawn from the snapshot the app makes in the middle of
// each, where the settings already say where the switch is going.
func TestPhoneSaysWhichWayTakeoverTurns(t *testing.T) {
	a, checking, release := takeoverApp(t)
	u, tt := phoneFixture(t)
	defer tt.Close()
	for _, c := range []struct {
		on        bool
		want, not string
	}{
		{false, "正在关闭", "正在开启"},
		{true, "正在开启", "正在关闭"},
	} {
		done := make(chan struct{})
		go func() {
			_ = a.setTakeover(c.on) // it ends without a core, which this test has none of
			close(done)
		}()
		select {
		case <-checking:
		case <-time.After(10 * time.Second):
			t.Fatalf("takeover %v: the app never came to check its config", c.on)
		}
		s := a.snapshot()
		release <- struct{}{}
		<-done
		if s.Takeover.On != c.on || !slices.Contains(s.Pending, "takeover") {
			t.Fatalf("takeover %v: in the middle the app says on %v, pending %q", c.on, s.Takeover.On, s.Pending)
		}
		u.editSnap(func(x *Snapshot) { x.Takeover.On, x.Pending, x.Core = s.Takeover.On, s.Pending, s.Core })
		phoneSettle(tt)
		if !tt.HasText(c.want) || tt.HasText(c.not) {
			t.Errorf("while takeover turns %v the phone says %q", c.on, tt.Texts())
		}
		if tt.Checked("接管") != c.on {
			t.Errorf("while takeover turns %v the switch shows %v", c.on, !c.on)
		}
	}
	noUntracked(t, tt)
}

// TestTVSaysWhichWayTakeoverTurns: the line over a TV's exit says it is
// taking over while takeover turns on, and not while it turns off.
func TestTVSaysWhichWayTakeoverTurns(t *testing.T) {
	asTV(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 540)
	defer tt.Close()
	tvSettle(tt)
	for _, c := range []struct {
		on        bool
		want, not string
	}{
		{false, "正在关闭", "正在接管…"},
		{true, "正在接管…", "正在关闭"},
	} {
		u.editSnap(func(s *Snapshot) { s.Takeover.On, s.Pending = c.on, []string{"takeover"} })
		tvSettle(tt)
		if !tt.HasText(c.want) || tt.HasText(c.not) {
			t.Errorf("while takeover turns %v the TV says %q", c.on, tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// TestHeroSaysWhichWayTakeoverTurns: the desktop's line under the hero
// says it is taking over while takeover turns on, and not while it turns
// off, as the phone's and the TV's do.
func TestHeroSaysWhichWayTakeoverTurns(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	defer tt.Close()
	tt.Frame()
	tt.Advance(2 * time.Second)
	for _, c := range []struct {
		on        bool
		want, not string
	}{
		{false, "正在关闭…", "正在接管…"},
		{true, "正在接管…", "正在关闭…"},
	} {
		u.editSnap(func(s *Snapshot) { s.Takeover.On, s.Pending = c.on, []string{"takeover"} })
		tt.Advance(time.Second)
		if !tt.HasText(c.want) || tt.HasText(c.not) {
			t.Errorf("while takeover turns %v the hero says %q", c.on, tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// TestTVGroupsFollowTheCore: a TV's exit and its groups' cards, drawn
// before the core has said which node its groups are on, say the nodes
// once it does, with nothing else happening.
func TestTVGroupsFollowTheCore(t *testing.T) {
	asTV(t)
	u := fixtureUI()
	known := u.snap.Peek()
	u.editSnap(func(s *Snapshot) {
		s.Exit = nil
		s.Routes = append([]RouteView(nil), s.Routes...)
		for i := range s.Routes {
			s.Routes[i].Node = ""
		}
	})
	tt := ui.NewTester(u.view, 960, 540)
	defer tt.Close()
	tvSettle(tt)
	if hasTextPart(tt, "香港 03 IPLC") {
		t.Fatalf("an exit before the core said it: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.Exit, s.Routes = known.Exit, known.Routes })
	tvSettle(tt)
	for _, r := range known.Routes {
		if r.Node == "" || r.Direct || r.Reject {
			continue
		}
		n, _ := u.node(r.Node)
		if !hasTextPart(tt, r.Name+" · ") || !hasTextPart(tt, n.Display) {
			t.Errorf("group %s on %s: not on its card in %q", r.Name, n.Display, tt.Texts())
		}
	}
	if !hasTextPart(tt, "香港 03 IPLC") || hasTextPart(tt, "没有可用节点") {
		t.Errorf("the core said its nodes, and the TV says %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestPhoneProviderMovesFollowTheOrder: a source's 更多 offers 上移 and
// 下移 by where it is in the list now: moved from elsewhere while its page
// is open, 上移 is no longer off, and 下移 moves it on down, not back.
func TestPhoneProviderMovesFollowTheOrder(t *testing.T) {
	clear(phoneSheets)
	u := providersUIFixture(t)
	tt := ui.NewTester(u.view, phoneW, phoneH)
	defer tt.Close()
	phoneSettle(tt)
	order := func() []string {
		var ids []string
		for _, pv := range u.snap.Peek().Providers {
			ids = append(ids, pv.ID)
		}
		return ids
	}
	first := order()
	if err := tt.Click(u.snap.Peek().Providers[0].Name); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	u.moveProvider(first[0], first[1]) // as another device's order comes in
	phoneSettle(tt)
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if a, ok := tt.AccessNamed("上移"); !ok || a.Disabled {
		t.Errorf("second in the list, its 上移 is off: %+v", a)
	}
	if err := tt.Click("下移"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if got := order(); slices.Index(got, first[0]) != 2 {
		t.Errorf("下移 from second: %v → %v", first, got)
	}
	noUntracked(t, tt)
}

// The line under the settings tab's VPN switch says what the switch does:
// it was read once, and went on saying 已关闭 beside a switch turned on.
func TestPhoneTakeoverRowSaysItsState(t *testing.T) {
	u := fixtureUI()
	u.page.Set("settings")
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.Settings.Tun = false, true }) // TUN's own row then says 接管时使用
	tt := ui.NewTester(u.view, phoneW, phoneH)
	defer tt.Close()
	tt.Advance(time.Second)
	row, ok := tt.AccessNamed("接管流量")
	if !ok {
		t.Fatalf("no takeover switch: %q", tt.Texts())
	}
	if row.Checked || !tt.HasText("已关闭") {
		t.Fatalf("off: checked %v, %q", row.Checked, tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.Takeover.On = true })
	tt.Frame()
	tt.Advance(time.Second)
	if row, _ := tt.AccessNamed("接管流量"); !row.Checked {
		t.Errorf("the switch did not turn on")
	}
	if tt.HasText("已关闭") || !tt.HasText("生效中") {
		t.Errorf("the line under a switch turned on: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// 测速's sheet on a phone lists what the groups test on as it opens: it
// kept the groups there were when the provider's page was made.
func TestPhoneProviderTestTargetsAreNow(t *testing.T) {
	clear(phoneSheets)
	defer clear(phoneSheets) // the sheet it leaves open is kept by name
	u := providersUIFixture(t)
	tt := ui.NewTester(u.view, phoneW, phoneH)
	defer tt.Close()
	phoneSettle(tt)
	if err := tt.Click(u.snap.Peek().Providers[0].Name); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	var rid string
	for _, tg := range ui.Untrack(u.provTargets) {
		if tg.route != routes.Default {
			rid = tg.route
			break
		}
	}
	if rid == "" {
		t.Fatal("the fixture has no group with a target of its own")
	}
	u.editSnap(func(s *Snapshot) {
		for i := range s.Routes {
			if s.Routes[i].ID == rid {
				s.Routes[i].Name = "改过名的组"
			}
		}
	})
	phoneSettle(tt)
	if err := tt.Click("测速"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if !tt.HasText("改过名的组可用性") {
		t.Errorf("the sheet lists the groups of before: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// How long ago a source was updated goes on counting on a phone's page of
// it, as on the desktop (TestAgoFollowsTheClock).
func TestPhoneProviderAgoFollowsTheClock(t *testing.T) {
	defer func(now func() time.Time) { uiNow = now }(uiNow)
	clear(phoneSheets)
	u := providersUIFixture(t)
	tt := ui.NewTester(u.view, phoneW, phoneH)
	defer tt.Close()
	phoneSettle(tt)
	if err := tt.Click(u.snap.Peek().Providers[0].Name); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if !hasPart(tt, "更新于 10 分钟前") {
		t.Fatalf("no 更新于 10 分钟前 in %q", tt.Texts())
	}
	later := uiNow().Add(5 * time.Minute)
	uiNow = func() time.Time { return later }
	tt.Advance(time.Minute)
	if hasPart(tt, "更新于 10 分钟前") || !hasPart(tt, "更新于 15 分钟前") {
		t.Errorf("five minutes on: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// The same on a TV's 管理提供商.
func TestTVProviderAgoFollowsTheClock(t *testing.T) {
	defer func(now func() time.Time) { uiNow = now }(uiNow)
	asTV(t)
	u := providersUIFixture(t)
	u.page.Set("providers")
	tt := ui.NewTester(u.view, 960, 540)
	defer tt.Close()
	tt.Advance(time.Second)
	if !hasPart(tt, "10 分钟前更新") {
		t.Fatalf("no 10 分钟前更新 in %q", tt.Texts())
	}
	later := uiNow().Add(5 * time.Minute)
	uiNow = func() time.Time { return later }
	tt.Advance(time.Minute)
	if hasPart(tt, "10 分钟前更新") || !hasPart(tt, "15 分钟前更新") {
		t.Errorf("five minutes on: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// A TV's choice in settings says the value saved now: it was handed the
// one there was as the section opened, and kept that when the value came
// from elsewhere (another device's settings, a nearby offer taken).
func TestTVChoiceSaysTheValueNow(t *testing.T) {
	u, tt := tvSetFixture(t)
	defer tt.Close()
	s := u.tvs()
	s.full.Set("settings")
	s.setSec.Set("core")
	tt.Frame()
	tt.Advance(time.Second)
	was := u.shownSettings().LogLevel
	if _, ok := tt.AccessNamed("日志级别, " + was); !ok {
		t.Fatalf("no 日志级别, %s: %q", was, tt.Texts())
	}
	next := "debug"
	if was == next {
		next = "error"
	}
	u.editSnap(func(s *Snapshot) { s.Settings.LogLevel = next })
	tt.Frame()
	tt.Advance(time.Second)
	if _, ok := tt.AccessNamed("日志级别, " + next); !ok {
		t.Errorf("the log level set to %s elsewhere, the button: %q", next, tt.Texts())
	}
	noUntracked(t, tt)
}

// A group's ↑ and ↓ on a TV are named after the group as it is called
// now: they kept the name it had when its row was made.
func TestTVMovesAreNamedAfterTheGroupNow(t *testing.T) {
	u, tt := tvFullFixture(t, "home", func(u *UI) {
		u.openGroup("ai")
		u.home.x.Set("routes")
	})
	defer tt.Close()
	if _, ok := tt.AccessNamed("上移 流媒体"); !ok {
		t.Fatalf("no 上移 流媒体: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) {
		for i := range s.Routes {
			if s.Routes[i].ID == "media" {
				s.Routes[i].Name = "影音"
			}
		}
	})
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("影音") {
		t.Fatalf("the row did not take the new name: %q", tt.Texts())
	}
	if _, ok := tt.AccessNamed("上移 影音"); !ok {
		t.Errorf("renamed 影音, its ↑ is not named after it")
	}
	if _, ok := tt.AccessNamed("上移 流媒体"); ok {
		t.Errorf("renamed 影音, its ↑ still says 流媒体")
	}
	noUntracked(t, tt)
}

// An event in 刚刚 says the group it went through as that group is called
// now, on its line and in its open row: both kept the name of when the row
// was made, and an event's row is never made again.
func TestPhoneEventRowFollowsItsGroupsName(t *testing.T) {
	u, tt := phoneFixture(t)
	defer tt.Close()
	var ev Event
	for _, e := range ui.Untrack(u.events) {
		if u.snap.Peek().route(e.Route).ID != "" {
			ev = e
			break
		}
	}
	if ev.Route == "" {
		t.Fatal("the fixture has no event through a group")
	}
	u.phoneExpand("events")
	phoneSettle(tt)
	if err := tt.Click(ev.Text); err != nil {
		t.Fatalf("no %q in 刚刚: %q", ev.Text, tt.Texts())
	}
	phoneSettle(tt)
	u.editSnap(func(s *Snapshot) {
		for i := range s.Routes {
			if s.Routes[i].ID == ev.Route {
				s.Routes[i].Name = "改过名的组"
			}
		}
	})
	phoneSettle(tt)
	where := "改过名的组"
	if ev.Node != "" {
		where += " · " + ev.Node
	}
	if ev.Failed {
		where += " · 失败"
	}
	if !tt.HasText(where) {
		t.Errorf("the event's line, want %q: %q", where, tt.Texts())
	}
	if _, ok := tt.AccessNamed("路由组 改过名的组"); !ok {
		t.Errorf("the open row's 路由组 is not the group's name now: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// An event in 刚刚 whose exit isn't known says so in its open row, not that
// it went direct (#728).
func TestPhoneEventExitUnknown(t *testing.T) {
	u, tt := phoneFixture(t)
	defer tt.Close()
	tick := u.tick.Peek()
	tick.Events = []Event{{Time: time.Now(), Text: "curl → refused.example", Route: "ai", Failed: true, ExitUnknown: true}}
	u.setTick(tick)
	u.phoneExpand("events")
	phoneSettle(tt)
	if err := tt.Click("curl → refused.example"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	phoneSettle(tt)
	if !tt.HasText("未知出口") || tt.HasText("直接连接") {
		t.Errorf("the open row's exit, want 未知出口: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// A connection's sheet on a phone goes on counting how long an idle
// connection has been open, and names the device it came from as the
// device is called now: its line followed only the connection, which an
// idle one never changes, and its detail read the names once.
func TestPhoneConnSheetFollowsTheClockAndTheDevice(t *testing.T) {
	defer func(now func() time.Time) { uiNow = now }(uiNow)
	clear(phoneSheets)
	defer clear(phoneSheets)
	u := actPhoneUI(t)
	const ip = "192.168.31.101"
	start := uiNow().Add(-5 * time.Second)
	conns := slices.Clone(u.act.conns.Peek())
	at := slices.IndexFunc(conns, func(c Conn) bool { return c.ID == "c04" })
	conns[at].Source, conns[at].Start, conns[at].DownRate, conns[at].UpRate = ip, start, 0, 0
	u.act.conns.Set(conns)
	u.editSnap(func(s *Snapshot) { s.Devices = []DeviceView{{IP: ip, Name: "客厅电视", Via: "auto", Online: true}} })
	tt := ui.NewTester(u.view, 360, 780)
	defer tt.Close()
	actPhoneSettle(tt)
	u.act.open.Set("c04")
	actPhoneSettle(tt)
	if !u.act.connSheet.Peek() || !hasPart(tt, "客厅电视") {
		t.Fatalf("the sheet of c04, from 客厅电视: %q", tt.Texts())
	}
	later := start.Add(95 * time.Second)
	uiNow = func() time.Time { return later }
	u.act.conns.Set(slices.Clone(u.act.conns.Peek())) // the next fetch: the same
	tt.Advance(time.Minute)
	if want := actFmtDur(95 * time.Second); !hasPart(tt, "活跃 · "+fmtRate(0)+" · "+want) {
		t.Errorf("95 s open, the sheet's line lacks %q: %q", want, tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.Devices[0].Name = "卧室电视" })
	actPhoneSettle(tt)
	if !hasPart(tt, "卧室电视") || hasPart(tt, "客厅电视") {
		t.Errorf("the device renamed 卧室电视, the sheet: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// The provider list's top title is spaced the same on a page made with it
// and when it comes later, as a source is turned off: then it was spaced
// as a title lower down, and pushed the list 12 down.
func TestPhoneProviderTopTitleComesLaterTheSame(t *testing.T) {
	firstRowY := func(later bool) float32 {
		u := providersUIFixture(t)
		u.page.Set("providers")
		off := func(s *Snapshot) { s.Providers[1].Enabled = false }
		u.editSnap(func(s *Snapshot) {
			s.Providers = s.Providers[:2]
			s.Providers[0].Enabled, s.Providers[1].Enabled = true, true
		})
		if !later {
			u.editSnap(off)
		}
		tt := ui.NewTester(u.view, phoneW, phoneH)
		defer tt.Close()
		phoneSettle(tt)
		if later {
			if slices.Contains(tt.Texts(), "订阅") {
				t.Fatalf("two sources on, and a title: %q", tt.Texts())
			}
			u.editSnap(off)
			phoneSettle(tt)
		}
		if !slices.Contains(tt.Texts(), "订阅") || !slices.Contains(tt.Texts(), "已停用") {
			t.Fatalf("one source off, the titles: %q", tt.Texts())
		}
		r, ok := tt.Find(u.snap.Peek().Providers[0].Name)
		if !ok {
			t.Fatalf("no first source: %q", tt.Texts())
		}
		noUntracked(t, tt)
		return r.Y
	}
	if made, came := firstRowY(false), firstRowY(true); made != came {
		t.Errorf("the first source at y %v under a title the page was made with, %v under one that came later", made, came)
	}
}

// While the core starts, a TV has not been told where a group goes: the
// first snapshots of a cold start list every group with no node. Its
// cards and its hero say the core is starting, not 没有可用节点 or 直接连接,
// which read as where the traffic goes.
func TestTVSaysTheCoreStartsBeforeItsGroupsAreKnown(t *testing.T) {
	asTV(t)
	u := fixtureUI()
	known := u.snap.Peek()
	u.editSnap(func(s *Snapshot) {
		s.Takeover.On, s.Core.State, s.Exit = true, "starting", nil
		s.Routes = append([]RouteView(nil), s.Routes...)
		for i := range s.Routes {
			s.Routes[i].Node = ""
		}
	})
	tt := ui.NewTester(u.view, 960, 540)
	defer tt.Close()
	tvSettle(tt)
	// A group that goes by a node, and the hero, which shows 其他流量.
	for _, r := range known.Routes {
		if r.Direct || r.Reject {
			continue
		}
		for _, w := range []string{"没有可用节点", "直接连接"} {
			if slices.Contains(tt.Texts(), r.Name+" · "+w) {
				t.Errorf("the core starting, the TV says %s · %s", r.Name, w)
			}
		}
	}
	if n := len(slices.DeleteFunc(tt.Texts(), func(s string) bool { return s != "直接连接" })); n > 1 { // 直连's card alone
		t.Errorf("the core starting, 直接连接 %d times: %q", n, tt.Texts())
	}
	if !hasTextPart(tt, "正在启动") {
		t.Errorf("the core starting, the TV does not say so: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.Core.State, s.Exit, s.Routes = "running", known.Exit, known.Routes })
	tvSettle(tt)
	if !hasTextPart(tt, "香港 03 IPLC") || hasTextPart(tt, "没有可用节点") {
		t.Errorf("the core running, the TV says %q", tt.Texts())
	}
	noUntracked(t, tt)
}
