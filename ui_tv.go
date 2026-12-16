package main

// Setting a TV up from a phone (docs/guide/android.md, TV boxes): the TV
// shows a QR code and an address, served by a linkReceiver (tvreceive.go),
// which a phone's browser opens to send a link, or, from 设置, to edit the
// settings that take typing (tvreceive_settings.go). The Flutter app's
// ReceivePanel (mobile/flutter/lib/pages/receive.dart).
//
// Where it is: on a TV, the empty Provider page shows it from the start
// (从手机添加第一个 Provider), the add bar has 从手机发送链接 once there are
// providers, and 设置 starts with 手机 › 在手机上设置. On an Android phone or
// tablet that is not a TV it is under 更多添加方式 (the scan menu on a
// tablet's add bar), and the first run's card has it on Android. The
// desktop has none of it.
//
// It runs only while it is shown: closing it, leaving the page or the app
// stops it, as do a link added, its time running out (5 minutes waiting
// for a link, 10 unused for the settings) and too many wrong requests.

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/qr"
	"github.com/oboo/moho/internal/settings"
)

// tvRecv is a receive panel's state: the one shown, inline or in a dialog.
type tvRecv struct {
	r        *linkReceiver
	settings bool // the settings page, not the one link field
	inline   bool // on the empty Provider page, not in a dialog
	starting bool
	noNet    bool
	failed   string
	bmp      *ui.Bitmap
	// open is whether the dialog is up.
	open *ui.Signal[bool]
	// rev counts the changes of the fields above and of the receiver's
	// state, and the seconds of its countdown: what shows them reads it.
	rev *ui.Signal[int]
}

// tvState is the UI's; there is one window.
var tvState = map[*UI]*tvRecv{}

func (u *UI) tv() *tvRecv {
	t := tvState[u]
	if t == nil {
		t = &tvRecv{open: ui.NewSignal(false), rev: ui.NewSignal(0)}
		tvState[u] = t
	}
	return t
}

// changed has what shows t read it again.
func (t *tvRecv) changed() { t.rev.Set(t.rev.Peek() + 1) }

// tvReceiveTimeout and tvSettingsTimeout are how long a receiver waits: for
// a link, from when it starts; for the settings page, from its last use.
var (
	tvReceiveTimeout  = 5 * time.Minute
	tvSettingsTimeout = 10 * time.Minute
)

// tvLAN is where a receiver listens: lanIPv4, but in tests.
var tvLAN = lanIPv4

// tvOpen shows the dialog that takes a link from a phone, or with settings
// the one whose page sets the device up.
func (u *UI) tvOpen(settings bool) {
	t := u.tv()
	u.tvStart(settings, false)
	t.open.Set(true)
}

// tvStart starts a receiver anew, stopping the one before.
func (u *UI) tvStart(settings, inline bool) {
	t := u.tv()
	defer t.changed()
	t.drop()
	t.settings, t.inline = settings, inline
	t.starting, t.noNet, t.failed, t.bmp = true, false, "", nil
	host := tvLAN()
	t.starting = false
	if host == "" {
		t.noNet = true
		return
	}
	var r *linkReceiver
	if settings {
		r = newLinkReceiver(nil, newPhonePanel(u.app), tvSettingsTimeout)
	} else {
		r = newLinkReceiver(u.app.recvAddLink, nil, tvReceiveTimeout)
	}
	// On the server's goroutines: the window hears it on its own. A test's
	// UI, with no window, sees it with the next second's tick (tvTicker).
	r.changed = func() {
		if u.win != nil {
			u.win.Update(t.changed)
		}
	}
	addr, err := r.start(host)
	if err != nil {
		t.failed = err.Error()
		return
	}
	t.r = r
	if code, err := qr.Encode(addr); err == nil {
		t.bmp = ui.NewBitmap(code).Pixelated()
	}
}

// drop stops the receiver, if any.
func (t *tvRecv) drop() {
	if t.r != nil {
		t.r.stop(recvClosed)
		t.r = nil
	}
	t.bmp = nil
	t.changed()
}

// live says whether the receiver listens, followed.
func (t *tvRecv) live() bool {
	t.rev.Get()
	return t.r != nil && t.r.state().Listening
}

