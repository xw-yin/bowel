package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// phoneWidth is the width under which a page lays itself out for a phone:
// one column, sheets for menus, room for a thumb. Desktop windows are wider
// than this (the window's minimum), so their layouts are untouched.
const phoneWidth = 600

// The phone's type scale, in DIPs: 12 for times and tags, 13 for the line
// under a title, 14 and 15 for body and values, 16 for a row's title, 17
// for a section's, 20 and up for a page's and the big numbers. No half
// sizes: between two steps they read as a mistake. Weights are the
// desktop's; Android's text engine sets them a step heavier
// (third_party/mygo/internal/text/paint_android.go, paintWeight).

// onPhone is whether the window is laid out at a phone's width, followed
// where it is read in a binding.
func onPhone() bool { return phoneAt(ui.Current().Size().Get().Width) }

// phoneAt is whether a window w wide is laid out at a phone's width.
func phoneAt(w float32) bool { return w > 0 && w < phoneWidth }

// phoneDef is a page registered with phonePage.
type phoneDef struct {
	pattern string
	build   func(u *UI, p *pal, r *ui.Route)
}

var phonePages []phoneDef

// phonePage registers a page pushed over the tabs at a path matching
// pattern ("/settings/routes", "/settings/routes/{id}"): build draws its
// body, under the shell's bar with its back button and r's title
// (r.Title). The body scrolls by itself, in a ui.Scroll of its own. Call
// it in an init: it is here, not with the shell (ui_phone_shell.go), so
// that a file's init can call it while the shell waits to be ported.
func phonePage(pattern string, build func(u *UI, p *pal, r *ui.Route)) {
	phonePages = append(phonePages, phoneDef{pattern, build})
}

// phoneSays is s, written for a Mac, as a phone says it: i18n has made the
// Mac the computer off macOS (internal/i18n/computer.go); on Android and
// iOS the computer is the phone.
func phoneSays(s string) string {
	if !onMobile {
		return s
	}
	return phoneWords.Replace(s)
}

var phoneWords = strings.NewReplacer("电脑", "手机", "電腦", "手機", "パソコン", "スマホ", "computer", "phone", "Computer", "Phone")

// startHiddenDesc is what 静默启动 does. Not on Android, which shows no
// such row (generalSection).
func startHiddenDesc() string {
	return i18n.T("开机启动时只留在菜单栏，不打开窗口", "When opened at login, stay in the menu bar without a window")
}

// homeTab is a text that names the home page by its tab: 主控 where the
// tabs or the rail call it so (a phone, a TV), 总控 under the desktop's title
// bar and on a tablet's rail. The width is read once: the window is made
// anew as it crosses a phone's (shellIn).
func (u *UI) homeTab(zh, en, deskZh, deskEn string) string {
	if !u.hasRoutesTab() && (ui.Untrack(onPhone) || onMobile || onTV || railTest) {
		return i18n.T(zh, en)
	}
	return i18n.T(deskZh, deskEn)
}

// railTest shows the rail where the platform has none (the tests run on a
// computer).
var railTest bool

// railShown reports whether the window has the rail: Android, iOS (an
// iPad, an iPhone on its side) or a TV, at 600 DIPs or more. Read in a binding, it follows the window's width.
func railShown() bool { return railAt(ui.Current().Size().Get().Width) }

// railAt is whether a window w wide has the rail.
func railAt(w float32) bool { return (onMobile || onTV || railTest) && w >= phoneWidth }

// railUnder is whether a tablet's window w×h has the rail's items along the
// bottom, held upright: there the width is the page's, and the thumbs are.
func railUnder(w, h float32) bool { return tabletAt(w, h) && h > w }

// railUnderNow is railUnder of the window as it is.
func railUnderNow() bool { sz := ui.Current().Size().Get(); return railUnder(sz.Width, sz.Height) }

// railRoom is the width the rail takes of the window.
func railRoom() float32 {
	sz := ui.Current().Size().Get()
	if !railAt(sz.Width) || railUnder(sz.Width, sz.Height) {
		return 0
	}
	return railW
}

// tabletTest makes a wide window a tablet's where the platform has none (the
// tests run on a computer).
var tabletTest bool

// tabletHeight is the height from which a window beside the rail is a
// tablet's: 总控 fits it. A phone on its side is lower (about 360 to 440).
const tabletHeight = 560

// onPad is tabletAt of the window, as it is made, for what takes a finger's
// sizes there (the window is made anew as it turns into another shell).
func onPad() bool {
	return ui.Untrack(func() bool { sz := ui.Current().Size().Get(); return tabletAt(sz.Width, sz.Height) })
}

// tabletAt is whether a window w×h is a tablet's: the desktop's pages, 总控
// and 路由组 among them, beside the rail. A TV's, 960×540, is one too.
func tabletAt(w, h float32) bool {
	if remoteUI() {
		return railAt(w)
	}
	return railAt(w) && h >= tabletHeight && (onMobile || tabletTest)
}
