package main

// Gateway mode in the interface: its switch, the two addresses to fill in
// on a device (manual), and under them the step to automatic, where bowel
// hands out the LAN's addresses. Both windows show them: the settings'
// 入站 page under 局域网, and the home board's takeover.

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// gatewayUI is the switch's flick while the app applies it.
type gatewayUI struct {
	want     *ui.Signal[bool]
	flipping *ui.Signal[bool]
	// ask is a question waiting for its answer, in place of the automatic
	// step's line: "off" (the gateway's switch) or "manual" (back from
	// automatic). Either leaves the devices bowel gave addresses without
	// a way out.
	ask *ui.Signal[string]
	// dialog: the home board's 让新设备自动接入 dialog is up, with the
	// automatic step (gatewayAuto) in it; askHere: the question in it was
	// asked there, and goes with it when it closes.
	dialog  *ui.Signal[bool]
	askHere bool
}

func newGatewayUI() gatewayUI {
	return gatewayUI{want: ui.NewSignal(false), flipping: ui.NewSignal(false), ask: ui.NewSignal(""), dialog: ui.NewSignal(false)}
}

// gatewayStep is where the gateway stands, in a word.
func gatewayStep(g GatewayView) string {
	switch {
	case !g.Wanted:
		return i18n.T("关闭", "Off")
	case g.Auto.Wanted:
		return i18n.T("自动", "Automatic")
	}
	return i18n.T("手动", "Manual")
}

// gatewayShownOn is the switch's position: the user's flick while it is
// applied, the saved choice otherwise. Followed in a binding.
func (u *UI) gatewayShownOn() bool {
	if u.gw.flipping.Get() {
		return u.gw.want.Get()
	}
	return u.snap.Get().Takeover.Gateway.Wanted
}

// setGateway flicks the switch; failures toast in the window it was
// flicked in.
func (u *UI) setGateway(on bool, toast func(string)) {
	u.gw.want.Set(on)
	u.gw.flipping.Set(true)
	if u.app == nil { // a test's UI
		u.editSnap(func(s *Snapshot) { s.Settings.Gateway, s.Takeover.Gateway.Wanted = on, on })
		u.gw.flipping.Set(false)
		return
	}
	go func() {
		err := u.app.setGateway(on)
		u.settingsUpdate(func() { u.gw.flipping.Set(false) })
		if err != nil {
			toast(err.Error())
		}
	}()
}

// gatewaySwitch is the switch, for a window whose toasts are toast.
// Turned off while devices have their addresses from here, it asks first
// (gw.ask), in the automatic step's place under it.
func (u *UI) gatewaySwitch(p *pal, key string, toast func(string)) {
	u.gatewaySwitchThen(p, key, toast, nil)
}

// gatewaySwitchAsk is gatewaySwitch where the automatic step is not
// under it, as on the home board: it asks in the step's dialog
// (gwAutoDialog), which the question goes with.
func (u *UI) gatewaySwitchAsk(p *pal, key string, toast func(string)) {
	u.gatewaySwitchThen(p, key, toast, func() {
		u.gw.askHere = true
		u.gw.dialog.Set(true)
	})
}

func (u *UI) gatewaySwitchThen(p *pal, key string, toast func(string), asked func()) {
	on := ui.NewSignal(ui.Untrack(u.gatewayShownOn))
	ui.Watch(u.gatewayShownOn, func(v, _ bool) { on.Set(v) })
	ui.Watch(on.Get, func(v, _ bool) {
		if v == ui.Untrack(u.gatewayShownOn) {
			return
		}
		if !v && u.snap.Peek().Takeover.Gateway.Auto.Status == "on" {
			u.gw.ask.Set("off") // devices have their addresses from here: ask first
			on.Set(true)
			if asked != nil {
				asked()
			}
			return
		}
		u.setGateway(v, toast)
	})
	toggle(p, on).Key(key).Label(i18n.T("网关模式", "Gateway mode")).Disabled(u.gw.flipping.Get)
}

