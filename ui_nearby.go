package main

// 附近的 Bowel in the windows: the settings page that sends this
// configuration and shows the code a phone scans to send here, and the
// dialog an offer brings up in the main window (app_nearby.go).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/configmerge"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nearby"
	"github.com/oboo/moho/internal/qr"
	"github.com/oboo/moho/internal/settings"
)

// nearbyUI is the page's state and the offer waiting here. Main thread.
type nearbyUI struct {
	searched  bool // a search was asked for, so the page doesn't start one
	searching *ui.Signal[bool]
	found     *ui.Signal[[]nearby.Device]
	// sending is the Bowel an offer of ours waits on; cancel withdraws it.
	sending *ui.Signal[*nearby.Device]
	cancel  context.CancelFunc
	// The code a phone scans, made again when the link changes (the TV's
	// page; the windows' makes it as the link changes).
	qrLink string
	qrBmp  *ui.Bitmap
	// ask is the offer someone sent here, nil while none waits.
	ask *ui.Signal[*nearbyAsk]
}

func newNearbyUI() nearbyUI {
	return nearbyUI{
		searching: ui.NewSignal(false),
		found:     ui.NewSignalFunc[[]nearby.Device](nil, slices.Equal),
		sending:   ui.NewSignal[*nearby.Device](nil),
		ask:       ui.NewSignal[*nearbyAsk](nil),
	}
}

// nearbyAsk is an offer someone sent here, waiting for the person: reply
// takes the answer, once.
type nearbyAsk struct {
	from     nearby.Device
	via      string
	sum      nearby.Summary
	mode     configmerge.Mode // the choice it opens with
	reply    chan nearby.Answer
	answered bool
}

// answer replies to the offer, the first time only. Main thread.
func (k *nearbyAsk) answer(a nearby.Answer) {
	if k.answered {
		return
	}
	k.answered = true
	select {
	case k.reply <- a:
	default:
	}
}

// nearbyUpdate runs fn on the main thread and redraws both windows.
func (u *UI) nearbyUpdate(fn func()) {
	run := func() { fn(); u.settingsRedraw() }
	if u.win != nil {
		u.win.Update(run)
		return
	}
	if u.app == nil { // tests
		run()
		return
	}
	mygo.RunOnMain(run)
}

// nearbySearch asks the network who is there.
func (u *UI) nearbySearch() {
	if u.near.searching.Peek() || u.app == nil {
		return
	}
	u.near.searched = true
	u.near.searching.Set(true)
	go func() {
		found := u.app.nearbyBrowse(context.Background(), 2500*time.Millisecond)
		u.nearbyUpdate(func() {
			u.near.found.Set(found)
			u.near.searching.Set(false)
		})
	}()
}

// nearbySendTo offers this configuration to d, and says what came of it.
func (u *UI) nearbySendTo(d nearby.Device, via string) {
	if u.near.sending.Peek() != nil || u.app == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.near.sending.Set(&d)
	u.near.cancel = cancel
	go func() {
		ans, err := u.app.nearbySend(ctx, d.Addr, via)
		cancel()
		u.nearbyUpdate(func() {
			u.near.sending.Set(nil)
			u.near.cancel = nil
			if msg := nearbyOutcome(d.Name, ans, err); msg != "" {
				u.setToast(msg)
			}
		})
	}()
}

// nearbyOutcome is what the sender is told; "" when they withdrew it.
func nearbyOutcome(name string, ans nearby.Answer, err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return ""
	case err != nil:
		return err.Error()
	case ans.Taken():
		return fmt.Sprintf(i18n.T("%s 已接收", "%s took it"), name)
	case ans == nearby.Busy:
		return fmt.Sprintf(i18n.T("%s 正在处理别的配置，稍后再发", "%s is answering another offer; send again later"), name)
	case ans == nearby.Expired:
		return fmt.Sprintf(i18n.T("%s 没有回应", "%s didn't answer"), name)
	}
	return fmt.Sprintf(i18n.T("%s 没有接收", "%s turned it down"), name)
}

