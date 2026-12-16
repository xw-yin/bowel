package main

// The design system's tokens, as docs/design/index.html defines them. The
// page is the specification and this file its implementation: a test
// (ui_design_test.go) holds the two to the same values, and keeps sizes,
// corners, weights and shadows that are not here out of the interface.
//
// Colors are the skin's (pal, skins.go), controls are in ui_controls.go,
// tables in ui_table.go, and the containers below.

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The spacing scale the expanded panels are laid out on: every gap and
// inset is one of these, so blocks line up and keep one rhythm.
const (
	space1 = 4  // within a control: a label and its count
	space2 = 8  // between controls of one group: a strategy and its filters
	space3 = 12 // between a group's lines: a note under its controls
	space4 = 16 // around a group: the room above and below a block
	space5 = 24 // between groups that need air
)

// The expanded panels' measures.
const (
	paneX    = space5 // every block's left and right inset
	controlH = ctlM   // a row of controls: segments, a filter box, buttons
	barH     = ctlL   // a page's bar on a TV (barCtl)
)

// The type scale of the desktop. Headings take one of four sizes, by how
// much of the window they head; text below them one of four more.
const (
	textDisplay = 34   // a list page's count: 连接, 提供商
	textPage    = 24   // a page's own heading: a provider's name, an empty page
	textTitle   = 22   // an expanded panel's title: 应用, 实时事件, a route group's name
	textSection = 18   // a dialog's or a section's title
	textRow     = 14   // the name that leads a row or a card: a route, a node, a service
	textBody    = 12.5 // a control's word, a sentence, a name inside a table
	textMeta    = 12   // what qualifies a row: counts, hosts, times, notes
	textLabel   = 11   // kickers, column heads, tags and captions
)

// The type scale of the phone, read at arm's length and pressed by a thumb.
const (
	phoneTextPage    = 30 // a tab's own heading
	phoneTextDisplay = 26 // the exit, and its delay
	phoneTextTitle   = 22 // a pushed page's heading
	phoneTextHead    = 17 // a sheet's title, an empty list's heading
	phoneTextRow     = 16 // the name that leads a row
	phoneTextBody    = 15 // a button's word, a field, a sentence
	phoneTextNote    = 14 // a row's value, a chip
	phoneTextMeta    = 13 // what qualifies a row
	phoneTextLabel   = 12 // a tab's word, a log's time, a caption
)

// Line heights, for text that may take more than one line.
const (
	leadTight = 1.2  // a heading
	leadText  = 1.45 // a sentence or a note
	leadCode  = 1.5  // the log, a file's lines
)

// Letter spacing: wide for small labels, close for big type.
const (
	trackKicker = 1.5
	trackLabel  = .6
	trackBig    = -.6
)

// The corner radii, each before the skin's rounding (pal.r). What sits
// inside another has the smaller of two neighbors, so the corners run
// parallel: a segment (inner) in a control, a control in a box, a row in
// a card, a card in a panel.
const (
	radiusMark  = 2            // a bar, a meter, a color mark
	radiusTag   = 4            // a small tag, a highlighted word
	radiusInner = 6            // a row of a menu or a popover, a segment
	radiusCtl   = 7            // a control: ctlR
	radiusBox   = 8            // a block inside a card or a dialog, a segmented track
	radiusCard  = 10           // a card, a phone's field
	radiusPanel = 12           // a dialog, a popover, a phone's button
	radiusPad   = 22           // a card of a tablet's page
	radiusLarge = 14           // the first setup's card, a code's frame
	radiusPill  = float32(999) // a chip, a dot: half the height
)

// The shadows. Only what floats over the page has one; a card has its
// hairline.
var (
	shadowPop    = style.BoxShadow{Y: 10, Blur: 30, Color: style.RGBA(0, 0, 0, .16)} // a popover
	shadowDialog = style.BoxShadow{Y: 12, Blur: 40, Color: style.RGBA(0, 0, 0, .25)} // a dialog
)

// The motion: motion for what moves or opens, motionShort for a part of it
// that appears or folds, motionColor for a color that answers the pointer.
var (
	motion      = ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.CubicBezier(.32, .86, .22, 1)}
	motionShort = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}
	motionColor = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}
)

// colorsFade fades an element's colors as they change.
func colorsFade() style.Attr { return ui.Animate(&ui.Transition{Animation: motionColor, Colors: true}) }

// ---- Containers ----

// cardFrame makes e a card: what groups rows or options on the page.
func cardFrame(e ui.Element, p *pal) ui.Element {
	if flat(p) {
		return padCard(e, p)
	}
	return e.Style(style.Radius(p.r(radiusCard)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair))
}

// popFrame makes panel, a PopoverBase's, the sheet of a popover.
func popFrame(panel ui.Element, p *pal) ui.Element {
	return panel.Style(style.Radius(p.r(radiusPanel)), style.Background(p.sheet), style.BorderWidth(1), style.BorderColor(p.hair), style.Shadow(shadowPop))
}

// meter is a bar h tall filled to frac, 0 to 1, with col, on a quiet
// track. Its width is the caller's.
func meter(p *pal, frac float32, col style.Color, h float32) ui.Element {
	return ui.Box().Style(style.Height(h), style.Radius(p.r(radiusMark)), style.Background(p.hair), style.Overflow(style.Clip)).Children(func() {
		ui.Box().Style(style.Width(style.Percent(max(0, min(1, frac))*100)), style.Height(style.Fill), style.Radius(p.r(radiusMark)), style.Background(col))
	})
}

// dialogBox is a dialog's content, w wide (dialogW), on panel, which it
// gives the skin's corners: a title (dialogTitle), what it says
// (dialogText) and its buttons (dialogFoot), one under another.
func dialogBox(panel ui.Element, p *pal, w float32, content func()) ui.Element {
	// The panel as wide as it takes: MyGo's own is at most 560 with its
	// padding, and wider content would stand out of its right side.
	panel.Style(style.Radius(p.r(radiusPanel)), style.Shadow(shadowDialog), style.MaxWidth(w+48))
	return ui.Column().Style(style.Gap(space3), style.Width(dialogW(w))).Children(content)
}

// dialogTitle is a dialog's title: what it asks or is for.
func dialogTitle[S string | func() string](p *pal, s S) ui.Element {
	return disp(ui.Text(s), p).Style(style.FontSize(textSection), style.FontWeight(600), style.TextColor(p.ink), style.MaxLines(2)).Role(ui.RoleHeading)
}

// dialogText is a sentence of a dialog.
func dialogText[S string | func() string](p *pal, s S) ui.Element {
	return ui.Text(s).Style(style.FontSize(textBody), style.LineHeight(leadText), style.TextColor(p.ink2))
}

// dialogFoot is a dialog's buttons, ctlM tall, at its right: the way out
// first (取消), then what it is there for, the primary one or the danger,
// last.
func dialogFoot(buttons func()) ui.Element {
	return ui.Row().Style(style.Gap(space2), style.Margin(space1, 0, 0, 0), style.Align(style.Center), style.Justify(style.End)).Children(buttons)
}
