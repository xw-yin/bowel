package main

// 附近的 Bowel on a TV, for a remote: in 设置, the Bowels found on the
// network, OK on one sends this configuration there; the code a phone
// scans to send here; and, when one sends here, a dialog of the TV's own
// that asks merge or overwrite, take it or not. Typing (an address, this
// TV's name) is done in 全部设置 › 附近的 Bowel, the desktop's section
// (nearbySection). The sending and the answering are the desktop's
// (ui_nearby.go, app_nearby.go).

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/configmerge"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nearby"
	"github.com/oboo/moho/internal/qr"
)

// The state of 附近的 Bowel the TV reads, kept by ui_nearby.go: the TV's
// pages read it only through these, followed where that file keeps it in
// signals.
func (u *UI) tvNearFound() []nearby.Device  { return u.near.found.Get() }
func (u *UI) tvNearSearching() bool         { return u.near.searching.Get() }
func (u *UI) tvNearSending() *nearby.Device { return u.near.sending.Get() }

// tvNearAsk is the offer waiting here, nil while none does.
func (u *UI) tvNearAsk() *nearbyAsk { return u.near.ask.Get() }

// tvNearAnswer answers the offer waiting here, once.
func (u *UI) tvNearAnswer(a nearby.Answer) {
	if k := u.near.ask.Peek(); k != nil {
		k.answer(a) // before the Set: the window's Watch turns down what is let go unanswered
		u.near.ask.Set(nil)
	}
}

// tvNearby is 设置's part for 附近的 Bowel.
func (u *UI) tvNearby(p *pal) {
	if !u.near.searched {
		u.nearbySearch()
	}
	tvSection(p, i18n.T("附近的 Bowel", "Nearby Bowels"))
	ui.Text(i18n.T("把这台电视的配置发给同一个网络里的 Bowel，对方确认后接收。", "Send this TV's configuration to a Bowel on the same network; it's taken once they confirm.")).
		Style(style.FontSize(tvSmall), tvInk(p, p.mute), style.Margin(0, 0, 12, 4))
	ui.For(u.tvNearFound, func(d nearby.Device) string { return d.ID }, func(d nearby.Device) {
		u.tvNearRow(p, d)
	})
	searching := u.tvNearSearching
	ui.Show(func() bool { return len(u.tvNearFound()) == 0 }, func() {
		tvLine(p).Style(style.Margin(0, 0, 10, 0)).Children(func() {
			say := func() string {
				if searching() {
					return i18n.T("正在搜索…", "Searching…")
				}
				return i18n.T("没有找到。对方要开着 Bowel，并连在同一个网络。", "None found. The other device needs Bowel open, on the same network.")
			}
			tvShimmer(ui.Text(say).Style(style.FontSize(tvSmall+1), tvInk(p, p.mute)), searching)
		})
	})
	again := func() string {
		if searching() {
			return i18n.T("搜索中…", "Searching…")
		}
		return i18n.T("重新搜索", "Search again")
	}
	b := u.tvRow("tv-near-search", p, "").Label(again).OnClick(u.nearbySearch)
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			tvShimmer(p.wordOf(again).Style(style.FontSize(tvBody+1), style.FontWeight(700), tvInk(p, p.ink)), searching)
			ui.Text(i18n.T("没找到时，在全部设置 › 附近的 Bowel 里可以直接填对方的地址", "Not listed? All settings › Nearby takes its address")).Style(style.FontSize(tvSmall), tvInk(p, p.mute), style.SingleLine(true), style.Ellipsis("…"))
		})
	})
	b = u.tvRow("tv-near-code", p, i18n.T("扫码发给这台电视", "Scan to send to this TV")).OnClick(func() {
		s := u.tvs()
		s.nearFrom = "tv-near-code"
		s.nearCode.Set(true)
	})
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			p.word(i18n.T("扫码发给这台电视", "Scan to send to this TV")).Style(style.FontSize(tvBody+1), style.FontWeight(700), tvInk(p, p.ink))
			ui.Text(i18n.T("用装了 Bowel 的手机扫码，手机的配置会发到这里", "A phone with Bowel scans it, and sends its configuration here")).Style(style.FontSize(tvSmall), tvInk(p, p.mute), style.SingleLine(true), style.Ellipsis("…"))
		})
		ui.Text(i18n.T("打开", "Open")).Style(style.FontSize(tvSmall+1), style.FontWeight(600), tvInk(p, p.ink2), style.NoWrap(true), style.NoShrink(true))
	})
	tvLine(p).Style(style.Margin(0, 0, 10, 0)).Children(func() {
		ui.Text(i18n.T("这台电视的名字", "This TV's name")).Style(style.FontSize(tvSmall+1), tvInk(p, p.mute), style.Grow(1))
		ui.Text(func() string {
			if name := u.shownSettings().Nearby.Name; name != "" {
				return name
			}
			return computerName()
		}).Style(style.FontSize(tvSmall+1), style.FontWeight(600), tvInk(p, p.ink), style.NoWrap(true))
	})
}