// nearbySendAddr sends to an address typed: the Bowel there says who it is
// first.
func (u *UI) nearbySendAddr(addr string) {
	addr = strings.TrimSpace(addr)
	if addr == "" || u.near.sending.Peek() != nil {
		return
	}
	if !strings.Contains(addr, ":") || strings.Count(addr, ":") > 1 && !strings.HasPrefix(addr, "[") {
		addr = nearby.HostPort(addr, nearby.DefaultPort)
	}
	go func() {
		d, err := nearby.Hello(context.Background(), addr)
		u.nearbyUpdate(func() {
			if err != nil {
				u.setToast(err.Error())
				return
			}
			u.nearbySendTo(d, nearby.ViaList)
		})
	}()
}

func nearbyKindWord(kind string) string {
	switch kind {
	case nearby.KindMac:
		return "macOS"
	case nearby.KindWindows:
		return "Windows"
	case nearby.KindLinux:
		return "Linux"
	case nearby.KindIOS:
		return "iOS"
	case nearby.KindAndroid:
		return "Android"
	case nearby.KindTV:
		return "Android TV"
	}
	return "Bowel"
}

// nearbyNet is the network as the page's top right names it: the Wi-Fi's
// name, or the addresses' range where the system keeps the name. Followed
// as the settings are told something changed (settingsRedraw).
type nearbyNet struct{ kind, name string }

func (u *UI) nearbyNetNow() nearbyNet {
	u.settingsOutside()
	wifi, lan := nearbyNetwork()
	n := nearbyNet{"Wi-Fi", wifi}
	if wifi == "" {
		n = nearbyNet{i18n.T("局域网", "Network"), lan}
	}
	if n.name == "" {
		n = nearbyNet{i18n.T("没有连上局域网", "Not on a local network"), ""}
	}
	return n
}

