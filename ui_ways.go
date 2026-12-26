package main

// The ways of taking over, and the modes' marks. 接管 is the one switch
// that turns it on and off; under it the system proxy or TUN is picked,
// one or the other. Both at once is the settings window's (TUN's page).

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// modeIcons are the modes' marks: rule splits, global goes round the
// world, direct joins two points with nothing between (no arrow, which
// would read as a button).
var modeIcons = map[string]*ui.SVG{
	"rule":   icon(`<circle cx="5" cy="12" r="2"/><path d="M7 12h3c2 0 3-1 4-3l1-2h4"/><path d="M10 12c2 0 3 1 4 3l1 2h4"/><path d="m17 5 2 2-2 2"/><path d="m17 15 2 2-2 2"/>`),
	"global": icon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a14 14 0 0 1 0 18a14 14 0 0 1 0-18z"/>`),
	"direct": icon(`<circle cx="5" cy="12" r="2"/><circle cx="19" cy="12" r="2"/><path d="M7 12h10"/>`),
}

type modeIconMatch struct{ mode string }

// modeIcon is a mode's mark, shared by the board's word and the card's
// title as the word is, so the two fly together.
func (u *UI) modeIcon(m string, size float32, col style.Color) ui.Element {
	return u.share(modeIconMatch{m}, "modeicon:"+m, func() ui.Element {
		return ui.Icon(modeIcons[m]).Style(style.Width(size), style.Height(size), style.TextColor(col), style.NoShrink(true)).AccessHidden(true)
	})
}

// wayWord is what a way is called.
func wayWord(id string) string {
	if id == "tun" {
		if onIOS { // the system's settings call it that, the one way there is
			return "VPN"
		}
		return "TUN"
	}
	return i18n.T("系统代理", "System proxy")
}

// wayPicked is whether the settings pick way id, taken over or not.
func (u *UI) wayPicked(id string) bool {
	if id == "tun" {
		return u.snap.Get().Takeover.Tun.Wanted
	}
	return u.snap.Get().Takeover.System.Wanted
}

// bothWays is whether the settings window set both ways at once.
func (u *UI) bothWays() bool {
	t := u.snap.Get().Takeover
	return t.System.Wanted && t.Tun.Wanted
}

// wayStatus is where a way stands: its dot, what to say and its color.
func (u *UI) wayStatus(p *pal, id string) (style.Color, string, style.Color) {
	t := u.snap.Get().Takeover
	e := t.System
	if id == "tun" {
		e = t.Tun
	}
	switch {
	case id == "tun" && e.Asking:
		return p.warn, tunAskWait(), p.warn
	case u.pending("entry:" + id):
		if id == "tun" && e.Status == "install" {
			return p.faint, i18n.T("正在安装，请在系统弹窗中确认…", "Installing; confirm in the system dialog…"), p.mute
		}
		return p.faint, i18n.T("正在应用…", "Applying…"), p.mute
	case !e.Wanted && id == "tun" && e.Status == "error":
		return p.signal, e.Detail, p.signal
	case !e.Wanted && id == "tun" && e.Status == "install" && e.Detail != "": // the last attempt stopped half way
		return p.warn, e.Detail, p.warn
	case !e.Wanted && id == "tun" && e.Status == "install":
		return p.faint, tunInstallHint(), p.mute
	case !e.Wanted:
		return p.faint, i18n.T("未使用", "Not in use"), p.mute
	case !t.On:
		return p.faint, i18n.T("接管后生效", "Takes effect once taken over"), p.mute
	case e.Status == "hijacked":
		return p.signal, i18n.T("被其他程序改掉了", "Changed by another app"), p.signal
	case e.Status == "error":
		return p.signal, e.Detail, p.signal
	case e.Status == "on":
		s := i18n.T("生效中", "Active")
		if id == "tun" && e.Detail != "" {
			s += " · " + e.Detail
		}
		return p.good, s, p.mute
	}
	return p.faint, i18n.T("正在应用…", "Applying…"), p.mute
}

