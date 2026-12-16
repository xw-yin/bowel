package main

// The controls: buttons, fields, selects (the buttons that open the
// system's menus), segmented controls and chips. Every one is drawn from
// the tokens here, so that a button beside a field is as tall as it, its
// word sits on the field's baseline, and a skin changes them all at once.
//
// Three heights, one for each place a control stands:
//
//	ctlS 28  a head's actions and a row's own buttons: 更新, 更多, 删除
//	ctlM 32  a line of controls: a field, a search, a select, a segmented
//	         control, and the buttons that stand beside them
//	ctlL 38  a page's bar on a TV (barCtl)
//
// and 8 more of each on a tablet (ctlH), its words a size larger.
//
// On a touch screen there is also ctlTouch 44: no finger target is less, though
// a chip may show a smaller face of it (touchFace, ctlTouchFace 34).

import (
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	ctlS     = 28
	ctlM     = 32
	ctlL     = 38
	ctlTouch = 44

	// ctlTouchFace is the face a phone's chip or small button shows of
	// its ctlTouch (touchFace): a row of them stays light.
	ctlTouchFace = 34

	ctlR      = radiusCtl // a control's corners, before the skin's rounding
	ctlFont   = textBody  // a control's word
	ctlIcon   = 14        // a glyph beside a control's word
	ctlGap    = 6         // between a glyph or a chevron and the word
	ctlChipH  = 26        // a chip: one choice of a row of toggles, pill-round
	ctlSegPad = 3         // a segmented control's track around its segments
	ctlSegGap = 2         // between two segments
)

// ctlH is the height h, one of the three, on this device: a tablet's fingers
// take each ctlPadUp taller.
func ctlH(h float32) float32 {
	if onPad() { // and no more than two heights: a page's bar is a line of controls
		return min(h, ctlM) + ctlPadUp
	}
	return h
}

// ctlPadUp is how much taller a tablet's controls are than the desktop's.
const ctlPadUp = 8

// ctlWordSize is the size of a control's word on this device.
func ctlWordSize() float32 {
	if onPad() {
		return textRow
	}
	return ctlFont
}

// ctlPadX is the room either side of a control's word at height h.
func ctlPadX(h float32) float32 {
	switch {
	case h >= ctlL:
		return space4
	case h >= ctlM:
		return space3
	}
	return 10
}

// ctlKind is what a button does, and so how it looks.
type ctlKind int

const (
	// ctlPlain is a button among others: a hairline frame on the card.
	ctlPlain ctlKind = iota
	// ctlPrimary is the one thing to do here: filled with the accent.
	ctlPrimary
	// ctlDanger takes something away: its word in the signal color.
	ctlDanger
	// ctlDangerArmed is ctlDanger asking to be pressed once more, or the
	// danger a dialog is there for: filled with the signal color.
	ctlDangerArmed
	// ctlQuiet is a button with no frame, filled while it is pressed: ＋
	// 筛选, a close ×.
	ctlQuiet
)

