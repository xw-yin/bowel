package main

// A Bowel's code opened from outside: the phone's camera (or WeChat)
// scans the QR code another Bowel shows on its 附近的 Bowel page, a
// https://bowel.dev/s#<address> link (nearby.Link), and Android opens
// Bowel with it (mygo.json's android.appLinks). As in the Flutter app
// (nearbyOpenLink), Bowel asks who is there, then asks before sending
// this configuration to it.

import (
	"context"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nearby"
)

// nearbyLinkAsk is the Bowel a code named, waiting for the person.
type nearbyLinkAsk struct {
	open *ui.Signal[bool]
	// asked counts the codes asked about: the dialog's content is made
	// again for each (linkAsk's).
	asked *ui.Signal[int]
	to    nearby.Device
}

func newNearbyLinkAsk() nearbyLinkAsk {
	return nearbyLinkAsk{open: ui.NewSignal(false), asked: ui.NewSignal(0)}
}

// nearbyHello asks the Bowel at an address who it is; tests replace it.
var nearbyHello = nearby.Hello

// openNearbyLink asks the Bowel at addr who it is, then whether to send it
// this configuration. Any web page can open such a link, so nothing is
// sent until confirmed; a Bowel that doesn't answer is a toast, as in the
// Flutter app.
func (u *UI) openNearbyLink(addr string) {
	go func() {
		d, err := nearbyHello(context.Background(), addr)
		u.nearbyUpdate(func() { u.nearbyLinkHello(d, err) })
	}()
}

// nearbyLinkHello is the answer of the Bowel a code named. Main thread.
func (u *UI) nearbyLinkHello(d nearby.Device, err error) {
	if err != nil {
		u.setToast(err.Error())
		return
	}
	u.nearLink.to = d
	u.nearLink.asked.Set(u.nearLink.asked.Peek() + 1)
	u.nearLink.open.Set(true)
}

// nearbyLinkDialog asks before a code's link sends anything.
func (u *UI) nearbyLinkDialog(p *pal) {
	k := &u.nearLink
	ui.Dialog(k.open, func(panel ui.Element) {
		panel.Key("nearby-link-ask")
		ui.DynamicOn(k.asked.Get, func(int) { u.nearbyLinkAsked(p, panel, k.to) })
	})
}

// nearbyLinkAsked is nearbyLinkDialog's content for the Bowel to.
func (u *UI) nearbyLinkAsked(p *pal, panel ui.Element, to nearby.Device) {
	k := &u.nearLink
	dialogBox(panel, p, 420, func() {
		dialogTitle(p, fmt.Sprintf(i18n.T("把配置发给 %s？", "Send the configuration to %s?"), to.Name))
		// The address and the kind beside the name, which anyone can choose.
		ui.Text(nearbyKindWord(to.Kind)+" · "+to.Addr).Style(s.FontSize(textMeta), s.FontFeatures("tnum"), s.TextColor(p.mute))
		ui.Textf(i18n.T("订阅、规则和其他设置都会发过去，%s 确认后才会接收。", "Subscriptions, rules and the other settings all go; %s takes them once it confirms."), to.Name).Style(s.FontSize(textBody), s.TextColor(p.ink2))
		dialogFoot(func() {
			button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).Key("nearby-link-cancel").OnClick(func() { k.open.Set(false) })
			pill(p, i18n.T("发送", "Send"), true).Key("nearby-link-send").AutoFocus().OnClick(func() {
				k.open.Set(false)
				u.nearbySendTo(to, nearby.ViaQR)
			})
		})
	})
}