// tvNearRow is Bowel d found nearby: OK sends it this configuration, or
// withdraws the offer waiting on it.
func (u *UI) tvNearRow(p *pal, d nearby.Device) {
	waiting := func() bool { s := u.tvNearSending(); return s != nil && s.ID == d.ID }
	other := func() bool { return u.tvNearSending() != nil && !waiting() }
	b := u.tvRow("tv-near:"+d.ID, p, "").Label(func() string {
		if waiting() {
			return d.Name + " · " + i18n.T("取消发送", "Cancel")
		}
		return d.Name + " · " + i18n.T("发送配置", "Send configuration")
	}).OnClick(func() {
		switch {
		case ui.Untrack(waiting):
			if u.near.cancel != nil {
				u.near.cancel()
			}
		case ui.Untrack(u.tvNearSending) == nil:
			u.nearbySendTo(d, nearby.ViaList)
		}
	})
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			p.word(d.Name).Style(style.FontSize(tvBody+1), style.FontWeight(700), tvInk(p, p.ink), style.SingleLine(true), style.Ellipsis("…"))
			sub := func() string {
				if waiting() {
					return i18n.T("已发送，等对方确认 · 按确定取消", "Sent, waiting for them to confirm · OK cancels")
				}
				return nearbyKindWord(d.Kind) + " · " + d.Addr
			}
			tvShimmer(ui.Text(sub).Style(style.FontSize(tvSmall), tvInk(p, p.mute), style.SingleLine(true), style.Ellipsis("…")), waiting)
		})
		ui.Text(func() string {
			if waiting() {
				return i18n.T("取消", "Cancel")
			}
			return i18n.T("发送", "Send")
		}).Style(style.FontSize(tvSmall+1), style.FontWeight(600), style.NoWrap(true), style.NoShrink(true), tvInk(p, func() style.Color {
			if other() {
				return p.faint
			}
			return p.ink2
		}))
	})
}

// tvNearbyCode is the code a phone scans to send here, over the page.
func (u *UI) tvNearbyCode(p *pal) {
	s := u.tvs()
	shut := func() {
		s.nearCode.Set(false)
		u.tvFocusBack(s.nearFrom)
	}
	tvDialog(p, "tv-near-code-box", s.nearCode.Get, shut, func() {
		// Made as it opens, for the link then.
		n := &u.near
		link := nearbyLink()
		if link != n.qrLink {
			n.qrLink, n.qrBmp = link, nil
			if link != "" {
				if code, err := qr.Encode(link); err == nil {
					n.qrBmp = ui.NewBitmap(code).Pixelated()
				}
			}
		}
		ui.Row().Style(style.Gap(30), style.Align(style.Center)).Children(func() {
			// Black on white in either skin, as scanners expect.
			ui.Box().Style(style.Width(260), style.Height(260), style.NoShrink(true), style.Padding(12), style.Radius(p.r(radiusLarge)), style.Background(style.Hex("#ffffff"))).Children(func() {
				if n.qrBmp != nil {
					ui.Image(n.qrBmp).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(i18n.T("二维码", "QR code"))
				}
			})
			ui.Column().Style(style.Gap(12), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				disp(ui.Text(i18n.T("扫码发给这台电视", "Scan to send to this TV")), p).Style(style.FontSize(tvHead), style.FontWeight(700), tvInk(p, p.ink))
				ui.Text(i18n.T("用装了 Bowel 的手机扫码，相机、微信扫一扫都可以。手机的配置会发到这台电视，这里确认后才接收。", "Scan with a phone that has Bowel: the camera or WeChat will do. The phone's configuration comes to this TV, and is taken once you confirm here.")).
					Style(style.FontSize(tvSmall), style.LineHeight(leadText), tvInk(p, p.mute))
				if link == "" {
					ui.Text(i18n.T("没有连上局域网", "Not on a local network")).Style(style.FontSize(tvSmall+1), style.FontWeight(600), tvInk(p, p.signal))
				} else {
					ui.Text(nearbyLinkAddr(link)).Style(style.FontSize(tvBody+2), style.FontWeight(700), style.FontFeatures("tnum"), tvInk(p, p.ink), style.Padding(8, 12), style.Radius(p.r(radiusCard)), style.Background(p.card))
				}
			})
		})
		ui.Row().Style(style.Gap(12)).Children(func() {
			ui.Spacer()
			tvDialogButton(p, "tv-near-close", i18n.T("关闭", "Close"), false, shut).AutoFocus()
		})
	})
}