// ctlFrame makes b, a ButtonBase, a control of kind k h tall: its size,
// corners, frame, fill and its pressed state. It does not answer the
// pointer over it, as the system's buttons don't: only a press. It returns
// the color its word and glyphs take, a binding (the accent's follows the
// window), and makes b a group, so that a word may also take a color while
// it is pressed (s.GroupPressed). Callers give it their own children; a
// disabled one is dimmed by the toolkit (Disabled).
func ctlFrame(b ui.Element, p *pal, k ctlKind, h float32) func() style.Color {
	h = ctlH(h)
	px := ctlPadX(h)
	if flat(p) && k != ctlPrimary && k != ctlDangerArmed { // one room for all, which hangs takes
		px = ctlPadX(ctlM) - 1 // and the edge's 1
	}
	b.Group().Style(style.Direction(style.Horizontal), style.Gap(ctlGap), style.Align(style.Center), style.Justify(style.Center),
		style.Height(h), style.NoShrink(true), style.Padding(0, px), style.Radius(p.r(ctlR)))
	touchPad(b, 0, h)
	if (k == ctlPrimary || k == ctlPlain || k == ctlDanger) && p.draws("button") {
		b.Style(style.Pressed(style.Opacity(.75)))
		b.Draw(func(pt *ui.Painter, r ui.Rect) { drawFace(pt, r, p, "button", k == ctlPrimary, "") })
		switch k {
		case ctlPrimary:
			return p.onAcc()
		case ctlDanger:
			return fixedColor(p.signal)
		}
		return fixedColor(p.ink)
	}
	switch k {
	case ctlPrimary:
		if p.console {
			// A terminal's primary is the accent's outline, its word.
			b.Style(style.BorderWidth(1), style.BorderColor(p.accLine()),
				style.Pressed(style.Background(p.accent.Alpha(.18))))
			return p.accLine()
		}
		b.Style(style.Background(p.acc()),
			style.Pressed(style.Background(p.accent.Mix(p.onAccent, .2))))
		lit(b, p)
		return p.onAcc()
	case ctlDangerArmed:
		// White on the red: the skin's onAccent is made for its accent
		// and reads dark on some skins.
		fill, black := p.signal, style.RGB(0, 0, 0)
		b.Style(style.Background(fill), style.BorderWidth(1), style.BorderColor(fill),
			style.Pressed(style.Background(fill.Mix(black, .15)), style.BorderColor(fill.Mix(black, .15))))
		return fixedColor(style.Hex("#ffffff"))
	case ctlQuiet:
		b.Style(style.Pressed(style.Background(p.hair)))
		return fixedColor(p.ink2)
	}
	// ctlPlain and ctlDanger: a hairline frame on the card, or on a tablet
	// no more than its word until it is pressed (ui_surface.go).
	col := p.ink
	if k == ctlDanger {
		col = p.signal
	}
	press := p.hair2
	if flat(p) {
		press = p.ink.Alpha(pressWash)
	}
	b.Style(controlEdge(p), style.Pressed(style.Background(press)))
	if k == ctlDanger && flat(p) {
		b.Style(style.Pressed(style.Background(p.signal.Alpha(.14))))
	}
	return fixedColor(col)
}

// ctlQuietWord is what a ctlQuiet control's word and glyphs add to the
// color ctlFrame gave them: ink while the control is pressed.
func ctlQuietWord(p *pal) style.Attr {
	return style.Of(style.GroupPressed(style.TextColor(p.ink)))
}

// fixedColor is the binding of a color that does not change.
func fixedColor(c style.Color) func() style.Color { return func() style.Color { return c } }

// focusUnasked says whether a field may take the focus the user did not
// ask for by tapping it: a page opening on its field, a panel on its
// search, the rule field again after a rule is added. On a desktop that
// saves a click; on a phone's system the focus brings the on-screen
// keyboard up over the page, so there a field waits to be tapped.
func focusUnasked() bool { return unaskedFocus }

// unaskedFocus is focusUnasked's answer; a test turns it off to see the
// pages as a phone has them.
var unaskedFocus = unaskedFocusOn(runtime.GOOS)

// unaskedFocusOn is whether a field takes the focus unasked on goos.
func unaskedFocusOn(goos string) bool { return !mobileOS(goos) }

// ctlOff is a primary button that can't be pressed yet (nothing typed to
// add): the accent would say "press me", and the toolkit's dimming makes
// its word unreadable on a dark skin, so it is a quiet gray block with
// its word in mute, in every skin. It is said to be disabled, but keeps
// the focus a TV's remote walks through (AccessDisabled): its click must
// do nothing. It returns the word's color.
func ctlOff(b ui.Element, p *pal) func() style.Color {
	ground := p.hair2
	if flat(p) {
		ground = style.Transparent
	}
	off := style.Of(style.Background(ground), style.BorderWidth(1), style.BorderColor(ground), style.Shadow(style.BoxShadow{}))
	b.AccessDisabled(true).Style(off, style.Hover(off), style.Pressed(off))
	if p.draws("button") { // the skin's plain button, in place of its primary one
		b.Draw(func(pt *ui.Painter, r ui.Rect) { drawFace(pt, r, p, "button", false, "") })
		b.Style(style.Background(style.Transparent), style.BorderColor(style.Transparent))
	}
	return fixedColor(p.mute)
}

// ctlWord is a control's word, one line: a label never breaks, as
// "ドメインをコピー" on two lines reads as two buttons. Capitals and a
// monospace are wider, so their Latin is a size smaller.
func ctlWord[L string | func() string, C style.ColorValue](p *pal, label L, col C, weight int) ui.Element {
	word := ctlWordSize()
	size := func(s string) float32 {
		if (p.caps || p.mono()) && latin(s) {
			return textLabel
		}
		return word
	}
	var e ui.Element
	if get, ok := any(label).(func() string); ok {
		e = p.wordOf(get).Style(style.FontSize(func() float32 { return size(get()) }))
	} else {
		s := any(label).(string)
		e = p.word(s).Style(style.FontSize(size(s)))
	}
	return e.Style(style.FontWeight(style.Weight(weight)), style.TextColor(col), style.NoWrap(true))
}