// nearbyNetChip is the network, at the page's top right.
func (u *UI) nearbyNetChip(p *pal) {
	net := ui.NewMemo(u.nearbyNetNow)
	ui.Row().Style(style.Gap(7), style.Padding(5, 12), style.Radius(p.r(radiusPill)), style.Align(style.Center), style.Background(p.accent.Alpha(.16)), style.BorderWidth(1), style.BorderColor(p.accent.Alpha(.4))).Children(func() {
		ui.Text(func() string { return net.Get().kind }).Style(style.FontSize(textLabel), style.FontWeight(600), style.TextColor(p.mute), style.NoWrap(true))
		ui.Show(func() bool { return net.Get().name != "" }, func() {
			ui.Text(func() string { return net.Get().name }).Style(style.FontSize(textRow), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
		})
	})
}

func (u *UI) nearbySection(p *pal, _ settings.Settings) {
	n := &u.near
	sectionNote(p, i18n.T("把配置发给同一个局域网里的 Bowel，对方确认后接收。", "Send this configuration to a Bowel on the same network; it's taken once they confirm."))
	if !searching() && !n.searched {
		u.nearbySearch()
	}
	if !searching() {
		ui.Show(func() bool { return n.sending.Get() != nil }, func() {
			ui.Row().Key("nearby-sending").Style(style.Gap(10), style.Margin(12, 0, 0, 0), style.Padding(10, 13), style.Radius(p.r(radiusCard)), style.Align(style.Center), style.Background(p.warn.Alpha(.13))).Children(func() {
				shimmer(ui.Text(func() string {
					name := ""
					if d := n.sending.Get(); d != nil {
						name = d.Name
					}
					return fmt.Sprintf(i18n.T("已发给 %s，等对方确认", "Sent to %s, waiting for them to confirm"), name)
				}), true, p).Style(style.FontSize(textBody), style.Grow(1))
				btn(p, i18n.T("取消", "Cancel")).Key("nearby-cancel").OnClick(func() {
					if n.cancel != nil {
						n.cancel()
					}
				})
			})
		})
		head := style.Padding(20, 0, 2, 0)
		if onPad() { // as a group's heading (optGroup)
			head = style.Padding(space2, 0, space2, optCardX)
		}
		ui.Row().Style(head, style.Align(style.Center)).Children(func() {
			p.word(i18n.T("附近的 Bowel", "Nearby Bowels")).Style(style.FontSize(optSc().head), style.FontWeight(600), style.TextColor(p.mute), style.Grow(1))
			ui.DynamicOn(n.searching.Get, func(on bool) {
				label := i18n.T("搜索", "Search")
				if on {
					label = i18n.T("搜索中…", "Searching…")
				}
				btn(p, label).Key("nearby-search").OnClick(u.nearbySearch)
			})
		})
	}
	optGroup(p, "", func() {
		ui.For(n.found, func(d nearby.Device) string { return d.Addr }, func(d nearby.Device) {
			optRow(p, d.Name, nearbyKindWord(d.Kind)+" · "+d.Addr, func() {
				btn(p, i18n.T("发送配置", "Send configuration")).Key("nearby-send").
					Style(style.Opacity(func() float32 {
						if n.sending.Get() != nil {
							return .45
						}
						return 1
					})).
					OnClick(func() { u.nearbySendTo(d, nearby.ViaList) })
			})
		})
		if !searching() {
			ui.Show(func() bool { return len(n.found.Get()) == 0 && !n.searching.Get() }, func() {
				ui.Text(i18n.T("没有找到。对方要开着 Bowel，并连在同一个网络。", "None found. The other device needs Bowel open, on the same network.")).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.Padding(10, 0))
			})
		}
	})
	optGroup(p, "", func() {
		optRow(p, i18n.T("直接输入地址", "Send to an address"), i18n.T("没搜到时，填对方 Bowel 的局域网地址", "When it isn't found: the other Bowel's address on this network"), func() {
			f := u.set.field("nearby-addr")
			send := func() { u.nearbySendAddr(f.text.Peek()) }
			ctlField(ui.TextInput(f.text).Placeholder("192.168.1.x").OnSubmit(send).Key("nearby-addr").Label(i18n.T("地址", "Address")), p, ctlM).
				Style(style.Width(150))
			button(p, i18n.T("发送", "Send"), ctlPlain, ctlM).Key("nearby-addr-send").OnClick(send)
		})
	})

	if !searching() {
		optGroup(p, i18n.T("扫码发给我", "Scan to send here"), func() {
			// The code is made anew as the link changes: the address moves
			// with the network.
			link := func() string { u.settingsOutside(); return nearbyLink() }
			ui.Row().Style(style.Gap(16), style.Padding(12, 0), style.Align(style.Center), style.BorderColor(p.hair2), ruleB(p)).Children(func() {
				ui.DynamicOn(link, func(link string) {
					if link == "" {
						return
					}
					code, err := qr.Encode(link)
					if err != nil {
						return
					}
					bmp := ui.NewBitmap(code).Pixelated()
					ui.Box().Key("nearby-qr").Style(style.Width(116), style.Height(116), style.NoShrink(true), style.Radius(p.r(radiusBox)), style.Background(style.Hex("#ffffff")), style.Padding(6)).Children(func() {
						ui.Image(bmp).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(i18n.T("二维码", "QR code"))
					})
				})
				ui.Column().Style(style.Gap(3), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					ui.Text(i18n.T("用装了 Bowel 的手机扫码", "Scan with a phone that has Bowel")).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.ink))
					ui.Text(phoneSays(i18n.T("相机、微信扫一扫都可以。手机的配置会发到这台电脑，这里确认后才接收。", "The camera or WeChat will do. The phone's configuration comes here, and is taken once you confirm."))).Style(style.FontSize(textMeta), style.TextColor(p.mute))
				})
			})
		})
	}

	optGroup(p, "", func() {
		optRow(p, phoneSays(i18n.T("这台电脑的名字", "This computer's name")), i18n.T("附近的 Bowel 看到的", "What the Bowels nearby see"), func() {
			name := func() string {
				if n := u.shownSettings().Nearby.Name; n != "" {
					return n
				}
				return computerName()
			}
			u.optText(p, "nearby-name", i18n.T("名字", "Name"), name, 200, func(v string) {
				if u.app != nil {
					u.do(func() error { return u.app.setNearbyName(v) })
				}
			})
		})
	})
}

