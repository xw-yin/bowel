package main

// The frame of a page that lists things beside the one open: 提供商 and
// 路由组. It alone says where the parts of such a page stand, so that going
// from one page to the other moves nothing but what they say:
//
//	pageFrame   the page, a line under the title bar
//	pageBar       its bar: what to type in, then what to add
//	pagePanes     under it the list, and beside it the detail
//	sideList        the list, with its head (pageSideHead) and rows (ui_list.go)
//	pageStrip       in its place on a tablet held upright, under the detail
//	                and by the thumbs: a line of cards (stripCard)
//	pageTitle       the detail's first line: its name, then what is done to it
//
// A page fills these and sets no outer size of its own
// (TestPageFramesAgree holds the two to the same places).

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

const (
	pageBarY    = space3 // the room over and under the bar's controls
	pageHeadTop = space4 // from the detail's top to its title
	pageTitleH  = ctlM   // the title's line, as tall as any control on it

	// stripUnderW is the least width of the list and the detail side by
	// side on a tablet; in less, held upright, the list is a strip.
	stripUnderW = 860

	stripCardW  = 168 // a card of the strip: one more shows its edge, so it is seen to scroll
	stripCardH  = 60
	radiusStrip = 18
	stripH      = stripCardH + 2*space2
)

// pageFrame makes e the page.
func pageFrame(e ui.Element, p *pal) ui.Element {
	return e.Style(style.Grow(1), style.Width(style.Fill), style.Height(style.Fill), ruleT(p), style.BorderColor(p.hair))
}

// barCtl is how tall a control in the page's bar is.
func barCtl(p *pal) float32 {
	if flat(p) {
		return padPill
	}
	if onTV || tvRemote.Load() {
		return barH // read across a room
	}
	return controlH
}

// pageBar is the page's bar. Its controls are barCtl tall; a field that
// takes more lines grows it.
func pageBar(p *pal, key string, body func()) ui.Element {
	return remoteRegion(ui.Row().Key(key), ui.FocusRegion{}).Style(style.NoShrink(true), style.Gap(space3), style.Padding(pageBarY, barX(p)), style.Align(style.Start),
		style.Background(p.paper), ruleB(p), style.BorderColor(p.hair)).Children(body)
}

// sideStrip is whether the list is the strip under the detail. Read in a
// binding, it follows the window.
func sideStrip() bool {
	sz := ui.Current().Size().Get()
	return tabletAt(sz.Width, sz.Height) && sz.Width-railRoom() < stripUnderW
}

// pagePanes holds the list and then the detail: side by side, or as a strip
// the list under the detail.
func pagePanes(strip bool) ui.Element {
	e := ui.Row()
	if strip {
		e = ui.Column().Style(style.Reverse(true))
	}
	return e.Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Align(style.Stretch))
}

// pageSideHead is the list's head: its name, and at the end what is done to
// all of it.
func pageSideHead(p *pal, body func()) ui.Element {
	end := float32(space2)
	if flat(p) { // its last word over the rows' ends
		end = sideInset + space3 - 8
	}
	return ui.Row().Key("side-head").Style(style.Gap(space2), style.Height(sideHeadH), style.NoShrink(true), style.Padding(0, end, 0, paneX), style.Align(style.Center)).Children(body)
}

// pageStrip makes e the list as one line of cards (stripCard), scrolling
// sideways. end, if not nil, is what is done to all of them, which stays at
// the right as they scroll.
func pageStrip(e ui.Element, p *pal, cards, end func()) ui.Element {
	return e.Style(style.Direction(style.Horizontal), style.Align(style.Center), style.NoShrink(true), style.Height(stripH), style.Background(p.paper), style.BorderColor(p.hair), ruleT(p)).Children(func() {
		ui.ScrollView().Key("strip").Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
			ui.Row().Style(style.Gap(space2), style.NoShrink(true), style.Padding(0, space4), style.Height(style.Fill), style.Align(style.Center)).Children(cards)
		})
		if end != nil {
			end()
		}
	})
}

// stripBreak sets off the cards after it.
func stripBreak(p *pal) {
	ui.Box().Style(style.Width(1), style.Height(stripCardH/2), style.NoShrink(true), style.Margin(0, space1), style.Background(p.hair)).AccessHidden(true)
}

// stripCard is one of the strip: a mark and its name, and under them one
// line on how it stands. The one open is filled, and scrolls into view. Held,
// it opens its moves, as a drag here would scroll.
func stripCard(p *pal, key string, on func() bool, shift func(by int), mark, name, stand func()) ui.Element {
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.Justify(style.Center), style.Gap(6),
		style.Width(stripCardW), style.Height(stripCardH), style.NoShrink(true), style.Padding(0, space3), style.Radius(p.r(radiusCard)),
		style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair),
		style.When(on, style.Background(p.ink.Alpha(.06)), style.BorderColor(p.ink.Alpha(.28)))).Checked(on)
	if flat(p) {
		ground := cardGround(p)
		b.Style(style.Padding(0, space4), style.Radius(p.r(radiusStrip)), style.Background(ground), style.BorderColor(style.Transparent),
			style.When(on, style.Background(ground.Mix(p.ink, .09)), style.BorderColor(style.Transparent)))
	}
	b.Children(func() {
		ui.Row().Style(style.Gap(space2), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			mark()
			name()
		})
		ui.Row().Style(style.Gap(space2), style.Align(style.Center), style.MinWidth(0)).Children(stand)
	})
	if shift != nil {
		b.ContextMenu(func(m *ui.Menu) {
			m.Item(i18n.T("前移", "Move left")).OnClick(func() { shift(-1) })
			m.Item(i18n.T("后移", "Move right")).OnClick(func() { shift(1) })
		})
	}
	show := func(a *ui.Animation) {
		b.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center, Animation: a, NearestContainer: true})
	}
	if ui.Untrack(on) {
		show(nil)
	}
	ui.Watch(on, func(v, _ bool) {
		if v {
			show(&ui.Smooth)
		}
	})
	return b
}

// stripName is a card's name.
func stripName[S string | func() string](p *pal, s S) ui.Element {
	return ui.Text(s).Style(style.FontSize(textRow), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
}

// pageTitle makes e, a row, the detail's first line.
func pageTitle(e ui.Element) ui.Element {
	return e.Style(style.MinHeight(pageTitleH), style.Align(style.Center))
}
