package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// The TV's two text sizes, in dp of its 960×540 window: 标准, which fits
// more on a screen, and 大字 (settings.LargeText), the only one there was
// before. The desktop's 125% (Theme.TextScale) is never laid over either.
//
// What the remote lands on is as large in both: a smaller word gives its
// room to the padding round it, and 标准 takes the room it saves from the
// gaps between things.
var (
	tvSmall, tvBody, tvWord, tvHead, tvNum, tvExit float32

	tvGap  float32 // between cards
	tvAir  float32 // what 大字 has more of round a page's and a panel's parts
	tvPadY float32 // over and under a row's two lines of words
	// what 标准 has more of over and under a mode's word
	tvWordY float32
)

// tvNote is the smallest text a TV shows, in either size.
const tvNote = 14

func init() { useTVText(false) }

// useTVText sets the size the TV's window is drawn in next (UI.view).
func useTVText(large bool) {
	tvSmall, tvBody, tvWord, tvHead, tvNum, tvExit = 14, 16, 20, 26, 28, 30
	tvGap, tvAir, tvPadY, tvWordY = 10, 0, 12.5, 1.3
	if large {
		tvSmall, tvBody, tvWord, tvHead, tvNum, tvExit = 15, 18, 22, 30, 32, 34
		tvGap, tvAir, tvPadY, tvWordY = 14, 4, 10, 0
	}
	optTVScale = optScale{title: tvBody + 1, desc: tvSmall, value: tvSmall + 2, head: tvSmall, rowH: 72, padY: tvPadY + 2, gap: 24}
}

// textSizes are the text sizes' names, 100% and 125% on a desktop.
func textSizes() []string {
	if tvNative() {
		return []string{i18n.T("标准", "Standard"), i18n.T("大字", "Large")}
	}
	return []string{"100%", "125%"}
}

// textSize is which of textSizes is set, followed; setTextSize sets it.
func (u *UI) textSize() int {
	if u.shownSettings().LargeText {
		return 1
	}
	return 0
}

func (u *UI) setTextSize(i int) {
	u.setOpt(func(s *settings.Settings) { s.LargeText = i == 1 })
}

// tvWords is an option of a few words in a row the remote moves along, OK
// picking one. Down into the row lands on the one set (the radio group's
// checked one).
func (u *UI) tvWords(p *pal, key, title string, keys, names []string, sel func() int, set func(int)) {
	ui.Row().Key(key).Style(style.Gap(10), style.Margin(6, 0, 6, 0), style.Align(style.Center)).Children(func() {
		ui.Text(title).Style(style.FontSize(tvBody), tvInk(p, p.ink2), style.Width(110), style.NoShrink(true), style.Padding(0, 0, 0, 2))
		ui.Row().Role(ui.RoleRadioGroup).Label(title).FocusGroup(ui.Horizontal).Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			for i, name := range names {
				on := func() bool { return sel() == i }
				b := ui.ButtonBase().Key(keys[i]).Style(style.Direction(style.Vertical), style.Height(46), style.Padding(0, 20), style.Radius(radiusPill), style.Align(style.Center), style.Justify(style.Center),
					style.When(on, style.Background(p.card))).
					Role(ui.RoleRadio).Checked(on).Label(name).OnClick(func() {
					if !ui.Untrack(on) {
						set(i)
					}
				})
				u.tvRefocus(b, keys[i])
				tvFocusRoom(b, p)
				if p.brackets() {
					picked(b, p, on)
				}
				b.Children(func() {
					ui.Text(name).Style(style.FontSize(tvBody), style.FontWeight(600), style.NoWrap(true), tvInk(p, func() style.Color {
						if on() {
							return p.ink
						}
						return p.ink2
					}))
				})
			}
		})
	})
}
