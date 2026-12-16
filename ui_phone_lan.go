package main

// The LAN cards as the phone's 主控 shows them (ui_phone_cells.go): the
// desktop moved these into 接管's 开发者配置 (ui_takeover_table.go).

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// lanCards are 允许局域网连接 and 网关模式, side by side, with what both
// need under them.
func (u *UI) lanCards(p *pal) {
	card := func(key, title, sub string, sw func(), body func()) {
		cardFrame(ui.Column().Key(key), p).Style(s.Gap(8), s.Padding(14, 16), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				disp(ui.Text(title), p).Style(s.FontSize(phoneTextBody), s.FontWeight(600), s.TextColor(p.ink), s.Grow(1))
				sw()
			})
			ui.Text(sub).Style(s.FontSize(phoneTextLabel), s.TextColor(p.mute))
			ui.Box().Style(s.Height(1), s.Margin(1, 0), s.BorderStyle(s.Dashed), s.BorderColor(p.hair), s.BorderWidth(1, 0, 0, 0))
			body()
		})
	}
	ui.Row().Key("lan-cards").Style(s.Gap(12), s.Align(s.Start), s.Margin(0, 0, 14, 0)).Children(func() {
		card("lan-card", i18n.T("允许局域网连接", "Allow LAN connections"), phoneSays(i18n.T("设备手动把代理设成这台 Mac", "Devices set this Mac as their proxy by hand")), func() {
			lan := func() bool { return u.snap.Get().Takeover.Lan }
			on := ui.NewSignal(ui.Untrack(lan))
			ui.Watch(lan, func(v, _ bool) { on.Set(v) })
			toggle(p, on).Key("lan").Label(i18n.T("允许局域网连接", "Allow LAN connections")).OnChange(func() {
				if v := on.Peek(); u.app != nil && v != ui.Untrack(lan) {
					u.do(func() error { return u.app.setLan(v) })
				}
			})
		}, func() { u.lanBody(p) })
		if !gatewaySupported() {
			return
		}
		card("gw-card", i18n.T("网关模式", "Gateway mode"), phoneSays(i18n.T("设备不用设代理，网关和 DNS 指向这台 Mac", "Devices set no proxy: their gateway and DNS point at this Mac")), func() {
			// Off while devices have their addresses here, it asks in the
			// automatic step's dialog (gwAutoDialog).
			u.gatewaySwitchAsk(p, "gateway", u.toast)
		}, func() { u.gwBody(p) })
	})
	if !gatewaySupported() {
		return
	}
	// The firewall stands in the way of both: its note under them.
	ui.Show(func() bool { return u.gatewayShownOn() && u.snap.Get().Takeover.Gateway.Firewall }, func() {
		ui.Column().Key("lan-fw").Style(s.Margin(-4, 0, 14, 0)).Children(func() { gatewayTip(p, p.warn, firewallTip()) })
	})
	u.gwAutoDialog(p)
}

// lanShown is what 允许局域网连接's card shows, made again as it changes.
type lanShown struct {
	on         bool
	addr       string
	port       int
	user, pass string
	login      bool
}

// lanBody is 允许局域网连接's card: on, the address to fill in; off, the
// port this Mac alone uses.
func (u *UI) lanBody(p *pal) {
	ui.DynamicOn(func() lanShown {
		t := u.snap.Get().Takeover
		v := lanShown{on: t.Lan, addr: t.LanAddr, port: t.Port}
		if onAndroid {
			v.user, v.pass, v.login = lanLoginOf(u.shownSettings())
		}
		return v
	}, func(v lanShown) {
		if !v.on {
			ui.Textf("%s %d", i18n.T("本地端口", "Local port"), v.port).Style(s.FontSize(phoneTextLabel), s.TextColor(p.mute))
			return
		}
		ui.Column().Style(s.Gap(3)).Children(func() {
			if v.addr == "" {
				ui.Text(phoneSays(i18n.T("这台 Mac 还没有局域网地址：先连上 Wi‑Fi 或网线。", "This Mac has no LAN address yet: connect it to Wi‑Fi or a cable first."))).Style(s.FontSize(phoneTextLabel), s.TextColor(p.mute))
				return
			}
			copyLine(p, "lan-copy", "", v.addr, u.toast)
			ui.Textf(i18n.T("端口 %d · HTTP 和 SOCKS5 用同一个端口", "Port %d · HTTP and SOCKS5 share one port"), v.port).Style(s.FontSize(phoneTextLabel), s.TextColor(p.mute))
			if !onAndroid {
				return
			}
			// A phone shares only with a login (droidlock.go): the devices fill it in.
			if !v.login {
				ui.Text(i18n.T("没有认证，还没共享：在设置 › 入站 › 认证里加一个用户名:密码", "No login, so not shared yet: add a user:password under Settings › Inbound › Authentication")).Style(s.FontSize(phoneTextLabel), s.TextColor(p.warn))
				return
			}
			copyLine(p, "lan-user", i18n.T("用户名", "User"), v.user, u.toast)
			copyLine(p, "lan-pass", i18n.T("密码", "Password"), v.pass, u.toast)
		})
	})
}

// gwBody is 网关模式's card on a phone's 局域网 page: where it stands, and
// on, gwGuide's address, warnings and automatic step.
func (u *UI) gwBody(p *pal) {
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(p.r(radiusPill)), s.NoShrink(true), s.Background(func() s.Color {
			dot, _ := u.gatewayStatus(p)
			return dot
		}))
		ui.Text(func() string {
			_, status := u.gatewayStatus(p)
			return status
		}).Style(s.FontSize(phoneTextLabel), s.TextColor(p.ink2), s.Shrink(1), s.MinWidth(0))
	})
	ui.Show(u.gatewayShownOn, func() { u.gwGuide(p) })
}
