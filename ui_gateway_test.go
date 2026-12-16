package main

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/gateway"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// gatewayFixture is a UI with the gateway on (manual) and two devices
// using it, over Wi-Fi with a leased address, so that every tip shows, and
// with the router still handing out addresses.
func gatewayFixture(t *testing.T) *UI {
	return gatewayOn(fixtureUI())
}

// gatewayOn is u with the gateway on: for the settings' tests, which
// need none of the window's files (snapUI).
func gatewayOn(u *UI) *UI {
	u.editSnap(func(s *Snapshot) {
		s.Settings = settings.Defaults.Clone()
		s.Settings.Gateway, s.Settings.Tun, s.Settings.Paused = true, true, false
		s.Takeover.Tun = Entry{Wanted: true, Status: "on"}
		s.Takeover.Gateway = GatewayView{
			Wanted: true, Status: "on", Ready: true,
			Network:    gateway.Network{IP: "192.168.31.28", Iface: "en0", Router: "192.168.31.1", WiFi: true, DHCP: true},
			Forwarding: true, DNS: true, Tun: true, Awake: true, Devices: 2,
			Auto: AutoView{Supported: true, Status: "off", Servers: []string{"192.168.31.1"}, Checked: time.Now()},
		}
	})
	return u
}

// TestHomeGateway: the board lists the gateway under the entries, and the
// takeover's detail has its guide with the address to copy.
func TestHomeGateway(t *testing.T) {
	onTablet(t)
	needGateway(t)
	for _, dark := range []bool{false, true} {
		u := gatewayFixture(t)
		u.home.devOpen.Set(true) // the gateway's row is under 开发者配置
		suffix := map[bool]string{false: "", true: "-dark"}[dark]
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		if !tt.HasText("网关") || !tt.HasText("手动") {
			t.Fatalf("board: %q", tt.Texts())
		}
		shot(t, tt, "gateway-home"+suffix)
		u.home.x.Set("takeover")
		tt.Frame()
		tt.Advance(2 * time.Second)
		shot(t, tt, "gateway-x-hero"+suffix)
		// The card: the one address for both, the two warnings, and the
		// way to the automatic step, which is in its dialog.
		for _, w := range []string{"192.168.31.28", "网关和 DNS 都填", "让新设备自动接入 ›", "⚠ 地址由 DHCP 分配，可能会变：建议改成固定地址",
			// Off a Mac, i18n names the computer instead.
			"⚠ " + i18n.T("这台 Mac 用 Wi‑Fi 上网，设备速度受 Wi‑Fi 影响", "This Mac is on Wi‑Fi: devices go as fast as it does")} {
			if !tt.HasText(w) {
				t.Fatalf("hero detail: no %q in %q", w, tt.Texts())
			}
		}
		if tt.HasText("内网代理") {
			t.Fatalf("the automatic step shows outside its dialog: %q", tt.Texts())
		}
		heroScrollTo(tt, "让新设备自动接入 ›")
		if err := tt.Click("让新设备自动接入 ›"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		shot(t, tt, "gateway-x-hero-auto"+suffix)
		if !tt.HasText("内网代理") || !tt.HasText("DHCP 服务器 192.168.31.1") || !tt.HasText("重新检测") || !tt.HasText("手动的固定地址") {
			t.Fatalf("auto dialog: %q", tt.Texts())
		}
		if err := tt.Click("完成"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if u.gw.dialog.Peek() || tt.HasText("内网代理") {
			t.Fatalf("the dialog stays: %q", tt.Texts())
		}
		if dark {
			continue
		}
		// The guide sits below TUN's sections in the detail, which may
		// scroll: bring the button into the window before clicking it.
		for i := 0; i < 20; i++ {
			r, ok := tt.Find("复制")
			if !ok || r.H > 0 {
				break
			}
			tt.Scroll(ui.Point{X: r.X, Y: r.Y - 100}, 0, 120)
			tt.Advance(100 * time.Millisecond)
		}
		if err := tt.Click("复制"); err != nil {
			t.Fatal(err)
		}
		if got := tt.Clipboard(); got != "192.168.31.28" {
			t.Fatalf("copied %q", got)
		}
	}
}

// TestSettingsGateway: 入站 › 局域网 has the switch; on, the guide and the
// tips that apply; off, neither.
func TestSettingsGateway(t *testing.T) {
	needGateway(t)
	u := gatewayOn(snapUI())
	u.set.section.Set("inbound")
	tt := ui.NewTesterWith(u.settingsView, 760, 1500, ui.TesterOptions{})
	tt.Advance(time.Second)
	shot(t, tt, "gateway-settings")
	for _, s := range []string{"网关模式", "192.168.31.28", "内网代理", "DHCP 服务器 192.168.31.1", "重新检测", "改用网线", "手动的固定地址"} {
		if !tt.HasText(s) {
			t.Errorf("no %q: %q", s, tt.Texts())
		}
	}
	if tt.HasText("防火墙") {
		t.Error("the firewall tip shows with the firewall off")
	}
	// Off: the switch and what it does, nothing else.
	u.setGateway(false, func(string) {})
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("网关模式") || tt.HasText("192.168.31.28") {
		t.Errorf("off: %q", tt.Texts())
	}
	shot(t, tt, "gateway-settings-off")
	noUntracked(t, tt)
}

// The guide in the other languages: nothing left in Chinese, and the
// longer lines still wrap inside the card.
func TestSettingsGatewayLanguages(t *testing.T) {
	defer i18n.Set("zh")
	for _, lang := range []string{"en", "ja", "zh-Hant"} {
		i18n.Set(lang)
		u := gatewayOn(snapUI())
		u.set.section.Set("inbound")
		tt := ui.NewTesterWith(u.settingsView, 760, 1500, ui.TesterOptions{})
		tt.Advance(time.Second)
		shot(t, tt, "gateway-settings-"+lang)
		if lang != "en" {
			continue
		}
		for _, txt := range tt.Texts() {
			if strings.ContainsFunc(txt, func(r rune) bool { return r >= 0x4e00 && r <= 0x9fff }) &&
				!slices.Contains(slices.Collect(maps.Values(i18n.Names)), txt) {
				t.Errorf("English shows %q", txt)
			}
		}
		noUntracked(t, tt)
	}
}

// The step to automatic, in the 让新设备自动接入 dialog: nothing in the
// way, on, a second server, the question before turning off, from the
// dialog, from the card's 关闭 and from the gateway's switch, and the
// states before it is on.
func TestGatewayAutoLine(t *testing.T) {
	needGateway(t)
	u := gatewayFixture(t)
	u.home.x.Set("takeover")
	gw := func(fn func(g *GatewayView)) { u.editSnap(func(s *Snapshot) { fn(&s.Takeover.Gateway) }) }
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	show := func(name string, want ...string) {
		t.Helper()
		tt.Frame()
		tt.Advance(2 * time.Second)
		shot(t, tt, "gateway-auto-"+name)
		for _, w := range want {
			if !tt.HasText(w) {
				t.Errorf("%s: no %q in %q", name, w, tt.Texts())
			}
		}
	}
	click := func(s string) {
		t.Helper()
		heroScrollTo(tt, s)
		if err := tt.Click(s); err != nil {
			t.Fatalf("%s: %v in %q", s, err, tt.Texts())
		}
		tt.Advance(time.Second)
	}
	gw(func(g *GatewayView) { g.Auto.Servers = nil })
	show("closed", "让新设备自动接入 ›")
	click("让新设备自动接入 ›")
	show("free", "可以设为内网代理网关", "确认开启")
	click("完成")

	gw(func(g *GatewayView) {
		g.Auto.Wanted, g.Auto.Status, g.Auto.Pool, g.Auto.Leases = true, "on", "192.168.31.100 – 192.168.31.249", 4
	})
	show("on-card", "生效中 · 自动", "新设备自动接入 · 已开", "详情")
	click("详情")
	show("on", "已开启", "查看设备")
	click("关闭")
	show("ask", "关闭后，从这里领到地址的设备会断网", "仍然关闭")
	click("取消")
	show("on-again", "已开启")
	click("完成")

	// The card's 关闭 asks the same, in the dialog; closing it answers no.
	click("关闭")
	show("ask-card", "关闭后，从这里领到地址的设备会断网", "仍然关闭")
	if u.gw.ask.Peek() != "manual" || !u.gw.dialog.Peek() {
		t.Fatalf("ask %q, dialog %v", u.gw.ask.Peek(), u.gw.dialog.Peek())
	}
	u.gw.dialog.Set(false)
	tt.Frame()
	if u.gw.ask.Peek() != "" {
		t.Errorf("the question outlives its dialog: %q", u.gw.ask.Peek())
	}
	// So does turning the gateway off.
	u.setGateway(true, func(string) {})
	tt.Advance(time.Second)
	heroScrollTo(tt, "网关模式")
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "网关模式")
	if !ok {
		t.Fatal("no gateway card")
	}
	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
	show("ask-switch", "关闭后，从这里领到地址的设备会断网", "仍然关闭")
	if u.gw.ask.Peek() != "off" || !u.gw.dialog.Peek() {
		t.Fatalf("switch: ask %q, dialog %v", u.gw.ask.Peek(), u.gw.dialog.Peek())
	}
	click("仍然关闭")
	if u.snap.Peek().Takeover.Gateway.Wanted {
		t.Error("仍然关闭 left the gateway on")
	}
	u.gw.dialog.Set(false)
	u.setGateway(true, func(string) {})

	gw(func(g *GatewayView) {
		g.Auto.Status, g.Auto.Detail = "error", "192.168.31.1 也在分配地址，设备会在两边之间来回"
	})
	show("conflict-card", "没有在分配地址")
	click("详情")
	show("conflict", "192.168.31.1 也在分配地址，设备会在两边之间来回", "重新检测")
	click("完成")

	// Before it is on: unchecked, checking, a failed check, a router
	// handing out addresses, and a system without it.
	gw(func(g *GatewayView) { g.Auto = AutoView{Supported: true, Status: "off"} })
	u.gw.dialog.Set(true)
	show("unchecked", "还没有检测局域网里的 DHCP 服务器", "检测")
	gw(func(g *GatewayView) { g.Auto.Checking = true })
	show("checking", "正在检测局域网里的 DHCP 服务器…")
	gw(func(g *GatewayView) { g.Auto.Checking, g.Auto.CheckError = false, "没有权限" })
	show("check-error", "没有权限", "重新检测")
	gw(func(g *GatewayView) {
		g.Auto.CheckError, g.Auto.Checked, g.Auto.Servers = "", time.Now(), []string{"192.168.31.1"}
	})
	show("router", "DHCP 服务器 192.168.31.1", "关闭它的 DHCP 后，可以将当前服务设为内网代理网关")
	gw(func(g *GatewayView) { g.Auto.Supported = false })
	show("unsupported", "这个系统上还不能设为内网代理网关")
	u.gw.dialog.Set(false)

	// The board says it in a word.
	gw(func(g *GatewayView) { g.Auto = AutoView{Supported: true, Wanted: true, Status: "on"} })
	u.home.x.Set("")
	show("board", "自动")
	if err := tt.Click("查看设备"); err == nil {
		t.Error("the devices link shows on the board")
	}
	noUntracked(t, tt)
}

// 日志 › 设备: who uses the gateway, filtered, with each one's record.
func TestActivityDevices(t *testing.T) {
	u := gatewayFixture(t)
	now := time.Now()
	devices := []DeviceView{
		{IP: "192.168.31.101", MAC: "a4:83:e7:01:02:03", Name: "Living-Room-TV", Via: "auto", Online: true, Conns: 3, Down: 6_100_000_000, Up: 41_000_000, Seen: now,
			Events: []DeviceEvent{{At: now.Add(-2 * time.Hour), Kind: "on"}, {At: now.Add(-20 * time.Hour), Kind: "off"}, {At: now.Add(-26 * time.Hour), Kind: "on", Note: "first"}}},
		{IP: "192.168.31.40", Via: "manual", Online: true, Conns: 7, Down: 1_300_000_000, Up: 90_000_000, Seen: now, Events: []DeviceEvent{{At: now.Add(-12 * time.Hour), Kind: "on", Note: "first"}}},
		{IP: "192.168.31.102", Name: "MiTV", Via: "auto", Seen: now.Add(-2 * time.Hour), Events: []DeviceEvent{{At: now.Add(-2 * time.Hour), Kind: "off"}}},
	}
	u.editSnap(func(s *Snapshot) { s.Devices = devices })
	u.page.Set("activity")
	u.act.showDevices()
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(time.Second)
	for _, w := range []string{"2 台设备在线", "设备", "Living-Room-TV", "192.168.31.101", "未命名设备", "MiTV", "3 个连接", "自动", "手动"} {
		if !tt.HasText(w) {
			t.Errorf("no %q in %q", w, tt.Texts())
		}
	}
	if err := tt.Click("Living-Room-TV"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "activity-devices")
	if !tt.HasText("第一次经过这里") || !tt.HasText("a4:83:e7:01:02:03") {
		t.Errorf("no record of the TV: %q", tt.Texts())
	}
	// The devices' filter: words match a name, address or MAC; 接入 and 路由
	// are conditions; the status's numbers follow them.
	for q, want := range map[string]int{"31.40": 1, "a4:83": 1, "tv": 2} {
		u.act.devQ.Set(q)
		if n := len(u.actDevices()); n != want {
			t.Errorf("%q keeps %d devices, want %d", q, n, want)
		}
	}
	u.act.devQ.Set("")
	u.act.devConds.Set([]actCond{{Field: "via", Values: []string{"manual"}}})
	if n := len(u.actDevices()); n != 1 {
		t.Errorf("via manual keeps %d devices", n)
	}
	u.act.devConds.Set([]actCond{{Field: "route", Values: []string{actDevRules}}, {Field: "via", Neg: true, Values: []string{"manual"}}})
	if n := len(u.actDevices()); n != 2 {
		t.Errorf("by the rules, not manual, keeps %d devices", n)
	}
	tt.Frame()
	if !tt.HasText("筛选出") || !tt.HasText("全部 2") || !tt.HasText("离线 1") {
		t.Errorf("filtered devices: %q", tt.Texts())
	}
	u.act.devConds.Set(nil)
	tt.Frame()
	if err := tt.Click("离线 1"); err != nil { // the filter
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if tt.HasText("Living-Room-TV") || !tt.HasText("MiTV") {
		t.Errorf("offline only: %q", tt.Texts())
	}
	// With the gateway off there is nothing to list, and it says where to turn it on.
	u.editSnap(func(s *Snapshot) { s.Devices, s.Takeover.Gateway.Wanted = nil, false })
	u.act.devSt.Set(0)
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("网关没有打开。在「总控」页的「接管」里打开后，经过这台电脑的设备会列在这里。") {
		t.Errorf("gateway off: %q", tt.Texts())
	}
	// No device counts none: the filter says 0, as the line beside it does.
	for _, w := range []string{"全部 0", "在线 0", "离线 0"} {
		if !tt.HasText(w) {
			t.Errorf("with no device the filter has no %q: %q", w, tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// needGateway skips a test of what the interface shows for the gateway on
// a system that has none, where it shows nothing.
func needGateway(t *testing.T) {
	t.Helper()
	if !gatewaySupported() {
		t.Skip("no gateway on this system")
	}
}

// heroScrollTo scrolls the open hero until s is well inside it: the LAN's
// cards are under the takeover's, and 连接's strip is under the hero.
func heroScrollTo(tt *ui.Tester, s string) {
	const h = 760 // the tests' window
	for i := 0; i < 20; i++ {
		r, ok := tt.Find(s)
		if !ok || r.Y > 120 && r.Y+r.H < h-140 {
			return
		}
		dy := float32(120)
		if r.Y <= 120 {
			dy = -120
		}
		tt.Scroll(ui.Point{X: 300, Y: 400}, 0, dy)
		tt.Advance(300 * time.Millisecond)
	}
}