// pickWay picks a way, unless it is the one picked alone already.
func (u *UI) pickWay(id string) {
	if u.app == nil || u.pending("entry:sys") || u.pending("entry:tun") || (u.wayPicked(id) && !u.bothWays()) {
		return
	}
	u.do(func() error { return u.app.setWay(id) })
}

// wayLine is the board's row under the modes: the two ways, the picked
// one in ink, and where it stands. A press on the other picks it.
func (u *UI) wayLine(p *pal) {
	tk := func() Takeover { return u.snap.Get().Takeover }
	ui.Row().Key("ways").Style(style.Gap(12), style.Padding(6, 0), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Gap(18), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			for _, id := range []string{"sys", "tun"} {
				chosen := func() bool { return u.wayPicked(id) }
				b := ui.ButtonBase().Key(id).Group().Style(style.Direction(style.Vertical), style.Align(style.Start)).Label(wayWord(id)).OnClick(func() { u.pickWay(id) })
				if p.brackets() {
					picked(b.Style(style.Padding(3, 8), style.Margin(-3, -8)), p, chosen)
				}
				type look struct{ chosen, on, busy bool }
				b.Children(func() {
					ui.DynamicOn(func() look { return look{chosen(), tk().On, u.pending("entry:" + id)} }, func(l look) {
						col := offWord(p)
						switch {
						case l.chosen && l.on:
							col = p.ink
						case l.chosen:
							col = p.ink2
						}
						word := []style.Attr{style.FontSize(textTitle), style.FontWeight(600), style.TextColor(col), style.NoWrap(true)}
						// The word flies to its card's title when the cell opens.
						u.share(entryMatch{id}, "entry:"+id, func() ui.Element {
							return shimmer(dispIn(ui.Text(wayWord(id)), p, col).Style(word...), l.busy, p)
						})
						line := ui.Box().Style(style.Height(2), style.Margin(3, 0, 0, 0), style.AlignSelf(style.Stretch))
						if l.chosen && !p.draws("picked") {
							line.Style(style.Background(col))
						}
					})
				})
			}
		})
		ui.Spacer().Style(style.MinWidth(0))
		id := func() string {
			if tk().Tun.Wanted {
				return "tun"
			}
			return "sys"
		}
		status := func() (dot style.Color, text string, col style.Color) {
			dot, text, col = u.wayStatus(p, id())
			if u.bothWays() && tk().On {
				text = i18n.T("两个都开着 · 在设置里改", "Both are on · Change it in Settings")
			}
			return
		}
		text := func() string { _, t, _ := status(); return t }
		ui.Row().Style(style.Gap(6), style.Shrink(1), style.MinWidth(0), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(p.r(radiusPill)), style.NoShrink(true), style.Background(func() style.Color { d, _, _ := status(); return d }))
			ui.DynamicOn(func() bool { return u.pending("entry:" + id()) }, func(busy bool) {
				shimmer(ui.Text(text).Style(style.FontSize(textMeta), style.Shrink(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"),
					style.TextColor(func() style.Color { _, _, c := status(); return c })).Tooltip(text), busy, p)
			})
		})
	})
}

// ---- The 接管 cell ----

func takeoverWord() string { return i18n.T("模式与接管", "Modes and takeover") }

// devSetupWord is the board's fold of the rows few use daily: 局域网, 网关,
// 开发工具, 下载源 and 开发者网络.
func devSetupWord() string { return i18n.T("开发者配置", "Developer setup") }