// gatewayStatus is the gateway's state as a dot and a few words. Read in
// a binding, it follows it.
func (u *UI) gatewayStatus(p *pal) (s.Color, string) {
	snap := u.snap.Get()
	g := snap.Takeover.Gateway
	flipping := u.gw.flipping.Get()
	switch {
	case flipping && u.gw.want.Get() && (!g.Ready || snap.Takeover.Tun.Status == "install"):
		return p.warn, i18n.T("请在系统弹窗中确认…", "Confirm in the system dialog…")
	case flipping || u.pending("gateway"):
		return p.faint, i18n.T("正在应用…", "Applying…")
	case !g.Wanted:
		return p.faint, i18n.T("未使用", "Not in use")
	case g.Status == "checking":
		return p.faint, i18n.T("正在检查…", "Checking…")
	case g.Status == "on" && g.Auto.Wanted && g.Auto.Status == "error":
		return p.signal, g.Auto.Detail
	case g.Status == "on":
		return p.good, i18n.T("生效中 · ", "Active · ") + gatewayStep(g)
	case g.Status == "error":
		return p.signal, g.Detail
	}
	return p.warn, g.Detail // paused, install
}

// gatewayDesc says what gateway mode is, beside its switch.
func gatewayDesc() string {
	return phoneSays(i18n.T("让手机、电视、游戏机把这台 Mac 当网关，按 Bowel 的规则上网。会同时打开 TUN",
		"Phones, TVs and consoles use this Mac as their gateway and follow Bowel's rules. Turns TUN on too"))
}

// gatewayGuide is the gateway while it is wanted: the two addresses to
// fill in on a device, the step to automatic under them, and what about
// this computer stands in the way of either.
func (u *UI) gatewayGuide(p *pal, toast func(string)) {
	type at struct {
		ip             string
		dhcp, wifi, fw bool
	}
	now := func() at {
		g := u.snap.Get().Takeover.Gateway
		return at{g.IP, g.DHCP, g.WiFi, g.Firewall}
	}
	ui.Column().Key("gw-guide").Style(s.Gap(6)).Children(func() {
		ui.DynamicOn(now, func(g at) {
			if g.ip == "" {
				ui.Text(phoneSays(i18n.T("这台 Mac 还没有局域网地址：先连上 Wi‑Fi 或网线。", "This Mac has no LAN address yet: connect it to Wi‑Fi or a cable first."))).Style(s.FontSize(textMeta), s.TextColor(p.mute))
				return
			}
			u.gatewayAddr(p, "gw-copy-gateway", i18n.T("网关", "Gateway"), g.ip, toast)
			u.gatewayAddr(p, "gw-copy-dns", "DNS", g.ip, toast)
			ui.Box().Style(s.Height(1), s.Margin(2, 0), s.BorderStyle(s.Dashed), s.BorderColor(p.hair), s.BorderWidth(1, 0, 0, 0))
			u.gatewayAuto(p, toast)
			if g.dhcp || g.wifi || g.fw {
				ui.Column().Style(s.Gap(5), s.Margin(4, 0, 0, 0)).Children(func() {
					if g.dhcp {
						gatewayTip(p, p.warn, gatewayDHCPTip())
					}
					if g.wifi {
						gatewayTip(p, p.warn, gatewayWiFiTip())
					}
					if g.fw {
						gatewayTip(p, p.warn, firewallTip())
					}
				})
			}
		})
	})
}

// gwAutoState is what the automatic step's line says, and which buttons
// it has.
type gwAutoState struct {
	title, sub string
	col        s.Color
	acts       string // "", "ask", "on", "wanted", "check", "recheck", "turn-on"
}

