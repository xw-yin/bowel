package main

// The ways of taking over in the open 开发者配置: each a row with what it
// is for, where it stands and its own switch, as the 接管方式 page had
// them: the system proxy, TUN, blocking STUN, the local port with the
// LAN, and the gateway.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// takeoverTable is the rows.
func (u *UI) takeoverTable(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	// Android has no system proxy: taking over is its VPN, which TUN
	// carries, and 接管's switch turns both (setTakeover); so the VPN
	// stands where the system proxy would, and TUN has no switch.
	if onAndroid {
		u.phoneVPNSection(c, p)
	} else {
		u.wayRow(c, p, "sys", i18n.T("系统代理", "System proxy"), i18n.T("浏览器和大多数应用", "Browsers and most apps"), func() {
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
			kv(c, p, [][2]string{{i18n.T("状态", "Status"), status}, {i18n.T("地址", "Address"), fmt.Sprintf("HTTP / HTTPS / SOCKS → 127.0.0.1:%d", t.Port)},
				{i18n.T("自检", "Self-check"), i18n.T("每 2 秒确认系统代理仍指向 Bowel", "Checks every 2 seconds that the system proxy still points at Bowel")}, {i18n.T("不走代理", "Bypass"), strings.Join(t.Bypass, ", ")}})
		}, func() {
			on := t.On && t.System.Wanted
			if toggle(c.Key("sys"), p, &on).Disabled(u.pending("entry:sys")).Changed() {
				u.do(func() error { return u.app.setSystemProxy(on) })
			}
		})
	}
	u.wayRow(c, p, "tun", "TUN", i18n.T("所有应用，包括不认系统代理的，比如 EA App", "All apps, including those that ignore the system proxy, such as EA App"), func() {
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
		rows := [][2]string{{i18n.T("状态", "Status"), status}, {i18n.T("协议栈", "Stack"), tunStackText(u.snap.Settings.TunStack)}, {"DNS", tunDNSText(u.snap.Settings)}}
		if tunAsks {
			note := tunAskNote()
			if t.Service.Running {
				note = i18n.T("服务模式运行中 · 启动 TUN 不再请求 UAC", "Service mode running · No UAC prompt on TUN start")
			}
			rows = append(rows, [2]string{i18n.T("授权", "Authorization"), note})
		}
		kv(c, p, rows)
		if t.Service.Supported {
			ui.Box(c).Height(10)
			u.tunServiceOpt(c, p, t.Service)
		}
	}, func() {
		if onAndroid {
			return
		}
		on := t.On && t.Tun.Wanted
		if toggle(c.Key("tun"), p, &on).Disabled(u.pending("entry:tun")).Changed() {
			u.do(func() error { return u.app.setTun(on) })
		}
	})
	u.stunSection(c, p, t.On && t.Tun.Wanted)
	section(c, p, i18n.T("本地端口", "Local port"), i18n.T("给手动配置的应用用", "For apps configured by hand"), func() {
		lan := i18n.T("不允许", "Not allowed")
		if t.Lan {
			lan = i18n.T("允许 · ", "Allowed · ") + t.LanAddr
		}
		kv(c, p, [][2]string{{i18n.T("混合端口", "Mixed port"), fmt.Sprintf(i18n.T("%d · HTTP 和 SOCKS5", "%d · HTTP and SOCKS5"), t.Port)}, {i18n.T("局域网", "LAN"), lan}})
	}, func() {
		on := t.Lan
		if toggle(c.Key("lan"), p, &on).Changed() {
			u.do(func() error { return u.app.setLan(on) })
		}
	})
	if !gatewaySupported() {
		return
	}
	u.wayRow(c, p, "gateway", i18n.T("网关", "Gateway"), i18n.T("局域网里的其他设备，把这台 Mac 当网关", "Other devices on the LAN, through this Mac as their gateway"), func() {
		_, status := u.gatewayStatus(p)
		rows := [][2]string{{i18n.T("状态", "Status"), status}}
		if !t.Gateway.Wanted {
			rows = append(rows, [2]string{i18n.T("作用", "What it does"), gatewayDesc()})
		}
		kv(c, p, rows)
		if u.gatewayShownOn() {
			ui.Column(c).Gap(6).Margin(8, 0, 0, 0).Children(func() {
				u.gwGuide(c, p)
				if t.Gateway.Firewall {
					gatewayTip(c, p, p.warn, firewallTip())
				}
			})
		}
	}, func() {
		ask := u.gw.ask
		u.gatewaySwitch(c, p, "gateway", u.toast)
		if u.gw.ask != "" && ask == "" { // off while devices have their addresses here: ask in the dialog
			u.gw.dialog, u.gw.askHere = true, true
		}
	})
}

// wayRow is a section whose title the board's word for the way lands
// on as the cell opens.
func (u *UI) wayRow(c *ui.Context, p *pal, id, title, sub string, content func(), control func()) {
	ui.Row(c).Gap(18).Padding(14, 0).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Width(180).Gap(3).Children(func() {
			u.share(c, entryMatch{id}, "entry:"+id, func(c *ui.Context) ui.Element {
				return disp(ui.Text(c, title), p).FontSize(18).FontWeight(700).TextColor(p.ink).NoWrap()
			}).AlignSelf(ui.Start)
			if sub != "" {
				ui.Text(c, sub).FontSize(11.5).TextColor(p.mute)
			}
		})
		ui.Column(c).Grow(1).Children(content)
		if control != nil {
			control()
		}
	})
}

// stunSection is the switch that blocks STUN (core.Options.BlockSTUN),
// under TUN: it is TUN that brings the browsers' UDP to the core's rules,
// so without it the switch can do nothing and is greyed out. It holds in
// rule mode alone (core.blocksSTUN).
func (u *UI) stunSection(c *ui.Context, p *pal, tun bool) {
	blocked := u.shownSettings().BlockSTUN
	section(c, p, i18n.T("禁用 STUN", "Block STUN"), i18n.T("拦下网页用来探测出口地址的 STUN 请求", "Blocks the STUN requests pages use to probe your exit address"), func() {
		status := i18n.T("未使用", "Not in use")
		switch {
		case !tun:
			status = i18n.T("需要 TUN", "Needs TUN")
		case blocked:
			status = i18n.T("生效中（仅规则模式）", "Active (rule mode only)")
		}
		kv(c, p, [][2]string{{i18n.T("状态", "Status"), status},
			{i18n.T("作用", "What it does"), i18n.T("拦常见的 STUN 域名和 UDP 端口，局域网、tailnet 除外；443 端口的 STUN 和 TCP 的 TURN 拦不到，当网关时只拦本机",
				"Blocks the common STUN names and UDP ports, except on the LAN and tailnet. STUN on 443 and TURN over TCP get through; as a gateway, only this machine")}})
	}, func() {
		on := blocked
		if toggle(c.Key("stun"), p, &on).Disabled(!tun).Label(i18n.T("禁用 STUN", "Block STUN")).Changed() {
			u.setOpt(func(s *settings.Settings) { s.BlockSTUN = on })
		}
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
