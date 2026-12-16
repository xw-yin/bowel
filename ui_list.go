package main

import (
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// The list beside what it opens, 提供商's and 路由组's: the same width,
// head, rows and way to reorder them, whatever they list.

const (
	sideListW   = 240 // the list's width
	sideHeadH   = 46  // its head: what it lists, and what is done to all of it
	sideRowH    = 50  // a row: two lines at the left, two at the right
	sideInset   = 8   // the rows stand in from the list's edges
	sideMarkW   = 9   // the mark a row starts with: a light, a group's color
	sideGripW   = 34  // the handle: the row's edge up to its words, the mark in it
	sideGripIn  = 3   // the three bars in it, from the row's edge
	sideNumberW = 62  // a group's numbers, at the row's right
)

// sideList is the list itself, on the page's paper, recessed beside the
// sheet of what it opens.
func sideList(e ui.Element, p *pal) ui.Element {
	if flat(p) { // its title on the ground, its rows a card
		right := float32(padGutter)
		if remoteUI() {
			right = remoteHang
		}
		return e.Style(style.Align(style.Stretch), style.Width(sideListW+padGutter+right), style.NoShrink(true), style.Padding(0, right, padGutter, padGutter))
	}
	return e.Style(style.Align(style.Stretch), style.Width(sideListW), style.NoShrink(true), style.Background(p.paper), style.BorderColor(p.hair2), ruleR(p))
}

// sideRow is a row of the list: a block in from the list's edges with no
// line under it, whose content starts at paneX, as the head's. What it
// looks like open is sideRowOn's.
func sideRow(p *pal, key string) ui.Element {
	end := float32(space3)
	if flat(p) && ui.Untrack(sideStrip) { // on the page's line at the right, as at the left
		end = paneX - sideInset
	}
	return ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Gap(sideMarkW), style.Height(sideRowNow()), style.NoShrink(true), style.Margin(0, sideInset, 2, sideInset),
		style.Padding(0, end, 0, paneX-sideInset), style.Radius(p.r(sideRowR(p))), style.Align(style.Center), style.Justify(style.Start))
}

// sideRowR is a row's corners; in a card, round as the card's are.
func sideRowR(p *pal) float32 {
	if flat(p) {
		return radiusPad - sideInset
	}
	return radiusInner
}

// listCard makes rows, a list on the page, a card as tall as its rows.
func listCard(rows ui.Element, p *pal) ui.Element {
	if flat(p) {
		padCard(rows, p).Style(style.Grow(0), style.Shrink(1), style.Basis(style.Auto), style.Padding(sideInset, 0, sideInset-2, 0))
	}
	return rows
}

// sideRowNow is sideRowH on this device: a tablet's fingers take more.
func sideRowNow() float32 {
	if onPad() {
		return 56
	}
	return sideRowH
}

// sideRowOn fills row, the one open, with a flat neutral block.
func sideRowOn(row ui.Element, on func() bool, p *pal) ui.Element {
	return row.Style(style.When(on, style.Background(p.ink.Alpha(.06))))
}

// sideSection names the rows under it, set off from those above by room;
// on a phone, whose rows reach the edges, by a line too.
func sideSection(p *pal, text string, left float32) ui.Element {
	e := ui.Text(text).Style(style.FontSize(textLabel), style.TextColor(p.mute), style.MaxLines(2), style.Padding(space4, space4, space2, left))
	if ui.Untrack(onPhone) {
		e.Style(style.BorderColor(p.hair), ruleT(p))
	}
	return e
}

// ---- Reordering ----

// sortsRow makes row b the place of another of its list dragged to it by
// its handle (dragGrip), which carries a T. other says whether the one
// dragged is another row of this list, above whether it is now above b,
// move gives it b's place. mark, called among the row's children, draws
// the edge the dragged one would come in at.
func sortsRow[T comparable](p *pal, b ui.Element, other, above func(T) bool, move func(T)) (mark func()) {
	var none T
	over := ui.NewSignal(none)
	b.OnDrop(func(d T, _ ui.Point) {
		over.Set(none)
		if other(d) {
			move(d)
		}
	})
	b.OnDragOver(func(d T, in bool) {
		if !in {
			d = none
		}
		over.Set(d)
	})
	return func() {
		ui.DynamicOn(over.Get, func(d T) {
			if d == none || !other(d) {
				return
			}
			edge := style.Top(0)
			if above(d) {
				edge = style.Bottom(0)
			}
			ui.Box().Key("drop").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Height(2), style.Radius(radiusMark), style.Background(p.accentLine), edge).IgnoreInput(true).AccessHidden(true)
		})
	}
}