// tvTicker counts the seconds while the component calling it lasts, for
// the countdown, and stops the receiver once the app is in the background.
func (u *UI) tvTicker(t *tvRecv) {
	c := ui.Current()
	var stop func()
	var tick func()
	tick = func() {
		if t.r != nil && t.r.state().Listening && u.app != nil && u.app.away.Load() {
			t.r.stop(recvClosed)
		}
		t.changed()
		stop = c.After(time.Second, tick)
	}
	stop = c.After(time.Second, tick)
	ui.OnCleanup(func() { stop() })
}

// tvFrame is the receive dialog over the window, and its upkeep: from
// ui.go's window, once.
func (u *UI) tvFrame(p *pal) {
	t := u.tv()
	if tvMode() {
		tvSettingsOnce(u)
	}
	// Added: nothing more to do here.
	ui.Watch(func() bool { t.rev.Get(); return t.r != nil && t.r.state().End == recvAdded }, func(added, _ bool) {
		if added {
			t.open.Set(false)
		}
	})
	// Closed: the address stops working, and on a TV the focus goes back
	// to the row it was opened from.
	ui.Watch(t.open.Get, func(open, was bool) {
		if open || !was || t.inline {
			return
		}
		t.drop()
		if tvNative() {
			u.tvFocusBack(u.tvs().recvFrom)
		}
	})
	title := func() string {
		t.rev.Get()
		if t.settings {
			return i18n.T("在手机上设置", "Set up from a phone")
		}
		return i18n.T("从手机发送链接", "Send a link from a phone")
	}
	if tvNative() {
		u.tvRecvView(p, title) // the TV's own (ui_tv_shell.go)
		return
	}
	// A phone's too: its sheet (phoneSheet) still keeps whether it is open
	// in a bool, which a view that runs once doesn't follow.
	w := float32(560)
	if tvMode() { // larger words (tvPanel), and the address on one line
		w = 680
	}
	ui.Dialog(t.open, func(panel ui.Element) {
		panel.Key("tv-recv")
		u.tvTicker(t)
		dialogBox(panel, p, w, func() {
			ui.Text(title).Style(style.FontSize(18), style.FontWeight(700), tvInk(p, p.ink))
			u.tvPanel(p, false)
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.Spacer()
				ui.Show(t.again, func() {
					u.provBtn(p, i18n.T("重新开始", "Start again"), false).Key("tv-again").OnClick(func() { u.tvStart(t.settings, false) })
				})
				u.provBtn(p, i18n.T("关闭", "Close"), false).Key("tv-close").OnClick(func() { t.open.Set(false) })
			})
		})
	})
}

// again is whether 重新开始 is offered: the receiver stopped. Followed.
func (t *tvRecv) again() bool {
	t.rev.Get()
	if t.starting {
		return false
	}
	if t.r == nil {
		return true
	}
	st := t.r.state()
	return !st.Listening && !st.Adding
}

// status is the line under the address, and whether it says something
// went wrong. Followed.
func (t *tvRecv) status() (string, bool) {
	t.rev.Get()
	switch {
	case t.starting:
		return i18n.T("正在准备", "Getting ready"), false
	case t.noNet:
		return i18n.T("这台设备没有连上 Wi-Fi 或有线网络", "This device isn't on Wi-Fi or a wired network"), true
	case t.failed != "":
		return t.failed, true
	case t.r == nil:
		return i18n.T("已停止", "Stopped"), true
	}
	st := t.r.state()
	left := max(0, int(time.Until(st.StopsAt).Seconds()))
	clock := fmt.Sprintf("%d:%02d", left/60, left%60)
	switch {
	case st.Adding && t.settings:
		return i18n.T("正在保存", "Saving"), false
	case st.Adding:
		return i18n.T("正在添加", "Adding"), false
	case st.Listening && t.settings:
		wait := fmt.Sprintf(i18n.T("%s 内没有操作就停止", "Stops after %s unused"), clock)
		if st.LastMsg != "" {
			return st.LastMsg + "\n" + wait, st.LastErr != ""
		}
		return wait, false
	case st.Listening:
		wait := fmt.Sprintf(i18n.T("等待发送，%s 后停止", "Waiting. Stops in %s"), clock)
		if st.LastErr != "" {
			return fmt.Sprintf(i18n.T("没有添加：%s", "Not added: %s"), st.LastErr) + "\n" + wait, true
		}
		return wait, false
	}
	switch st.End {
	case recvTimeout:
		return i18n.T("已超时，这个地址不再可用", "Timed out. This address no longer works."), true
	case recvLocked:
		return i18n.T("错误的访问太多，已停止", "Too many wrong requests, so it stopped"), true
	}
	return i18n.T("已停止", "Stopped"), true
}

