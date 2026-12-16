package main

// The ways of taking over in the open 开发者配置: each a row with what it
// is for, where it stands and its own switch, as the 接管方式 page had
// them: the system proxy, TUN, blocking STUN, the local port with the
// LAN, and the gateway.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// takeoverTable is the rows.
func (u *UI) takeoverTable(p *pal) {
	u.takeoverWays(p)
	u.takeoverShare(p)
}

// takeoverWays are the ways of taking over, each with its own switch and
// what it has to set.
func (u *UI) takeoverWays(p *pal) {
	tk := func() Takeover { return u.snap.Get().Takeover }
	// A phone's system has no system proxy: taking over is its VPN, which
	// TUN carries, and 接管's switch turns both (setTakeover); so the VPN
	// stands where the system proxy would, and TUN has no switch.
	if onMobile {
		u.phoneVPNSection(p)
	} else {
		u.wayRow(p, "sys", i18n.T("系统代理", "System proxy"), i18n.T("浏览器和大多数应用", "Browsers and most apps"), func() {
			kvOf(p, func() [][2]string {
				t := tk()
				status := i18n.T("未使用", "Not in use")
				switch {
				case u.pending("entry:sys"):
					status = i18n.T("正在应用…", "Applying…")
				case t.System.Status == "on":
					status = i18n.T("生效中", "Active")
					if t.System.Detail != "" {
						status += " · " + t.System.Detail
					}
				case t.System.Status == "hijacked":
					status = i18n.T("被其他程序改掉了 · ", "Changed by another app · ") + t.System.Detail
				case t.System.Status == "error":
					status = i18n.T("接管失败 · ", "Takeover failed · ") + t.System.Detail
				}
				return [][2]string{{i18n.T("状态", "Status"), status}, {i18n.T("地址", "Address"), fmt.Sprintf("HTTP / HTTPS / SOCKS → 127.0.0.1:%d", t.Port)},
					{i18n.T("自检", "Self-check"), i18n.T("每 2 秒确认系统代理仍指向 Bowel", "Checks every 2 seconds that the system proxy still points at Bowel")}, {i18n.T("不走代理", "Bypass"), strings.Join(t.Bypass, ", ")}}
			})
		}, func() {
			appSwitch(p, func() bool { t := tk(); return t.On && t.System.Wanted }, func(on bool) {
				u.do(func() error { return u.app.setSystemProxy(on) })
			}).Disabled(func() bool { return u.pending("entry:sys") })
		})
	}
	tunOn := func() bool { t := tk(); return t.On && t.Tun.Wanted }
	tunSub := i18n.T("所有应用，包括不认系统代理的，比如 EA App", "All apps, including those that ignore the system proxy, such as EA App")
	if onMobile { // no system proxy for an app to ignore: TUN is how the VPN carries them all
		tunSub = i18n.T("VPN 靠它承载所有应用的流量", "How the VPN carries every app's traffic")
	}
	u.wayRow(p, "tun", "TUN", tunSub, func() {
		kvOf(p, func() [][2]string {
			t := tk()
			status := i18n.T("未使用", "Not in use")
			switch {
			case t.Tun.Asking:
				status = tunAskWait()
			case u.pending("entry:tun") && t.Tun.Status == "install":
				status = i18n.T("正在安装，请在系统弹窗中确认…", "Installing; confirm in the system dialog…")
			case u.pending("entry:tun"):
				status = i18n.T("正在应用…", "Applying…")
			case t.Tun.Status == "on":
				status = i18n.T("生效中", "Active")
				if t.Tun.Detail != "" {
					status += " · " + t.Tun.Detail
				}
			case t.Tun.Status == "install":
				status = tunInstallHint()
				if t.Tun.Detail != "" { // the last attempt stopped half way
					status = t.Tun.Detail
				}
			case t.Tun.Status == "error":
				status = t.Tun.Detail
			}
			st := u.snap.Get().Settings
			rows := [][2]string{{i18n.T("状态", "Status"), status}, {i18n.T("协议栈", "Stack"), tunStackText(st.TunStack)}, {"DNS", tunDNSText(st)}}
			if tunAsks {
				note := tunAskNote()
				if t.Service.Running {
					note = i18n.T("服务模式运行中 · 启动 TUN 不再请求 UAC", "Service mode running · No UAC prompt on TUN start")
				}
				rows = append(rows, [2]string{i18n.T("授权", "Authorization"), note})
			}
			return rows
		})
		ui.DynamicOn(func() ServiceView { return u.snap.Get().Takeover.Service }, func(svc ServiceView) {
			if !svc.Supported {
				return
			}
			ui.Box().Style(style.Height(10))
			u.tunServiceOpt(p, svc)
		})
	}, func() {
		if onMobile {
			return
		}
		appSwitch(p, tunOn, func(on bool) {
			u.do(func() error { return u.app.setTun(on) })
		}).Disabled(func() bool { return u.pending("entry:tun") })
	})
	u.stunSection(p, tunOn)
}