// nearbyLinkAddr is the address a code's link holds, as a person reads it.
func nearbyLinkAddr(link string) string {
	if a, ok := nearby.ParseLink(link); ok {
		return a
	}
	return link
}

// tvNearbyAsk asks about an offer sent here, for a remote: who sends it
// and what it holds, merge or overwrite, take it or not. Back declines.
func (u *UI) tvNearbyAsk(p *pal) {
	tvDialog(p, "tv-near-ask", func() bool { return u.tvNearAsk() != nil }, func() { u.tvNearAnswer(nearby.Reject) }, func() {
		// Made as it opens, for the offer then.
		k := ui.Untrack(u.tvNearAsk)
		if k == nil {
			return
		}
		mode := ui.NewSignal(k.mode)
		ui.Column().Style(style.Gap(4)).Children(func() {
			// The address beside the name, which anyone can choose.
			ui.Row().Style(style.Gap(14), style.Align(style.Baseline)).Children(func() {
				disp(ui.Text(k.from.Name), p).Style(style.FontSize(tvHead), style.FontWeight(700), tvInk(p, p.ink), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				ui.Text(k.from.Addr).Style(style.FontSize(tvSmall), style.FontFeatures("tnum"), tvInk(p, p.mute), style.NoWrap(true), style.NoShrink(true))
			})
			sub := i18n.T("想把配置发给你", "wants to send you its configuration")
			if k.via == nearby.ViaQR {
				sub = i18n.T("扫了你的码，想把配置发给你", "scanned your code and wants to send you its configuration")
			}
			ui.Text(nearbyKindWord(k.from.Kind)+" · "+sub).Style(style.FontSize(tvSmall+1), tvInk(p, p.ink2))
		})
		// What it holds, as the desktop's dialog lists it.
		ui.Column().Children(func() {
			line := func(key, val string) {
				ui.Row().Style(style.Padding(10, 2), style.Gap(10), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
					ui.Text(key).Style(style.FontSize(tvSmall+1), tvInk(p, p.mute), style.Grow(1))
					ui.Text(val).Style(style.FontSize(tvSmall+1), style.FontWeight(600), tvInk(p, p.ink))
				})
			}
			sum := k.sum
			subs := fmt.Sprintf(i18n.T("%d 个", "%d"), len(sum.Providers))
			if sum.New > 0 {
				subs += fmt.Sprintf(i18n.T(" · %d 个你没有", " · %d new to you"), sum.New)
			}
			line(i18n.T("订阅", "Subscriptions"), subs)
			line(i18n.T("规则", "Rules"), fmt.Sprintf(i18n.T("%d 条", "%d"), sum.Rules))
			line(i18n.T("规则集", "Rule sets"), fmt.Sprintf(i18n.T("%d 个", "%d"), sum.RuleSets))
			line(i18n.T("其他设置", "Other settings"), i18n.T("DNS、嗅探、外观等", "DNS, sniffing, looks…"))
		})
		ui.Text(i18n.T("你的端口、TUN、局域网共享这些本机设置不会变。", "Your ports, TUN, LAN sharing and the rest of this machine's own settings stay.")).Style(style.FontSize(tvSmall), tvInk(p, p.mute))
		// Up from the buttons lands on the choice made (the radio group's
		// checked one).
		ui.Row().Key("tv-near-modes").Role(ui.RoleRadioGroup).Label(i18n.T("接收方式", "How to take it")).FocusGroup(ui.Horizontal).Style(style.Gap(14)).Children(func() {
			choice := func(m configmerge.Mode, title, desc string) {
				on := func() bool { return mode.Get() == m }
				key := "tv-near-mode:" + string(m)
				b := ui.ButtonBase().Key(key).Style(style.Direction(style.Vertical), style.Align(style.Start), style.Gap(4), style.Grow(1), style.Basis(0), style.Padding(14, 18), style.Radius(p.r(tvCardR)),
					style.BorderWidth(1), style.BorderColor(p.hair2), style.When(on, style.Background(p.card), style.BorderColor(style.Transparent))).
					Role(ui.RoleRadio).Checked(on).Label(title).OnClick(func() { mode.Set(m) })
				tvFocusRoom(b, p)
				b.Children(func() {
					ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
						p.word(title).Style(style.FontSize(tvBody+1), style.FontWeight(700), tvInk(p, p.ink))
						ui.Show(on, func() {
							ui.Box().Style(style.Width(8), style.Height(8), style.Radius(radiusTag), style.Background(p.accentLine), style.NoShrink(true))
						})
					})
					ui.Text(desc).Style(style.FontSize(tvSmall), tvInk(p, p.mute))
				})
			}
			choice(configmerge.Compatible, i18n.T("合并", "Merge"), i18n.T("只添加你没有的订阅，你原来的都不动", "Adds only the subscriptions you lack; nothing of yours changes"))
			choice(configmerge.Overwrite, i18n.T("覆盖", "Overwrite"), i18n.T("换成对方的配置，可以在「备份与恢复」撤销", "Takes theirs instead; undo it under Backup & restore"))
		})
		// Down from the choices lands on 接收, the step after choosing: 拒绝
		// is out of the group's way in (TabStop false). The offer comes
		// unasked, so it opens on 拒绝: a stray OK takes nothing.
		ui.Row().Key("tv-near-buttons").FocusGroup(ui.Horizontal).Style(style.Gap(12)).Children(func() {
			ui.Spacer()
			tvDialogButton(p, "tv-near-no", i18n.T("拒绝", "Decline"), false, func() { u.tvNearAnswer(nearby.Reject) }).TabStop(false).AutoFocus()
			tvDialogButton(p, "tv-near-yes", i18n.T("接收", "Accept"), true, func() {
				if mode.Peek() == configmerge.Overwrite {
					u.tvNearAnswer(nearby.Overwrite)
				} else {
					u.tvNearAnswer(nearby.Merge)
				}
			})
		})
	})
}