// gatewayAutoNow is the automatic step's line as it is now, followed.
func (u *UI) gatewayAutoNow(p *pal) gwAutoState {
	a := u.snap.Get().Takeover.Gateway.Auto
	busy := u.pending("gateway:auto")
	switch {
	case u.gw.ask.Get() != "":
		return gwAutoState{i18n.T("关闭后，从这里领到地址的设备会断网", "Devices that got their address here will lose the network"),
			i18n.T("直到路由器的 DHCP 重新打开", "Until the router's DHCP is on again"), p.signal, "ask"}
	case busy && a.Wanted:
		return gwAutoState{title: i18n.T("正在关闭…", "Turning off…"), col: p.mute}
	case busy:
		return gwAutoState{i18n.T("正在开启…", "Turning on…"), i18n.T("检测局域网，启动地址分配", "Checking the LAN, starting to hand out addresses"), p.mute, ""}
	case a.Wanted && a.Status == "on":
		return gwAutoState{i18n.T("已开启", "On"), i18n.T("所有内网流量都通过本服务代理", "All of the LAN's traffic goes through this computer"), p.good, "on"}
	case a.Wanted && a.Status == "starting":
		return gwAutoState{title: a.Detail, col: p.mute}
	case a.Wanted:
		title := a.Detail
		if title == "" {
			title = i18n.T("没有在分配地址", "Not handing out addresses")
		}
		return gwAutoState{title: title, col: p.signal, acts: "wanted"}
	case !a.Supported:
		return gwAutoState{title: i18n.T("这个系统上还不能设为内网代理网关", "Not available on this system yet"), col: p.mute}
	case a.Checking:
		return gwAutoState{title: i18n.T("正在检测局域网里的 DHCP 服务器…", "Checking the LAN for DHCP servers…"), col: p.mute}
	case a.CheckError != "":
		return gwAutoState{title: a.CheckError, col: p.signal, acts: "recheck"}
	case a.Checked.IsZero():
		return gwAutoState{title: i18n.T("还没有检测局域网里的 DHCP 服务器", "The LAN hasn't been checked for DHCP servers yet"), col: p.mute, acts: "check"}
	case len(a.Servers) > 0:
		return gwAutoState{fmt.Sprintf(i18n.T("DHCP 服务器 %s", "DHCP server %s"), strings.Join(a.Servers, ", ")),
			i18n.T("关闭它的 DHCP 后，可以将当前服务设为内网代理网关", "With its DHCP off, this computer can become the LAN's gateway for every device"), p.ink, "recheck"}
	}
	return gwAutoState{i18n.T("可以设为内网代理网关", "This computer can become the LAN's gateway"),
		i18n.T("开启后所有内网流量都将通过本服务代理", "All of the LAN's traffic will then go through it"), p.ink, "turn-on"}
}