// button is a button of kind k h tall reading label.
func button(p *pal, label string, k ctlKind, h float32) ui.Element {
	b := ui.ButtonBase().Label(label)
	col := ctlFrame(b, p, k, h)
	return b.Children(func() { ctlLabel(p, label, col, k) })
}

// ctlLabel is the word of a control of kind k that ctlFrame made, in col.
func ctlLabel(p *pal, label string, col func() style.Color, k ctlKind) ui.Element {
	w := 500
	if k == ctlPrimary || k == ctlDangerArmed {
		w = 600
	}
	e := ctlWord(p, label, col, w)
	if k == ctlQuiet {
		e.Style(ctlQuietWord(p))
	}
	return e
}

// busyButton is button while what it started runs: its word says so, it
// takes no second press, and assistive technology hears it is busy.
func busyButton(p *pal, label, busyLabel string, k ctlKind, h float32, busy func() bool) ui.Element {
	b := ui.ButtonBase().Label(func() string {
		if busy() {
			return busyLabel
		}
		return label
	})
	col := ctlFrame(b, p, k, h)
	b.Disabled(busy).Busy(busy)
	return b.Children(func() {
		ui.Show(busy, func() { ctlLabel(p, busyLabel, col, k) }, func() { ctlLabel(p, label, col, k) })
	})
}

// selectBtn is the button that opens a menu (the system's, b.Menu) or a
// list: label, and a chevron pointing down, or up while open. A select's
// word may be cut short where the row is tight, so it ellipsizes rather
// than pushing its chevron out, and the whole of it is its tooltip.
func selectBtn[L string | func() string, V bool | func() bool](p *pal, label L, h float32, open V) ui.Element {
	b := ui.ButtonBase().Label(label)
	col := ctlFrame(b, p, ctlPlain, h)
	b.Style(style.Justify(style.SpaceBetween), style.PaddingRight(ctlPadX(h)-2))
	return b.Children(func() {
		ctlWord(p, label, col, 500).Style(style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		chevron(p.mute, open)
	})
}

// ctlField makes in, a text input, a field h tall: the card, a hairline
// that darkens under the pointer and takes the accent with the focus.
func ctlField(in ui.Element, p *pal, h float32) ui.Element {
	h = ctlH(h)
	px := ctlPadX(h) - 2
	if flat(p) { // its text where a button's word would be, as both hang
		px = ctlPadX(ctlM) - 2
	}
	in.Style(style.Height(h), style.Padding(0, px), style.Radius(p.r(ctlR)), controlEdge(p),
		style.FontSize(ctlWordSize())).FocusRing(false)
	return fieldState(touchPadField(in, h), p)
}

// ctlFieldBox is ctlField for a box that holds an input and more (a glyph,
// a button): the box is the frame, its input bare.
func ctlFieldBox(box ui.Element, p *pal, h float32) ui.Element {
	h = ctlH(h)
	box.Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Height(h), style.Padding(0, ctlPadX(h)-2),
		style.Gap(ctlGap), style.Radius(p.r(ctlR)), controlEdge(p))
	return fieldState(box, p)
}

// fieldState gives a field's frame, f, its hover and focus: a hairline
// that darkens under the pointer, and the accent while what is typed into
// it, f or an input inside it, has the focus.
func fieldState(f ui.Element, p *pal) ui.Element {
	if flat(p) {
		return f.Style(style.FocusWithin(style.Background(focusFill(p))))
	}
	return f.Style(style.Hover(style.BorderColor(p.mute)),
		style.FocusWithin(style.BorderColor(p.accentLine)))
}

// ctlBareInput is an input inside a ctlFieldBox: no frame of its own.
func ctlBareInput(in ui.Element) ui.Element {
	return in.Style(style.Grow(1), style.MinWidth(0), style.Padding(0), style.Background(style.Transparent),
		style.BorderWidth(0), style.FontSize(ctlWordSize())).FocusRing(false)
}

// segMost is how many options a segmented control takes, and segWord how
// wide, in DIPs at textBody, the words of all of them may be. More, or
// longer, is a menu: segments that run on are read one by one, as a list
// is, without a list's room to say what each does.
const (
	segMost = 3
	segWord = 200
)