// tvDialog is a TV's dialog: a card in the middle over the page dimmed,
// while open says so; back closes it with shut.
func tvDialog(p *pal, key string, open func() bool, shut func(), body func()) {
	ui.Show(open, func() {
		// In an overlay, as Modal wants: the remote's arrows stay in it.
		ui.Overlay(func() {
			ui.Box().Key(key+"-scrim").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(0, 0, 0, .6)), style.Align(style.Center), style.Justify(style.Center),
				ui.Animate(&tvFade), style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0))).Modal().
				Children(func() {
					escAway(shut)
					ui.Column().Key(key).Style(style.Width(780), style.Padding(30, 34), style.Gap(20), style.Radius(p.r(tvDialogR)), style.Background(p.paper), style.BorderWidth(1), style.BorderColor(p.hair2),
						ui.Animate(&tvSlide), style.Enter(style.Y(24), style.Scale(.96), style.Opacity(0))).
						Children(body)
				})
		})
	})
}

// tvDialogButton is a dialog's button; main is the one it is for, on the
// theme color.
func tvDialogButton(p *pal, key, label string, main bool, do func()) ui.Element {
	bg, col := p.card, p.ink
	if main {
		bg, col = p.accent, p.onAccent
	}
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Height(48), style.Padding(0, 28), style.Radius(radiusPill), style.Align(style.Center), style.Background(bg)).Label(label).OnClick(do)
	tvFocusRoom(b, p)
	b.Children(func() {
		p.word(label).Style(style.FontSize(tvBody-1), style.FontWeight(700), tvInk(p, col), style.NoWrap(true))
	})
	return b
}
