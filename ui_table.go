package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The rules every table of the window draws by: 连接, 设备, a source's
// nodes in 提供商, a route group's nodes, 明细's tables. A table is a head
// over rows divided by hairlines (no zebra); its numbers are right-aligned
// in tabular figures, its words left-aligned, and a head stands over its
// cells' edge. Text that doesn't fit ends in "…" and shows whole in a
// tooltip, never cut off silently. Status colors (a delay's good, slow or
// failed, a connection blocked or failed) say something; everything else
// is ink, ink2 or mute.
const (
	tableHeadTop    = 9 // a head's padding above its names
	tableHeadBottom = 7 // and below them, over its rule
	tableRowY       = 8 // a row's padding above and below its line
	// tableRowYTouch is a phone list's row padding: the desktop's, and a
	// finger's room more, the rows lines of a card rather than a table's.
	tableRowYTouch = 10
	// tableRowYPad is a tablet's, which has no line between rows.
	tableRowYPad   = 11
	tableHeadTrack = .6
)

// tableHeadRule is the line under a table's head: a shade firmer than the
// lines between rows, so the head reads as one.
func tableHeadRule(e ui.Element, p *pal) ui.Element {
	return e.Style(ruleB(p), style.BorderColor(p.hair))
}

// tableRowRule is the line under a row.
func tableRowRule(e ui.Element, p *pal) ui.Element {
	if flat(p) { // rows stand apart by their room
		e.Style(style.PaddingTop(tableRowYPad), style.PaddingBottom(tableRowYPad))
	}
	return e.Style(ruleB(p), style.BorderColor(p.hair2))
}

// tableHeadText is a column's name in a head.
func tableHeadText[C style.ColorValue](p *pal, s string, col C) ui.Element {
	return p.word(s).Style(style.FontSize(textLabel), style.FontWeight(600), style.LetterSpacing(tableHeadTrack), style.TextColor(col), style.NoWrap(true))
}

// tableSortHead is the name of a column the rows can be ordered by, as a
// button: on is whether they are, asc which way, which the arrow shows,
// in ink; each a value or a binding. Over a column they are not ordered
// by, the name darkens and a faint arrow shows the way a click orders them
// (next). A column of numbers (end) has its name at the right, over the
// numbers' last digit, and the arrow before it, so neither moves the name.
func tableSortHead[O, A bool | func() bool](p *pal, key any, label string, on O, asc A, next, end bool, onClick func()) ui.Element {
	isOn, isAsc := boolOf(on), boolOf(asc)
	hover := ui.NewSignal(false)
	justify := style.Start
	if end {
		justify = style.End
	}
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Gap(3), style.Align(style.Center), style.MinWidth(0), style.Justify(justify)).
		Label(label).OnClick(onClick).OnHover(hover.Set)
	b.Children(func() {
		mark := func() {
			ui.Show(func() bool { return isOn() || hover.Get() }, func() {
				ic := func() *ui.SVG {
					up := isAsc()
					if !isOn() {
						up = next
					}
					if up {
						return sortUpIcon
					}
					return sortDownIcon
				}
				arrow := func() style.Color {
					if isOn() {
						return p.ink
					}
					return p.faint
				}
				ui.Icon(ic).Style(style.Width(10), style.Height(10), style.NoShrink(true), style.TextColor(arrow))
			})
		}
		if end {
			mark()
		}
		col := func() style.Color {
			switch {
			case isOn():
				return p.ink
			case hover.Get():
				return p.ink2
			}
			return p.mute
		}
		tableHeadText(p, label, col).Style(style.Shrink(1), style.MinWidth(0), style.Ellipsis("…"))
		if !end {
			mark()
		}
	})
	return b
}

// tableRowFill colors a row: chosen (open, the current one) a faint wash
// of ink, a shade more under the pointer; else the hover color under it.
// Ink's wash reads on every skin's paper, light or dark. chosen is a value
// or a binding.
func tableRowFill[V bool | func() bool](row ui.Element, p *pal, chosen V) ui.Element {
	return row.Style(style.Hover(style.Background(p.hover)),
		style.When(boolOf(chosen), style.Background(p.ink.Alpha(.06)), style.Hover(style.Background(p.ink.Alpha(.09)))))
}

// tableRowOpen is a row that opens into a card under it (a connection's, a
// device's record): open, it has no line, so the two read as one.
func tableRowOpen[V bool | func() bool](row ui.Element, p *pal, open V) ui.Element {
	return row.Style(style.Hover(style.Background(p.hover)),
		style.When(boolOf(open), style.BorderColor(style.Transparent), style.Hover(style.Background(style.Transparent))))
}

// tableRowOpenTouch is tableRowOpen on a touch screen: open, the detail's
// paper2; pressed, the hover color, as a finger has no hover. A finger
// resting on a list as it scrolls lights no row this way.
func tableRowOpenTouch[V bool | func() bool](row ui.Element, p *pal, open V) ui.Element {
	return row.Style(style.Pressed(style.Background(p.hover)),
		style.When(boolOf(open), style.Background(p.paper2), style.Pressed(style.Background(p.paper2))))
}

// holdFull is cellClip's tooltip on a touch screen, which has none: a long
// press of row, while its text is cut short (cut, a binding such as a
// cell's Truncated().Peek), shows full as a toast.
func (u *UI) holdFull(row ui.Element, cut func() bool, full string) {
	row.OnLongPress(func() {
		if cut() {
			u.toasts.Update(func(m []string) []string { return append(m, full) })
		}
	})
}

// sortMark is the arrow by the name of the order rows are in, as a
// table's head shows it (tableSortHead): up for ascending.
func sortMark[C style.ColorValue](asc bool, col C) ui.Element {
	ic := sortDownIcon
	if asc {
		ic = sortUpIcon
	}
	return ui.Icon(ic).Style(style.Width(10), style.Height(10), style.NoShrink(true), style.TextColor(col))
}

// cellClip cuts e, a cell's text, to one line ending in "…", and gives it
// full as a tooltip while the layout cuts it.
func cellClip(e ui.Element, full string) ui.Element {
	e.Style(style.MaxLines(1), style.Ellipsis("…"))
	cut := e.Truncated()
	return e.Tooltip(func() string {
		if cut.Get() {
			return full
		}
		return ""
	})
}

// cellNum is a number in a cell: tabular figures, on one line, at the
// cell's right.
func cellNum[C style.ColorValue](s string, size float32, col C) ui.Element {
	return ui.Text(s).Style(style.FontSize(size), style.FontFeatures("tnum"), style.TextColor(col), style.NoWrap(true), style.TextAlign(style.End))
}

// holdOrder keeps rows where they were while held: the rows of prev still
// shown keep their order, and the new ones follow it in the order sorted
// gives them. A live table sorted by a changing number (a rate) holds
// still under the pointer this way, and sorts again once it leaves.
func holdOrder[T any, K comparable](sorted, prev []T, key func(T) K) []T {
	at := make(map[K]int, len(sorted))
	for i, r := range sorted {
		at[key(r)] = i
	}
	out := make([]T, 0, len(sorted))
	used := make([]bool, len(sorted))
	for _, r := range prev {
		if i, ok := at[key(r)]; ok && !used[i] {
			out = append(out, sorted[i]) // the row as it is now
			used[i] = true
		}
	}
	for i, r := range sorted {
		if !used[i] {
			out = append(out, r)
		}
	}
	return out
}