// modeLine is the board's one-click mode switch (规则模式 / 全局模式 / 直连模式)
// in 模式与接管, right under the takeover ways.
func (u *UI) modeLine(p *pal) {
	cur := func() string { return u.snap.Get().Mode }
	modes := [][3]string{
		{"rule", i18n.T("规则模式", "Rule"), i18n.T("按路由组规则分流，没命中的走「其他流量」", "Route by rules; unmatched traffic uses Other")},
		{"global", i18n.T("全局模式", "Global"), i18n.T("所有流量都走「其他流量」的出口，规则暂不生效", "All traffic goes through Other's exit; rules are paused")},
		{"direct", i18n.T("直连模式", "Direct"), i18n.T("所有流量直接连接，不经过任何节点", "All traffic connects directly, through no node")},
	}
	segTrack(ui.Row().Key("home-mode"), p, ctlS).Style(style.Margin(2, 0, 0, 0)).Children(func() {
		for _, m := range modes {
			id, label, tip := m[0], m[1], m[2]
			on := func() bool { return cur() == id }
			b := ui.ButtonBase().Key("mode-"+id).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Label(label).Tooltip(tip)
			word := segItem(b, p, on)
			b.Style(style.Padding(0, 6))
			b.OnClick(func() {
				if !ui.Untrack(on) && u.app != nil {
					u.do(func() error { return u.app.setMode(id) })
				}
			}).Children(func() {
				ui.Row().Style(style.Gap(5), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(modeIcons[id]).Style(style.Width(12), style.Height(12), style.NoShrink(true),
						style.TextColor(func() style.Color {
							if on() {
								return p.ink
							}
							return p.mute
						})).AccessHidden(true)
					ctlWord(p, label, p.ink2, 500).Style(word, style.FontSize(textMeta), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
				})
			})
		}
	})
}

// takeoverNormal is the board's: the modes, the ways, 局域网 and 网关, the
// developer tools and where they download from, then what it leaves
// alone, the developer networks. A press on a row opens the cell at its
// section.
func (u *UI) takeoverNormal(p *pal) {
	dashed := func() {
		ui.Box().Style(style.Height(1), style.Margin(3, 0), style.BorderStyle(style.Dashed), style.BorderColor(p.hair), style.BorderWidth(1, 0, 0, 0))
	}
	openAt := func(key, sec string, body func()) {
		ui.ButtonBase().Key(key).Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.Justify(style.Start), style.Cursor(style.CursorPointer)).OnClick(func() {
			u.home.open("takeover", "")
			switch sec { // the list a row speaks of comes open
			case "tools":
				u.showTools()
			case "sources":
				u.hero.srcList.Set(true)
			case "lan": // 局域网 is the local port's row, among the ways
				sec = "ways"
			}
			u.hero.goSec.Set(sec)
		}).Children(body)
	}
	pad(14).Children(func() {
		// 开发者配置's fold is on the title's line, so that folded the cell
		// fits the board's last row, beside 流量.
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			boardKicker(p, "takeover", takeoverWord(), false)
			u.devFoldRow(p)
		})
		ui.Column().Style(style.Margin(-2, 0, 0, 0)).Children(func() {
			if onMobile {
				// No system proxy on a phone: taking over is the VPN, and
				// TUN how it carries the traffic, as the phone's own 主控.
				u.vpnTunRows(p)
			} else {
				u.wayLine(p)
			}
			u.modeLine(p)
			ui.Show(u.home.devOpen.Get, func() {
				dashed()
				if corePorts() {
					openAt("lan-rows", "lan", func() { u.lanSwitches(p) })
					dashed()
				}
				if !onMobile {
					openAt("tools-row", "tools", func() { u.toolsRow(p) })
					ui.Show(func() bool { return len(u.snap.Get().Sources) > 0 }, func() {
						openAt("sources-row", "sources", func() { u.sourcesRow(p) })
					})
					dashed()
				}
				openAt("dev-row", "dev", func() { u.devnetRow(p) })
			})
		})
	})
}

