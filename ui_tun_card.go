package main

// 接管范围 in the expanded hero: the system proxy's row, and TUN's card
// with its options, as prototype/home-v11.html draws them (.tunc).

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// takeoverSections are the ways of taking over, in the expanded hero:
// the system proxy, and TUN's card with what blocks STUN under it.
func (u *UI) takeoverSections(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	ui.Column(c.Key("takeover")).Children(func() {
		section(c, p, i18n.T("系统代理", "System proxy"), i18n.T("浏览器和大多数应用", "Browsers and most apps"), func() {
			// The switch says whether it is on, and its address and
			// bypass list are settings; only what needs a look is said.
			status := ""
			switch {
			case u.pending("entry:sys"):
				status = i18n.T("正在应用…", "Applying…")
			case t.System.Status == "hijacked":
				status = i18n.T("被其他程序改掉了 · ", "Changed by another app · ") + t.System.Detail
			case t.System.Status == "error":
				status = i18n.T("接管失败 · ", "Takeover failed · ") + t.System.Detail
			}
			if status != "" {
				st := ui.Text(c, status).FontSize(12).TextColor(p.mute).Margin(4, 0, 0, 0)
				if t.System.Status != "" && !u.pending("entry:sys") {
					st.TextColor(p.signal)
				}
			}
		}, func() {
			on := t.On && t.System.Wanted
			if toggle(c.Key("sys"), p, &on).Disabled(u.pending("entry:sys")).Changed() {
				u.do(func() error { return u.app.setSystemProxy(on) })
			}
		})
		ui.Box(c).Height(14)
		u.tunCard(c, p)
	})
}

// tunStatus is what TUN's card says of TUN, and whether it is at work.
func (u *UI) tunStatus() (string, bool) {
	t := u.snap.Takeover
	switch {
	case t.Tun.Asking:
		return tunAskWait(), false
	case u.pending("entry:tun") && t.Tun.Status == "install":
		if onAndroid { // nothing is installed: Android asks to allow the VPN
			return i18n.T("正在建立 VPN，请在系统弹窗中允许…", "Setting up the VPN; allow it in the system dialog…"), false
		}
		return i18n.T("正在安装，请在系统弹窗中确认…", "Installing; confirm in the system dialog…"), false
	case u.pending("entry:tun"):
		return i18n.T("正在应用…", "Applying…"), false
	case t.Tun.Status == "on":
		s := i18n.T("生效中", "Active")
		if t.Tun.Detail != "" {
			s += " · " + t.Tun.Detail
		}
		return s, true
	case t.Tun.Status == "install":
		if t.Tun.Detail != "" { // the last attempt stopped half way
			return t.Tun.Detail, false
		}
		return tunInstallHint(), false
	case t.Tun.Status == "error":
		return t.Tun.Detail, false
	}
	return i18n.T("未使用", "Not in use"), false
}

// tunCard is TUN: its switch and status; while it is off, what goes
// round Bowel without it; then its options, which can be set before it
// is on. They write the settings the settings window's TUN and DNS pages
// do, through the same setOpt.
func (u *UI) tunCard(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	s := u.shownSettings()
	tunWanted := t.On && t.Tun.Wanted
	ui.Column(c.Key("tun-card")).Padding(12, 14).Radius(p.r(11)).Background(p.card).Border(1, p.hair).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			u.share(c, entryMatch{"tun"}, "entry:tun", func(c *ui.Context) ui.Element {
				return disp(ui.Text(c, "TUN"), p).FontSize(16).FontWeight(800).TextColor(p.ink).NoWrap()
			}).Shrink(0)
			status, active := u.tunStatus()
			st := ui.Text(c, status).FontSize(12).TextColor(p.mute).Grow(1).Shrink(1).MinWidth(0)
			if active {
				st.TextColor(p.good)
			} else if t.Tun.Status == "error" && !u.pending("entry:tun") {
				st.TextColor(p.signal)
			}
			on := tunWanted
			if toggle(c.Key("tun"), p, &on).Label(i18n.T("使用 TUN", "Use TUN")).Disabled(u.pending("entry:tun")).Shrink(0).Changed() {
				u.do(func() error { return u.app.setTun(on) })
			}
		})
		if tunAsks && !t.Service.Running {
			ui.Text(c, tunAskNote()).FontSize(11.5).TextColor(p.mute).Margin(6, 0, 0, 0)
		}
		ui.Column(c).Gap(10).Margin(12, 0, 0, 0).Padding(12, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).Children(func() {
			if t.Service.Supported {
				u.tunServiceOpt(c, p, t.Service)
			}
			u.tunStackOpt(c, p, s)
			u.tunDNSOpt(c, p, s)
			u.stunOpt(c, p, s, tunWanted)
			u.strictRouteOpt(c, p, s)
		})
	})
}

