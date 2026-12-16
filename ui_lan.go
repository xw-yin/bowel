package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// Sharing with the LAN, in the hero: on the board two switches under
// TUN, one letting the LAN's devices connect to the port, one gateway
// mode, where devices need no proxy at all; open, a card for each.

// sideSwitch is a row of the hero's under its dashed line, as TUN's: the
// word, lit while in use, where it stands, and its switch. lit, busy, dot
// and text are values or bindings; the words are made anew as they change.
func (u *UI) sideSwitch[L, B bool | func() bool, D s.Color | func() s.Color, T string | func() string](p *pal, id, word string, lit L, busy B, dot D, text T, sw func()) {
	type at struct {
		lit, busy bool
		dot       s.Color
		text      string
	}
	litOf, busyOf, textOf := boolOf(lit), boolOf(busy), strOf(text)
	dotOf, _ := any(dot).(func() s.Color)
	if dotOf == nil {
		d := any(dot).(s.Color)
		dotOf = func() s.Color { return d }
	}
	ui.Row().Key(id).Style(s.Gap(12), s.Padding(4, 0), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Justify(s.Start), s.GapX(12), s.GapY(2), s.Align(s.Baseline), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0)).Children(func() {
			ui.DynamicOn(func() at { return at{litOf(), busyOf(), dotOf(), textOf()} }, func(st at) {
				col := offWord(p)
				if st.lit {
					col = p.ink
				}
				// The word flies to the title of its card when the cell opens.
				u.share(entryMatch{id}, "entry:"+id, func() ui.Element {
					return shimmer(dispIn(ui.Text(word), p, col).Style(s.FontSize(textSection), s.FontWeight(600), s.TextColor(col), s.NoWrap(true)), st.busy, p)
				}).Style(s.NoShrink(true), s.Grow(1))
				tcol := p.mute
				if st.dot == p.signal || st.dot == p.warn {
					tcol = st.dot
				}
				ui.Row().Style(s.Gap(6), s.Shrink(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(p.r(radiusPill)), s.Background(st.dot), s.NoShrink(true))
					shimmer(ui.Text(st.text).Style(s.FontSize(textMeta), s.TextColor(tcol), s.Shrink(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…")), st.busy, p)
				})
			})
		})
		ui.Row().Style(s.NoShrink(true)).Children(sw)
	})
}

// offWord is the color of a row's word while it is off: lighter than a
// lit one's, yet still read as text, 4.8:1 from the board in every skin.
func offWord(p *pal) s.Color { return toContrast(p.ink, p.paper, 4.8) }

func lanWord() string     { return i18n.T("局域网", "LAN") }
func gatewayWord() string { return i18n.T("网关", "Gateway") }

// lanSwitches are 局域网 and 网关 on the board.
func (u *UI) lanSwitches(p *pal) {
	lan := func() bool { return u.snap.Get().Takeover.Lan }
	lanSay := func() (s.Color, string) {
		t := u.snap.Get().Takeover
		switch {
		case t.Lan && t.LanAddr == "":
			return p.warn, i18n.T("还没有局域网地址", "No LAN address yet")
		case t.Lan:
			return p.good, fmt.Sprintf("%s:%d", t.LanAddr, t.Port)
		}
		return p.faint, i18n.T("未使用", "Not in use")
	}
	dot := func() s.Color { d, _ := lanSay(); return d }
	text := func() string { _, t := lanSay(); return t }
	u.sideSwitch(p, "lan", lanWord(), lan, false, dot, text, func() {
		on := mirror(lan, func(on bool) {
			if u.app != nil {
				u.do(func() error { return u.app.setLan(on) })
			}
		})
		toggle(p, on).Key("lan-switch").Label(i18n.T("允许局域网连接", "Allow LAN connections"))
	})
	if !gatewaySupported() {
		return
	}
	gwDot := func() s.Color { d, _ := u.gatewayStatus(p); return d }
	gwText := func() string { _, t := u.gatewayStatus(p); return t }
	busy := func() bool { return u.gw.flipping.Get() || u.pending("gateway") }
	u.sideSwitch(p, "gateway", gatewayWord(), u.gatewayShownOn, busy, gwDot, gwText, func() {
		u.gatewaySwitchAsk(p, "switch", u.toast)
	})
}