// takeoverShare is the local port, opened to the LAN or not, and the
// gateway.
func (u *UI) takeoverShare(p *pal) {
	tk := func() Takeover { return u.snap.Get().Takeover }
	if !corePorts() {
		return // iOS: no port, nor a gateway
	}
	section(p, i18n.T("本地端口", "Local port"), i18n.T("给手动配置的应用用", "For apps configured by hand"), func() {
		kvOf(p, func() [][2]string {
			t := tk()
			lan := i18n.T("不允许", "Not allowed")
			if t.Lan {
				lan = i18n.T("允许 · ", "Allowed · ") + t.LanAddr
			}
			return [][2]string{{i18n.T("混合端口", "Mixed port"), fmt.Sprintf(i18n.T("%d · HTTP 和 SOCKS5", "%d · HTTP and SOCKS5"), t.Port)}, {i18n.T("局域网", "LAN"), lan}}
		})
	}, func() {
		appSwitch(p, func() bool { return tk().Lan }, func(on bool) {
			u.do(func() error { return u.app.setLan(on) })
		})
	})
	if !gatewaySupported() {
		return
	}
	u.wayRow(p, "gateway", i18n.T("网关", "Gateway"), i18n.T("局域网里的其他设备，把这台 Mac 当网关", "Other devices on the LAN, through this Mac as their gateway"), func() {
		kvOf(p, func() [][2]string {
			_, status := u.gatewayStatus(p)
			rows := [][2]string{{i18n.T("状态", "Status"), status}}
			if !tk().Gateway.Wanted {
				rows = append(rows, [2]string{i18n.T("作用", "What it does"), gatewayDesc()})
			}
			return rows
		})
		ui.Show(u.gatewayShownOn, func() {
			ui.Column().Style(style.Gap(6), style.Margin(8, 0, 0, 0)).Children(func() {
				u.gwGuide(p)
				ui.Show(func() bool { return tk().Gateway.Firewall }, func() {
					gatewayTip(p, p.warn, firewallTip())
				})
			})
		})
	}, func() {
		// Turned off while devices have their addresses here, the switch
		// asks in the dialog, which gatewaySwitchAsk opens.
		u.gatewaySwitchAsk(p, "gateway", u.toast)
	})
}

// kvOf is kv following rows: made again when they change.
func kvOf(p *pal, rows func() [][2]string) {
	ui.DynamicOn(func() any { return rows() }, func(r any) { kv(p, r.([][2]string)) })
}

// wayRow is a section whose title the board's word for the way lands
// on as the cell opens.
func (u *UI) wayRow(p *pal, id, title, sub string, content func(), control func()) {
	ui.Row().Style(style.Gap(18), style.Padding(14, 0), style.BorderColor(p.hair2), style.Align(style.Start), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Column().Style(style.Width(180), style.Gap(3)).Children(func() {
			u.share(entryMatch{id}, "entry:"+id, func() ui.Element {
				return disp(ui.Text(title), p).Style(style.FontSize(textSection), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
			}).Style(style.AlignSelf(style.Start))
			if sub != "" {
				ui.Text(sub).Style(style.FontSize(textMeta), style.TextColor(p.mute))
			}
		})
		ui.Column().Style(style.Grow(1)).Children(content)
		if control != nil {
			control()
		}
	})
}

// stunSection is the switch that blocks STUN (core.Options.BlockSTUN),
// under TUN: it is TUN that brings the browsers' UDP to the core's rules,
// so without it the switch can do nothing and is greyed out. It holds in
// rule mode alone (core.blocksSTUN).
func (u *UI) stunSection(p *pal, tun func() bool) {
	blocked := func() bool { return u.shownSettings().BlockSTUN }
	section(p, i18n.T("禁用 STUN", "Block STUN"), i18n.T("拦下网页用来探测出口地址的 STUN 请求", "Blocks the STUN requests pages use to probe your exit address"), func() {
		kvOf(p, func() [][2]string {
			return [][2]string{{i18n.T("状态", "Status"), stunWord(tun(), blocked())},
				{i18n.T("作用", "What it does"), i18n.T("拦常见的 STUN 域名和 UDP 端口，局域网、tailnet 除外；443 端口的 STUN 和 TCP 的 TURN 拦不到，当网关时只拦本机",
					"Blocks the common STUN names and UDP ports, except on the LAN and tailnet. STUN on 443 and TURN over TCP get through; as a gateway, only this machine")}}
		})
	}, func() {
		appSwitch(p, blocked, func(on bool) {
			u.setOpt(func(s *settings.Settings) { s.BlockSTUN = on })
		}).Disabled(func() bool { return !tun() }).Label(i18n.T("禁用 STUN", "Block STUN"))
	})
}

// tunStackText is the TUN stack in use (core.TunStacks), with what it is.
func tunStackText(stack string) string {
	switch stack {
	case "mixed":
		return i18n.T("mixed（TCP 用 system，UDP 用 gVisor）", "mixed (system for TCP, gVisor for UDP)")
	case "system":
		return i18n.T("system（系统协议栈）", "system (the system's own stack)")
	case "gvisor":
		return i18n.T("gVisor（用户态协议栈）", "gVisor (userspace stack)")
	case "mips":
		return i18n.T("mips（内核自己的协议栈）", "mips (the core's own stack)")
	}
	return stack
}

// tunDNSText is what TUN does with DNS: which queries it takes, and how
// the core answers them. Gateway mode answers with fake-ip whatever the
// setting says, as core.Build does.
func tunDNSText(s settings.Settings) string {
	mode := s.DNSMode
	if s.Gateway {
		mode = "fake-ip"
	}
	hijack := i18n.T("劫持 ", "Hijacks ") + strings.Join(s.DNSHijack, ", ")
	switch {
	case len(s.DNSHijack) == 0:
		hijack = i18n.T("不劫持", "No hijack")
	case !slices.ContainsFunc(s.DNSHijack, func(h string) bool {
		h = strings.TrimPrefix(strings.TrimPrefix(h, "tcp://"), "udp://")
		return h != "any:53" && h != "0.0.0.0:53"
	}):
		hijack = i18n.T("劫持 53 端口", "Hijacks port 53")
	}
	return hijack + " · " + mode
}