// nearbyDialog asks about an offer: who sends it, what it holds, merge or
// overwrite. Closing it turns the offer down; another offer in its place
// too (the sender gave up on it, app_nearby.go, and takes nothing).
func (u *UI) nearbyDialog(p *pal) {
	ui.Watch(u.near.ask.Get, func(_, was *nearbyAsk) {
		if was != nil {
			was.answer(nearby.Reject) // nothing when it was answered
		}
	})
	ui.DialogFor(u.near.ask, func(k *nearbyAsk, panel ui.Element) {
		panel.Key("nearby-ask")
		mode := ui.NewSignal(k.mode)
		answer := func(a nearby.Answer) {
			k.answer(a)
			u.near.ask.Set(nil)
		}
		dialogBox(panel, p, 440, func() {
			// The address beside the name, which anyone can choose.
			ui.Row().Style(style.Gap(8), style.Align(style.Baseline)).Children(func() {
				ui.Text(k.from.Name).Style(style.FontSize(textSection), style.FontWeight(600), style.TextColor(p.ink), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				ui.Text(k.from.Addr).Style(style.FontSize(textMeta), style.FontFeatures("tnum"), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
			})
			sub := i18n.T("想把配置发给你", "wants to send you its configuration")
			if k.via == nearby.ViaQR {
				sub = i18n.T("扫了你的码，想把配置发给你", "scanned your code and wants to send you its configuration")
			}
			ui.Text(nearbyKindWord(k.from.Kind)+" · "+sub).Style(style.FontSize(textBody), style.TextColor(p.ink2))
			ui.Column().Style(style.Margin(4, 0, 0, 0), style.Radius(p.r(radiusCard)), style.BorderWidth(1), style.BorderColor(p.hair)).Children(func() {
				line := func(key, val string) {
					ui.Row().Style(style.Padding(6, 11), style.Gap(10), style.BorderColor(p.hair2), ruleB(p)).Children(func() {
						ui.Text(key).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.Grow(1))
						ui.Text(val).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(p.ink))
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
			ui.Text(i18n.T("你的端口、TUN、局域网共享这些本机设置不会变。", "Your ports, TUN, LAN sharing and the rest of this machine's own settings stay.")).Style(style.FontSize(textMeta), style.TextColor(p.mute))
			ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
				choice := func(m configmerge.Mode, title, desc string) {
					on := func() bool { return mode.Get() == m }
					ui.ButtonBase().Key("nearby-mode-"+string(m)).Label(title).
						Style(style.Direction(style.Vertical), style.Align(style.Start), style.Gap(3), style.Grow(1), style.Basis(0), style.Padding(10, 12), style.Radius(p.r(radiusCard)), style.BorderWidth(1), style.BorderColor(p.hair),
							style.When(on, chosenBox(p))).
						OnClick(func() { mode.Set(m) }).Children(func() {
						ui.Text(title).Style(style.FontSize(textRow), style.FontWeight(600), style.TextColor(p.ink))
						ui.Text(desc).Style(style.FontSize(textLabel), style.TextColor(p.mute))
					})
				}
				choice(configmerge.Compatible, i18n.T("合并", "Merge"), i18n.T("只添加你没有的订阅，你原来的都不动", "Adds only the subscriptions you lack; nothing of yours changes"))
				choice(configmerge.Overwrite, i18n.T("覆盖", "Overwrite"), i18n.T("换成对方的配置，可以在「备份与恢复」撤销", "Takes theirs instead; undo it under Backup & restore"))
			})
			dialogFoot(func() {
				button(p, i18n.T("拒绝", "Decline"), ctlPlain, ctlM).Key("nearby-decline").OnClick(func() { answer(nearby.Reject) })
				pill(p, i18n.T("接收", "Accept"), true).Key("nearby-accept").OnClick(func() {
					if mode.Peek() == configmerge.Overwrite {
						answer(nearby.Overwrite)
					} else {
						answer(nearby.Merge)
					}
				})
			})
		})
	})
}