// gwGuide is the gateway on: the one address to fill in, what about this
// Mac stands in the way, one line each, and the way to the automatic
// step. Made anew as the gateway changes.
func (u *UI) gwGuide(p *pal) {
	type at struct {
		ip, status         string
		dhcp, wifi, wanted bool
		busy               bool
	}
	now := func() at {
		g := u.snap.Get().Takeover.Gateway
		return at{g.IP, g.Auto.Status, g.DHCP, g.WiFi, g.Auto.Wanted, u.pending("gateway:auto")}
	}
	ui.DynamicOn(now, func(g at) {
		if g.ip == "" {
			ui.Text(phoneSays(i18n.T("这台 Mac 还没有局域网地址：先连上 Wi‑Fi 或网线。", "This Mac has no LAN address yet: connect it to Wi‑Fi or a cable first."))).Style(s.FontSize(textMeta), s.TextColor(p.mute))
			return
		}
		copyLine(p, "gw-copy", i18n.T("网关和 DNS 都填", "Gateway and DNS:"), g.ip, u.toast)
		warn := func(short, long string) {
			ui.Text("⚠ "+short).Style(s.FontSize(textMeta), s.TextColor(p.warn), s.MaxLines(1), s.Ellipsis("…")).Tooltip(long)
		}
		if g.dhcp {
			warn(i18n.T("地址由 DHCP 分配，可能会变：建议改成固定地址", "Its address comes from DHCP and may change: fix it"), gatewayDHCPTip())
		}
		if g.wifi {
			warn(phoneSays(i18n.T("这台 Mac 用 Wi‑Fi 上网，设备速度受 Wi‑Fi 影响", "This Mac is on Wi‑Fi: devices go as fast as it does")), gatewayWiFiTip())
		}
		ui.Row().Key("gw-auto-link").Style(s.Gap(8), s.Align(s.Center), s.Margin(2, 0, 0, 0)).Children(func() {
			open := func() { u.gw.dialog.Set(true) }
			switch {
			case g.wanted && g.status == "on" && !g.busy:
				ui.Text(i18n.T("新设备自动接入 · 已开", "New devices join automatically · On")).Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.good), s.Shrink(1), s.MinWidth(0))
				link(p, i18n.T("详情", "Details"), open)
				link(p, i18n.T("关闭", "Turn off"), func() {
					u.gw.ask.Set("manual")
					u.gw.askHere = true
					u.gw.dialog.Set(true)
				})
			case g.wanted || g.busy:
				ui.Text(i18n.T("新设备自动接入", "New devices join automatically")).Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.ink2), s.NoShrink(true))
				col, word := p.signal, i18n.T("没有在分配地址", "Not handing out addresses")
				if g.busy || g.status == "starting" {
					col, word = p.mute, i18n.T("正在应用…", "Applying…")
				}
				ui.Text(word).Style(s.FontSize(textMeta), s.TextColor(col), s.MaxLines(1), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
				link(p, i18n.T("详情", "Details"), open)
			default:
				link(p, i18n.T("让新设备自动接入 ›", "Let new devices join automatically ›"), open)
			}
		})
	})
}

// gwAutoDialog is 让新设备自动接入: the automatic step, where bowel hands
// out the LAN's addresses, with every state gatewayAuto has.
func (u *UI) gwAutoDialog(p *pal) {
	// Closed with its question unanswered: no answer.
	ui.Watch(u.gw.dialog.Get, func(open, _ bool) {
		if !open && u.gw.askHere {
			u.gw.ask.Set("")
			u.gw.askHere = false
		}
	})
	ui.Dialog(u.gw.dialog, func(panel ui.Element) {
		panel.Key("gw-auto-dialog")
		dialogBox(panel, p, 480, func() {
			dialogTitle(p, i18n.T("让新设备自动接入", "Let new devices join automatically"))
			ui.Text(i18n.T("由 Bowel 给局域网分配地址：新设备连上 Wi‑Fi 就走 Bowel，不用一台台设置网关。",
				"Bowel hands out the LAN's addresses: a new device follows Bowel as soon as it joins the Wi‑Fi, with no gateway to set on each one.")).Style(s.FontSize(textBody), s.LineHeight(leadText), s.TextColor(p.ink2))
			ui.Column().Style(s.Padding(12, 14), s.Radius(p.r(radiusCard)), s.BorderWidth(1), s.BorderColor(p.hair)).Children(func() {
				u.gatewayAuto(p, u.toast)
			})
			ui.Show(func() bool { return u.snap.Get().Takeover.Gateway.DHCP }, func() {
				gatewayTip(p, p.warn, gatewayDHCPTip())
			})
			dialogFoot(func() {
				button(p, i18n.T("完成", "Done"), ctlPlain, ctlM).Key("gw-done").OnClick(func() { u.gw.dialog.Set(false) })
			})
		})
	})
}

// copyLine is a value to fill in, after what to do with it, and its copy
// button.
func copyLine(p *pal, key, lead, val string, toast func(string)) {
	c := ui.Current()
	ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
		if lead != "" {
			ui.Text(lead).Style(s.FontSize(textMeta), s.TextColor(p.ink2), s.NoWrap(true))
		}
		ui.Text(val).Style(s.Font(actMono), s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink), s.MinWidth(0)).Selectable()
		btn(p, i18n.T("复制", "Copy")).Key(key).Style(s.NoShrink(true)).OnClick(func() {
			c.WriteClipboard(val)
			toast(fmt.Sprintf(i18n.T("已复制 %s", "Copied %s"), val))
		})
	})
}