// gatewayAuto is the line under the addresses: what stands between manual
// and automatic, and the one thing to do about it. Made anew as that
// changes.
func (u *UI) gatewayAuto(p *pal, toast func(string)) {
	set := func(on bool) {
		u.gw.ask.Set("")
		if u.app == nil { // a test's UI
			return
		}
		go func() {
			if err := u.app.setGatewayAuto(on); err != nil {
				toast(err.Error())
			}
		}()
	}
	check := func(label string) {
		btn(p, label).Key("gw-check").Style(s.NoShrink(true)).OnClick(func() {
			if u.app != nil {
				go func() { _, _ = u.app.checkDHCP() }()
			}
		})
	}
	ui.DynamicOn(func() gwAutoState { return u.gatewayAutoNow(p) }, func(st gwAutoState) {
		ui.Row().Key("gw-auto").Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Text(i18n.T("内网代理", "LAN gateway")).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.Width(gatewayLabel), s.NoShrink(true), s.NoWrap(true), s.AlignSelf(s.Start), s.Margin(1, 0, 0, 0))
			ui.Column().Style(s.Gap(2), s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				ui.Text(st.title).Style(s.FontSize(textBody), s.FontWeight(600), s.LineHeight(leadText), s.TextColor(st.col))
				if st.sub != "" {
					ui.Text(st.sub).Style(s.FontSize(textMeta), s.LineHeight(leadText), s.TextColor(p.mute))
				}
			})
			if st.acts == "" {
				return
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				switch st.acts {
				case "ask":
					btn(p, i18n.T("取消", "Cancel")).Key("gw-ask-cancel").Style(s.NoShrink(true)).OnClick(func() { u.gw.ask.Set("") })
					dangerBtn(p, i18n.T("仍然关闭", "Turn off anyway"), false).Key("gw-ask-off").Style(s.NoShrink(true)).OnClick(func() {
						ask := u.gw.ask.Peek()
						u.gw.ask.Set("")
						if ask == "off" {
							u.setGateway(false, toast)
						} else {
							set(false)
						}
					})
				case "on":
					link(p, i18n.T("查看设备", "Devices"), func() {
						u.act.showDevices()
						u.page.Set("activity")
						u.gw.dialog.Set(false)
					})
					btn(p, i18n.T("关闭", "Turn off")).Key("gw-auto-off").Style(s.NoShrink(true)).OnClick(func() { u.gw.ask.Set("manual") })
				case "wanted":
					check(i18n.T("重新检测", "Check again"))
					btn(p, i18n.T("关闭", "Turn off")).Key("gw-auto-off").Style(s.NoShrink(true)).OnClick(func() { set(false) })
				case "recheck":
					check(i18n.T("重新检测", "Check again"))
				case "check":
					check(i18n.T("检测", "Check"))
				case "turn-on":
					pill(p, i18n.T("确认开启", "Turn on"), true).Key("gw-auto-on").Style(s.NoShrink(true)).OnClick(func() { set(true) })
				}
			})
		})
	})
}

// gatewayLabel is the width of the labels, as the rows above them have
// (kv), so that the gateway's lines continue the same table.
const gatewayLabel = 110

// gatewayAddr is one address to fill in, with its copy button.
func (u *UI) gatewayAddr(p *pal, key, label, addr string, toast func(string)) {
	c := ui.Current()
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.Width(gatewayLabel), s.NoShrink(true), s.NoWrap(true))
		ui.Text(addr).Style(s.Font(actMono), s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink), s.Grow(1), s.MinWidth(0)).Selectable()
		btn(p, i18n.T("复制", "Copy")).Key(key).Style(s.NoShrink(true)).OnClick(func() {
			c.WriteClipboard(addr)
			toast(fmt.Sprintf(i18n.T("已复制 %s", "Copied %s"), addr))
		})
	})
}

// gatewayDHCPTip: this Mac's address may change, and has to be fixed
// before the automatic step.
func gatewayDHCPTip() string {
	return phoneSays(i18n.T("这台 Mac 的地址是自动获取的（DHCP），可能会变：在系统的网络设置里改成手动的固定地址。设为内网代理网关之前必须先改。",
		"This Mac gets its address from DHCP, so it may change: set a fixed (manual) address in the system's network settings. It has to be fixed before this Mac can become the LAN's gateway for every device."))
}

// gatewayWiFiTip: every device's traffic crosses this Mac's Wi-Fi.
func gatewayWiFiTip() string {
	return phoneSays(i18n.T("这台 Mac 走的是 Wi‑Fi：其他设备的流量都要经过它，改用网线会更快更稳。",
		"This Mac is on Wi‑Fi: every device's traffic goes through it, so a cable is faster and steadier."))
}

func gatewayTip(p *pal, dot s.Color, text string) {
	ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
		ui.Box().Style(s.Width(5), s.Height(5), s.Radius(p.r(radiusPill)), s.Background(dot), s.Margin(6, 0, 0, 0), s.NoShrink(true))
		ui.Text(text).Style(s.FontSize(textMeta), s.LineHeight(leadText), s.TextColor(p.mute), s.Grow(1), s.Basis(0), s.MinWidth(0))
	})
}