// devFoldRow is 开发者配置 on the board, folded under the modes and ways:
// what of it is on while folded, and a press that unfolds its rows there.
func (u *UI) devFoldRow(p *pal) {
	open := u.home.devOpen
	// What needs doing comes first, in warn, so folding hides no problem.
	warn := func() string {
		if onMobile {
			return ""
		}
		var w []string
		if n := len(toolsMissing(u.snap.Get().Tools)); n > 0 {
			en := "%d dev tools not on the proxy"
			if n == 1 {
				en = "%d dev tool not on the proxy"
			}
			w = append(w, fmt.Sprintf(i18n.T("%d 个开发工具未接入", en), n))
		}
		if down := sourcesDown(u.snap.Get().Sources); len(down) > 0 {
			w = append(w, sourcesLine(down))
		}
		return strings.Join(w, " · ")
	}
	summary := func() string {
		if open.Get() {
			return ""
		}
		if w := warn(); w != "" {
			return w
		}
		var on []string
		t := u.snap.Get().Takeover
		if corePorts() && t.Lan {
			on = append(on, lanWord())
		}
		if gatewaySupported() && u.gatewayShownOn() {
			on = append(on, gatewayWord())
		}
		if !u.shownSettings().DevOff {
			on = append(on, devnetWord())
		}
		if len(on) == 0 {
			return i18n.T("都没开", "None on")
		}
		return strings.Join(on, " · ")
	}
	ui.ButtonBase().Key("dev-fold").Label(devSetupWord()).Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Align(style.Center), style.Cursor(style.CursorPointer)).
		OnClick(func() { open.Update(func(o bool) bool { return !o }) }).Children(func() {
		ui.Spacer().Style(style.MinWidth(0))
		ui.Text(summary).Style(style.FontSize(textMeta), style.Shrink(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"),
			style.TextColor(func() style.Color {
				if !open.Get() && warn() != "" {
					return p.warn
				}
				return p.mute
			})).Tooltip(summary)
		ui.Text(devSetupWord()).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true), style.NoShrink(true))
		chevron(p.ink2, open.Get)
	})
}

// sideLine is what a row of the board's 接管 cell says, for sideRow.
type sideLine struct {
	lit, busy bool
	dot       style.Color
	text      string
}

// sideRow is sideSwitch following what line works out: made again when
// that changes.
func (u *UI) sideRow(p *pal, id, word string, line func() sideLine, sw func()) {
	ui.DynamicOn(line, func(l sideLine) { u.sideSwitch(p, id, word, l.lit, l.busy, l.dot, l.text, sw) })
}

// vpnTunRows is the way on a phone's or a tablet's board: TUN, the VPN, which is what
// 接管's switch turns on there (setTakeover), so with no switch of its own.
func (u *UI) vpnTunRows(p *pal) {
	u.sideRow(p, "tun", "TUN", func() sideLine {
		t := u.snap.Get().Takeover
		busy := u.pending("entry:tun") || u.pending("takeover")
		status, active := u.tunStatus()
		dot := p.faint
		switch {
		case !t.On && !busy:
			status = i18n.T("接管时建立 VPN，所有应用经过它", "Taking over sets up a VPN every app goes through")
		case active:
			dot = p.good
		case t.Tun.Status == "error" && !busy:
			dot = p.signal
		}
		return sideLine{t.On, busy, dot, status}
	}, func() {})
}

// toolsRow is the developer tools on the board: how many aren't brought
// onto the proxy, or that all are.
func (u *UI) toolsRow(p *pal) {
	u.sideRow(p, "tools", i18n.T("开发工具", "Dev tools"), func() sideLine {
		all := u.snap.Get().Tools
		n := len(toolsMissing(all))
		dot, text := p.good, fmt.Sprintf(i18n.T("%d 个都已接入", "All %d on the proxy"), len(all))
		switch {
		case len(all) == 0:
			dot, text = p.faint, i18n.T("没找到开发工具", "No developer tools found")
		case n > 0:
			dot, text = p.warn, fmt.Sprintf(i18n.T("%d 个未接入流量", "%d not on the proxy"), n)
		}
		return sideLine{n < len(all), false, dot, text}
	}, func() { rowChevron(p) })
}

// rowChevron is the mark of a row that opens rather than switches: as
// wide as a switch, so that the rows' states end in one line, and on the
// line of the state it follows.
func rowChevron(p *pal) {
	ui.Row().Style(style.Width(36), style.Height(20), style.Margin(10, 0, 0, 0), style.Justify(style.End), style.Align(style.Center)).Children(func() { chevronRight(p.ink2) })
}