// segFits says whether labels, the options of a setting, go in a segmented
// control.
func segFits(labels []string) bool {
	if len(labels) > segMost {
		return false
	}
	w := float32(0)
	for _, l := range labels {
		w += ui.ShapeText(l, style.Of(style.FontSize(textBody)), 0).Width
	}
	return w <= segWord
}

// segTrack is a segmented control's track h tall: segments sit inside it,
// ctlSegPad in, each segItem.
func segTrack(e ui.Element, p *pal, h float32) ui.Element {
	h = ctlH(h)
	track := p.hair2
	if flat(p) {
		track = style.Transparent
	}
	return e.Style(style.Direction(style.Horizontal), style.Height(h), style.Padding(ctlSegPad), style.Gap(ctlSegGap),
		style.Radius(p.r(radiusBox)), style.Background(track), style.NoShrink(true))
}

// segItem makes s, a ButtonBase or a SegmentedBase's segment, one segment
// of a segTrack; on is whether it is the one chosen, a block on the track
// (or, in a skin that brackets, bracketed), a value or a binding. The
// others do not answer the pointer. It
// returns the style of its word. A disabled segment is the toolkit's
// dimmed.
func segItem[V bool | func() bool](s ui.Element, p *pal, on V) style.Attr {
	s.Style(style.AlignSelf(style.Stretch), style.Padding(0, space3), style.Radius(p.r(radiusBox-ctlSegPad)), style.Justify(style.Center), style.Align(style.Center))
	touchPad(s, 0, ctlH(ctlS)-2*ctlSegPad)
	if !p.brackets() {
		s.Style(style.When(on, chosenFill(p)))
	}
	picked(s, p, on)
	return style.Of(style.TextColor(p.ink2), style.FontWeight(500), style.When(on, style.TextColor(p.ink), style.FontWeight(600)))
}

// chosenFill is the segment chosen, a flat block on its track.
func chosenFill(p *pal) style.Attr {
	if flat(p) {
		return style.Background(focusFill(p))
	}
	if p.dark { // the card is all but the track's color there
		return style.Background(p.paper.Mix(p.ink, .14))
	}
	return style.Background(p.card)
}

// chosenBox is a card or a chip that is on, among others that are not: a
// quiet fill and a firmer hairline, no heavier frame.
func chosenBox(p *pal) style.Attr {
	return style.Of(style.Background(p.paper.Mix(p.ink, .09)), style.BorderColor(p.paper.Mix(p.ink, .28)))
}

// touchFace makes b, a ButtonBase on a touch screen, a finger's height
// (ctlTouch) while it shows only h of it: its face, a fill and an edge of
// width ew with corners radius, is drawn h tall in its middle. A row of
// chips keeps its look, and no finger misses one.
func touchFace(b ui.Element, h float32, fill, edge style.Color, ew, radius float32) ui.Element {
	return b.Style(style.Height(ctlTouch)).Draw(func(pt *ui.Painter, r ui.Rect) {
		f := ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}
		rad := min(radius, h/2)
		pt.Fill(f, fill, rad)
		if ew > 0 && edge.A > 0 {
			pt.Border(f, edge, ew, rad)
		}
	})
}

// boolOf is v, a value or a binding, as a function.
func boolOf[V bool | func() bool](v V) func() bool {
	if f, ok := any(v).(func() bool); ok {
		return f
	}
	b := any(v).(bool)
	return func() bool { return b }
}

// repaintOn repaints e, whose Draw reads get untracked, as get changes.
func repaintOn(e ui.Element, get func() bool) {
	ui.Watch(get, func(bool, bool) { e.Repaint() })
}

// kv is rows of a name and its value, the names in a column.
func kv(p *pal, rows [][2]string) {
	ui.Column().Style(style.Gap(5)).Children(func() {
		for _, r := range rows {
			ui.Row().Style(style.Gap(12), style.Align(style.Start)).Children(func() {
				ui.Text(r[0]).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.Width(110), style.NoShrink(true))
				ui.Text(r[1]).Style(style.FontSize(textMeta), style.TextColor(p.ink), style.Grow(1))
			})
		}
	})
}

// dangerBtn takes something away; armed, it asks to be pressed again.
func dangerBtn(p *pal, label string, armed bool) ui.Element {
	if armed {
		return button(p, label, ctlDangerArmed, ctlS)
	}
	return button(p, label, ctlDanger, ctlS)
}