// phoneGripW is how wide a phone's handle is: its row's edge up to its
// words, the mark in it.
const phoneGripW = phoneX + 22

// phoneSorts puts a row of a phone's list, which row makes, in a box that
// has its handle, and takes the others dragged to it as sorts says
// (sortsRow). A click on the handle is open's. Without drag it is the row
// alone.
func phoneSorts(p *pal, key string, drag any, sorts func(b ui.Element) (mark func()), open func(), row func()) {
	if drag == nil {
		row()
		return
	}
	b := ui.Column().Key(key)
	mark := sorts(b)
	b.Children(func() {
		row()
		mark()
		dragGrip(p, b, drag, phoneGripW, 4).OnClick(open)
	})
}

// sortsByKey moves row b with ⌥↑ and ⌥↓ while it has the focus.
func sortsByKey(b ui.Element, shift func(by int)) {
	b.OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != ui.Alt || k.Key != ui.KeyUp && k.Key != ui.KeyDown {
			return false
		}
		if k.Key == ui.KeyUp {
			shift(-1)
		} else {
			shift(1)
		}
		return true
	})
}

// sortHint is what a handle says under the pointer.
func sortHint() string {
	if runtime.GOOS == "darwin" {
		return i18n.T("拖动调整顺序，或选中后按 ⌥↑ ⌥↓", "Drag to reorder, or press ⌥↑ ⌥↓ on the row")
	}
	return i18n.T("拖动调整顺序，或选中后按 Alt+↑ Alt+↓", "Drag to reorder, or press Alt+↑ Alt+↓ on the row")
}

// ---- What a row opens into ----

// rowDetail is what a table's row opens into under it, a connection's, a
// line of the log's, a device's: a card, folding out of the row.
func rowDetail(p *pal, key string, body func()) {
	ui.Column().Key(key).Style(style.Padding(0, 0, space3, 0), ruleB(p), style.BorderColor(p.hair2), style.Overflow(style.ClipY),
		ui.Animate(&ui.Transition{Animation: motion, Size: true, Opacity: true}),
		style.Enter(style.Collapse(true), style.Opacity(0)), style.Exit(style.Collapse(true), style.Opacity(0))).Children(func() {
		cardFrame(ui.Column().Style(style.Gap(space4), style.Padding(space4), style.NoShrink(true)), p).Children(body)
	})
}

// factCols is a detail's columns of facts.
const factCols = 4

// facts are a detail's facts, each its name over its value, span of
// factCols columns wide.
func facts(p *pal, rows func(fact func(name string, span int, value func()))) ui.Element {
	tracks := make([]style.Track, factCols)
	for i := range tracks {
		tracks[i] = style.Fr(1)
	}
	return ui.Box().Style(style.Columns(style.Tracks(tracks...)), style.GapX(space5), style.GapY(space3), style.MinWidth(0)).Children(func() {
		rows(func(name string, span int, value func()) {
			ui.Column().Style(style.ColumnSpan(span), style.Gap(3), style.MinWidth(0)).Children(func() {
				ui.Text(name).Style(style.FontSize(textLabel), style.TextColor(p.mute), style.NoWrap(true))
				value()
			})
		})
	})
}

// factText is a fact's value.
func factText(s string, col style.Color) func() {
	return func() {
		ui.Text(s).Style(style.FontSize(textBody), style.FontFeatures("tnum"), style.LineHeight(leadText), style.TextColor(col)).Selectable()
	}
}

// factCode is text as the core has it, a line of its log, to read and
// select: in a block of its own.
func factCode(p *pal, s string) {
	ui.Text(s).Style(style.Font(actMono), style.FontSize(textMeta), style.LineHeight(leadCode), style.TextColor(p.ink2), style.Padding(space2, space3), style.Radius(p.r(radiusBox)), style.Background(p.paper2)).Selectable()
}

// detailActions is the row of what can be done, at a detail's foot.
func detailActions(body func()) {
	ui.Row().Key("actions").Style(style.Gap(space2), style.Wrap(true), style.Align(style.Center)).Children(body)
}