// sourcesRow is where the tools download from, on the board: how many
// can't be reached, or that all can.
func (u *UI) sourcesRow(p *pal) {
	u.sideRow(p, "sources", i18n.T("下载源", "Sources"), func() sideLine {
		all := u.snap.Get().Sources
		if down := sourcesDown(all); len(down) > 0 {
			return sideLine{true, false, p.warn, sourcesLine(down)}
		}
		return sideLine{true, false, p.good, fmt.Sprintf(i18n.T("%d 个都能连上", "All %d reachable"), len(all))}
	}, func() { rowChevron(p) })
}

// devnetRow is the developer networks on the board, as 局域网's row: kept
// direct or not, how Tailscale is, and the switch.
func (u *UI) devnetRow(p *pal) {
	u.sideRow(p, "devnet", devnetWord(), func() sideLine {
		on := !u.shownSettings().DevOff
		dot, text := p.faint, u.devnetState()
		if on {
			dot = p.good
			f := u.devnetFacts()[0]
			text += " · " + f[0] + " " + f[1]
		}
		return sideLine{on, false, dot, text}
	}, func() { u.devnetSwitch(p) })
}

func (u *UI) takeoverCompact(p *pal, v string) {
	word := func() string {
		if names := u.entryNames(); len(names) > 0 {
			return strings.Join(names, " + ")
		}
		return i18n.T("未接管", "Not taken over")
	}
	// Who it is shared with, as it changes wherever it is turned.
	sub := func() string {
		var more []string
		if u.snap.Get().Takeover.Lan {
			more = append(more, lanWord())
		}
		if gatewaySupported() && u.gatewayShownOn() {
			more = append(more, gatewayWord())
		}
		if len(more) == 0 {
			return ""
		}
		return i18n.T("共享给 ", "Shared with ") + strings.Join(more, " · ")
	}
	u.compactWith(p, v, "takeover", takeoverWord(), nil, func(size float32) {
		disp(ui.Text(word), p).Style(style.FontSize(size), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
	}, nil, sub, nil)
}

// takeoverExpanded is the cell open, one page: the ways as cards with
// TUN's options, sharing with the LAN, the developer tools brought onto
// the proxy, the networks kept off it, and where the tools download from.
func (u *UI) takeoverExpanded(p *pal) {
	h := &u.hero
	u.detailHead(p, "takeover", takeoverWord(), func() {
		detailTitle(p, i18n.T("接管、共享与开发工具", "Takeover, sharing and dev tools"))
	}, func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(i18n.T("接管", "Takeover")).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.ink))
			appSwitch(p, func() bool { return u.snap.Get().Takeover.On }, func(on bool) {
				u.do(func() error { return u.app.setTakeover(on) })
			}).Label(i18n.T("接管", "Take over")).Disabled(func() bool { return u.pending("takeover") })
		})
	})
	// sec is a section, brought into view once laid out when the board
	// asked for it.
	sec := func(id string, body func()) {
		e := ui.Column().Key("sec-" + id).Children(body)
		eh := e.Size()
		ui.Watch(func() bool { return h.goSec.Get() == id && eh.Get().Height > 0 }, func(go_, _ bool) {
			if go_ {
				h.goSec.Set("")
				e.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Start, Animation: &ui.Smooth})
			}
		})
	}
	scrollShares(ui.ScrollView().Key("takeover-x").Style(style.Grow(1), style.Padding(14, paneX, 18, paneX)), func() {
		// The ways, each with its own switch; 局域网 is the local port's
		// row, so the board's row opens here too.
		sec("ways", func() { u.takeoverTable(p) })
		sec("tools", func() { u.toolsSection(p) })
		sec("dev", func() {
			kicker(p, i18n.T("不走代理的网络", "Kept off the proxy")).Style(style.Margin(22, 0, 0, 0))
			ui.DynamicOn(func() any { return u.shownSettings() }, func(s any) { u.devnetSection(p, s.(settings.Settings)) })
		})
		sec("sources", func() { u.sourcesSection(p) })
	})
}