// statusText is status's line, for a binding.
func (t *tvRecv) statusText() string {
	msg, _ := t.status()
	return msg
}

// statusColor is status's color: the signal color when it went wrong.
func (t *tvRecv) statusColor(p *pal) func() style.Color {
	return func() style.Color {
		if _, bad := t.status(); bad {
			return p.signal
		}
		return p.ink2
	}
}

// code is the receiver's QR code, size DIPs square, black on white in
// either theme, as scanners expect; blank while it doesn't listen.
func (t *tvRecv) code(p *pal, size, pad, radius float32) ui.Element {
	return ui.Box().Key("tv-code").Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Padding(pad), style.Radius(p.r(radius)), style.Background(style.Hex("#ffffff"))).Children(func() {
		ui.DynamicOn(func() *ui.Bitmap {
			if !t.live() {
				return nil
			}
			return t.bmp
		}, func(bmp *ui.Bitmap) {
			if bmp != nil {
				ui.Image(bmp).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(i18n.T("二维码", "QR code"))
			}
		})
	})
}

// url is the address the receiver listens on, "" while it doesn't.
// Followed.
func (t *tvRecv) url() string {
	if !t.live() {
		return ""
	}
	return t.r.state().URL
}

// say is what to do with the code. Followed.
func (t *tvRecv) say() string {
	t.rev.Get()
	if t.settings {
		return i18n.T("用手机扫描二维码，或在浏览器里打开这个地址，就能在手机上添加 Provider、规则和规则集，改主题色、内核选项等要打字的设置。手机要和这台设备在同一个网络。", "Scan the code with a phone, or open this address in its browser, to add Providers, rules and rule sets there, and change the theme color, core options and the other settings that take typing. The phone must be on the same network as this device.")
	}
	return i18n.T("用手机扫描二维码，或在浏览器里打开这个地址，粘贴链接后发送。手机要和这台设备在同一个网络。", "Scan the code with a phone, or open this address in its browser, then paste the link and send it. The phone must be on the same network as this device.")
}

// tvPanel is the code beside what to do with it, the address and how it
// stands; side by side where it is wide, as on a TV.
func (u *UI) tvPanel(p *pal, inline bool) {
	c := ui.Current()
	t := u.tv()
	code := func() { t.code(p, 200, 8, 12) }
	say, url := float32(13), float32(16) // a phone's
	if tvMode() {                        // a TV's, read from afar
		say, url = tvSmall, tvBody
	}
	words := func() {
		ui.Column().Style(style.Gap(8), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			ui.Text(t.say).Style(style.FontSize(say), style.LineHeight(leadText), tvInk(p, p.mute))
			ui.Show(t.live, func() {
				ui.Text(t.url).Key("tv-url").Style(style.FontSize(url), style.FontWeight(600), tvInk(p, p.ink)).Selectable()
			})
			ui.Text(t.statusText).Key("tv-status").Style(style.FontSize(say), style.LineHeight(leadText), tvInk(p, t.statusColor(p)))
			if inline {
				ui.Show(t.again, func() {
					u.provBtn(p, i18n.T("重新开始", "Start again"), false).Key("tv-again").Style(style.AlignSelf(style.Start)).OnClick(func() { u.tvStart(false, true) })
				})
			}
		})
	}
	ui.DynamicOn(func() bool { return c.Size().Get().Width >= 600 }, func(wide bool) {
		if wide {
			ui.Row().Style(style.Gap(18), style.Align(style.Start)).Children(func() { code(); words() })
			return
		}
		ui.Column().Style(style.Gap(12), style.Align(style.Center)).Children(func() { code(); words() })
	})
}