func tunServiceStatusText(p *pal, svc ServiceView, compact bool) (string, ui.Color) {
	switch {
	case !svc.Installed:
		if compact {
			return i18n.T("未安装", "Not installed"), p.mute
		}
		return i18n.T("未安装 · 每次启动 TUN 弹 UAC", "Not installed · UAC prompt on each TUN start"), p.mute
	case !svc.Running:
		if compact {
			return i18n.T("未运行", "Stopped"), p.warn
		}
		return i18n.T("已安装但未运行", "Installed, not running"), p.warn
	case svc.Stale:
		if compact {
			return i18n.T("需要更新", "Update available"), p.warn
		}
		return i18n.T("运行中 · 需要更新", "Running · Update available"), p.warn
	default:
		if compact {
			return i18n.T("运行中", "Running"), p.good
		}
		return i18n.T("运行中 · 免 UAC", "Running · No UAC prompt"), p.good
	}
}

func (u *UI) tunServiceButtons(c *ui.Context, p *pal, svc ServiceView, prefix string) {
	busy := u.pending("tun-service")
	switch {
	case !svc.Installed:
		busyButton(c.Key(prefix+"-install"), p, i18n.T("安装服务", "Install"), i18n.T("正在安装…", "Installing…"), ctlPrimary, ctlS, busy).OnClick(func() {
			if u.app != nil {
				u.do(u.app.installTunService)
			}
		})
	case !svc.Running:
		busyButton(c.Key(prefix+"-start"), p, i18n.T("启动", "Start"), i18n.T("正在启动…", "Starting…"), ctlPrimary, ctlS, busy).OnClick(func() {
			if u.app != nil {
				u.do(u.app.installTunService)
			}
		})
		busyButton(c.Key(prefix+"-uninstall"), p, i18n.T("卸载", "Uninstall"), i18n.T("正在卸载…", "Uninstalling…"), ctlPlain, ctlS, busy).OnClick(func() {
			if u.app != nil {
				u.do(u.app.uninstallTunService)
			}
		})
	case svc.Stale:
		busyButton(c.Key(prefix+"-update"), p, i18n.T("更新服务", "Update"), i18n.T("正在更新…", "Updating…"), ctlPrimary, ctlS, busy).OnClick(func() {
			if u.app != nil {
				u.do(u.app.installTunService)
			}
		})
		busyButton(c.Key(prefix+"-uninstall"), p, i18n.T("卸载", "Uninstall"), i18n.T("正在卸载…", "Uninstalling…"), ctlPlain, ctlS, busy).OnClick(func() {
			if u.app != nil {
				u.do(u.app.uninstallTunService)
			}
		})
	default:
		busyButton(c.Key(prefix+"-uninstall"), p, i18n.T("卸载服务", "Uninstall"), i18n.T("正在卸载…", "Uninstalling…"), ctlPlain, ctlS, busy).OnClick(func() {
			if u.app != nil {
				u.do(u.app.uninstallTunService)
			}
		})
	}
}

func (u *UI) tunServiceOpt(c *ui.Context, p *pal, svc ServiceView) {
	tunOpt(c, p, i18n.T("服务模式", "Service"), func() {
		status, stCol := tunServiceStatusText(p, svc, false)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, status).FontSize(12).TextColor(stCol).Grow(1).Shrink(1).MinWidth(0)
			u.tunServiceButtons(c, p, svc, "tun-svc")
		})
		if !svc.Running {
			tunOptNote(c, p, i18n.T(`安装一次后启动 TUN 不再弹 UAC；自用建议将 %ProgramData%\bowel\tun 加入 Defender 排除项`, `Install once to start TUN without UAC prompts; consider adding %ProgramData%\bowel\tun to Defender exclusions`))
		}
	})
}

// tunOpt is a row of TUN's options: a name, then the control and what is
// said under it.
func tunOpt(c *ui.Context, p *pal, name string, body func()) {
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Text(c, name).FontSize(12).TextColor(p.mute).Width(64).Shrink(0).Margin(3, 0, 0, 0)
		ui.Column(c).Gap(4).Grow(1).Shrink(1).MinWidth(0).Children(body)
	})
}

// tunOptNote is the small text under an option's control.
func tunOptNote(c *ui.Context, p *pal, s string) ui.Element {
	return ui.Text(c, s).FontSize(11.5).TextColor(p.mute)
}

// tunStackLabels are core.TunStacks as the card's segments name them.
var tunStackLabels = map[string]string{"mixed": "mixed", "gvisor": "gVisor", "system": "system", "mips": "mips"}

// tunStackOpt is the stack, one of core.TunStacks.
func (u *UI) tunStackOpt(c *ui.Context, p *pal, s settings.Settings) {
	tunOpt(c, p, i18n.T("协议栈", "Stack"), func() {
		labels := make([]string, len(core.TunStacks))
		for i, v := range core.TunStacks {
			labels[i] = tunStackLabels[v]
		}
		sel := max(0, slices.Index(core.TunStacks, s.TunStack))
		// Four segments run past a phone's card: there it is a choice in a
		// sheet, as in 设置 → TUN.
		var changed bool
		if onPhone(c) {
			changed = optSeg(c, p, "tun-stack", i18n.T("协议栈", "Stack"), &sel, labels)
		} else {
			changed = actSeg(c.Key("tun-stack"), p, &sel, labels).AlignSelf(ui.Start).Changed()
		}
		if changed && core.TunStacks[sel] != s.TunStack {
			v := core.TunStacks[sel]
			u.setOpt(func(s *settings.Settings) { s.TunStack = v })
		}
	})
}

// tunDNSModes are the DNS modes the card offers, as core.DNSModes:
// fake-ip, and redir-host, which answers with the real IP.
var tunDNSModes = []string{"fake-ip", "redir-host"}

// tunDNSOpt is the DNS mode. Gateway mode answers with fake-ip whatever
// the setting says (core.Build), so while it holds the choice shows
// fake-ip and can't be changed.
func (u *UI) tunDNSOpt(c *ui.Context, p *pal, s settings.Settings) {
	tunOpt(c, p, "DNS", func() {
		mode := s.DNSMode
		if s.Gateway {
			mode = "fake-ip"
		}
		sel := max(0, slices.Index(tunDNSModes, mode))
		seg := actSeg(c.Key("tun-dns"), p, &sel, []string{"fake-ip", i18n.T("真实 IP", "Real IP")}).AlignSelf(ui.Start).Disabled(s.Gateway)
		if seg.Changed() && !s.Gateway && tunDNSModes[sel] != s.DNSMode {
			v := tunDNSModes[sel]
			u.setOpt(func(s *settings.Settings) { s.DNSMode = v })
		}
		if s.Gateway {
			tunOptNote(c, p, i18n.T("当网关时总是 fake-ip", "Always fake-ip while a gateway"))
		}
	})
}

// stunOpt is the switch that blocks STUN (core.Options.BlockSTUN). It is
// TUN that brings the browsers' UDP to the core's rules, so without it
// the switch can do nothing and is greyed out. It holds in rule mode
// alone (core.blocksSTUN).
func (u *UI) stunOpt(c *ui.Context, p *pal, s settings.Settings, tun bool) {
	tunOpt(c, p, i18n.T("禁用 STUN", "Block STUN"), func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			on := s.BlockSTUN
			if toggle(c.Key("stun"), p, &on).Disabled(!tun).Label(i18n.T("禁用 STUN", "Block STUN")).Shrink(0).Changed() {
				u.setOpt(func(s *settings.Settings) { s.BlockSTUN = on })
			}
			status := i18n.T("未使用", "Not in use")
			switch {
			case !tun:
				status = i18n.T("需要 TUN", "Needs TUN")
			case s.BlockSTUN:
				status = i18n.T("生效中（仅规则模式）", "Active (rule mode only)")
			}
			ui.Text(c, status).
				FontSize(12).TextColor(p.ink2).Grow(1).Shrink(1).MinWidth(0)
		})
	})
}

// strictRouteForced says whether TUN's core takes strict-route whatever
// the setting says: where taking over the system's DNS fences the other
// servers with the firewall (dnsFenced).
func strictRouteForced(s settings.Settings) bool {
	return osDNS.firewall && !s.TunKeepDNS && len(s.DNSHijack) > 0
}

// strictRouteOpt is strict route (core.Options.StrictRoute), the switch
// the settings window's TUN page has too.
func (u *UI) strictRouteOpt(c *ui.Context, p *pal, s settings.Settings) {
	tunOpt(c, p, i18n.T("严格路由", "Strict route"), func() {
		forced := strictRouteForced(s)
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			on := s.StrictRoute || forced
			if toggle(c.Key("strict"), p, &on).Disabled(forced).Label(i18n.T("严格路由", "Strict route")).Shrink(0).Changed() && !forced {
				u.setOpt(func(s *settings.Settings) { s.StrictRoute = on })
			}
			ui.Text(c, i18n.T("可能影响访问局域网", "May affect reaching the LAN")).
				FontSize(12).TextColor(p.ink2).Grow(1).Shrink(1).MinWidth(0)
		})
		if forced {
			tunOptNote(c, p, i18n.T("接管系统 DNS 开着，总是开启", "Always on while Bowel takes over the system's DNS"))
		}
	})
}