// tvEmpty is the empty Provider page on a TV: the address for a phone,
// there from the start, no button away. It listens from when the page
// shows until it goes, or the first link; anew each time the page comes
// back, while it stays 重新开始 does it. It reports whether it drew.
func (u *UI) tvEmpty(p *pal) bool {
	if !tvMode() {
		return false
	}
	t := u.tv()
	// Started once the page is made, as a handler would: starting counts a
	// change (rev), which is no write for the making of a view.
	cancel := ui.Current().After(0, func() { u.tvStart(false, true) })
	u.tvTicker(t)
	ui.OnCleanup(func() {
		cancel()
		if t.inline {
			t.drop()
		}
	})
	ui.Column().Key("tv-first").Style(style.Gap(14), style.Margin(24, 0, 0, 0), style.Padding(18), style.MaxWidth(760), style.Radius(p.r(radiusLarge)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair)).Children(func() {
		ui.Text(i18n.T("从手机添加第一个 Provider", "Add your first Provider from a phone")).Style(style.FontSize(tvBody), style.FontWeight(700), tvInk(p, p.ink))
		u.tvPanel(p, true)
	})
	return true
}

// tvSendBtn is 从手机发送链接 in a TV's add bar, once it has providers.
func (u *UI) tvSendBtn(p *pal) {
	if !tvMode() {
		return
	}
	ui.Show(func() bool { return len(u.snap.Get().Providers) > 0 }, func() {
		onGround(u.provBtn(p, i18n.T("从手机发送链接", "Send a link from a phone"), false).Style(style.Height(barH)), p).Key("tv-send").Style(style.NoShrink(true)).
			OnClick(func() { u.tvOpen(false) })
	})
}

// tvSetupBtn is 从手机发送链接 on the first run's card, on Android.
func (u *UI) tvSetupBtn(p *pal) {
	if !onAndroid {
		return
	}
	u.provBtn(p, i18n.T("从手机发送链接", "Send a link from a phone"), false).Key("tv-setup").Style(style.Height(ctlM)).
		OnClick(func() { u.tvOpen(false) })
}

// tvPhoneAction is 从手机发送链接 in 更多添加方式, on Android that is not a
// TV: a TV has it in its add bar.
func (u *UI) tvPhoneAction() []phoneAction {
	if !onAndroid || tvMode() {
		return nil
	}
	return []phoneAction{{label: i18n.T("从手机发送链接", "Send a link from a phone"), sub: i18n.T("手机扫码后粘贴，不用在这里输入", "Paste it on a phone instead of typing it here"), run: func() { u.tvOpen(false) }}}
}

// tvScanMenu adds the same to the scan menu of a tablet's add bar.
func (u *UI) tvScanMenu(m *ui.Menu) {
	if !onAndroid || tvMode() {
		return
	}
	m.Separator()
	m.Item(i18n.T("从手机发送链接", "Send a link from a phone")).Subtitle(i18n.T("手机扫码后粘贴，不用在这里输入", "Paste it on a phone instead of typing it here")).OnClick(func() { u.tvOpen(false) })
}

// tvSettingsOnce puts 手机 first in a TV's settings: a remote is slow to
// type with, a phone's browser does that.
func tvSettingsOnce(u *UI) {
	if len(settingsSections) > 0 && settingsSections[0].id == "phone" {
		return
	}
	sec := settingsSection{"phone", "手机", "Phone", icon(`<rect x="7" y="2" width="10" height="20" rx="2"/><path d="M11 18h2"/>`), (*UI).tvPhoneSection}
	settingsSections = append([]settingsSection{sec}, settingsSections...)
	ui.Current().Post(func() {
		if s := u.set.section.Peek(); s == "" || s == "general" {
			u.set.section.Set("phone")
		}
	})
}

// tvPhoneSection is 设置 › 手机.
func (u *UI) tvPhoneSection(p *pal, _ settings.Settings) {
	sectionNote(p, i18n.T("用手机浏览器添加 Provider、规则，改主题色和内核选项", "Add Providers and rules, and change the theme color and core options, in a phone's browser"))
	optGroup(p, "", func() {
		optRow(p, i18n.T("在手机上设置", "Set up from a phone"), i18n.T("显示二维码，用手机扫码打开设置页", "Shows a code: scan it with a phone to open the settings page"), func() {
			u.provBtn(p, i18n.T("打开", "Open"), false).Key("tv-phone-open").OnClick(func() { u.tvOpen(true) })
		})
	})
}
