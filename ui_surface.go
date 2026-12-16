package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A tablet's pages are laid out as its system's settings are, in two tones:
//
//   - The ground, p.paper, has the page's title, the groups' names, and what
//     searches or adds, in pills.
//   - A card, cardGround, holds what belongs together, one group to a card,
//     as tall as its rows, padGutter from the next and from the edges, with
//     large corners and no outline. A group's name is in line with the words
//     in its card.
//   - Nothing in a card has a ground at rest: a value is its word, a button
//     its name. Words begin on one line at the left and end on one at the
//     right, where a control hangs its padding out of it (hangs). A ground
//     in a card says where the attention is: chosen, pressed, typed in. The
//     accent fills the one thing to do.
//   - Between settings a hairline goes from the words to the right end;
//     tables and lists have none.
//
// A desktop's window keeps its hairlines, as does a skin with a terminal's
// manners, whose lines are its look, and 总控 the lines of its board, which
// are a setting.

// flat is whether the page being made is drawn so.
func flat(p *pal) bool { return onPad() && !p.console && !p.brackets() }

const (
	// padGutter is the room between cards, and at a page's edges.
	padGutter = space4
	// padPill is the height of a pill on the ground.
	padPill = 44
	// focusWash is how much ink the ground of what is chosen or typed in
	// has, pressWash of what is pressed.
	focusWash = .06
	pressWash = .10
)

// cardGround is a card's tone, plainly apart from the ground: lighter in
// light and in dark.
func cardGround(p *pal) style.Color {
	if p.dark {
		return p.paper.Mix(p.ink, .085)
	}
	return p.card.Mix(style.RGB(255, 255, 255), .7)
}

// padCard makes e, a group on a tablet's page, a card.
func padCard(e ui.Element, p *pal) ui.Element {
	if flat(p) {
		e.Style(style.Background(cardGround(p)), style.Radius(p.r(radiusPad)))
	}
	return e
}

// onGround makes e, a control or a field on the ground, not in a card, a
// pill of a card's tone.
func onGround(e ui.Element, p *pal) ui.Element {
	if flat(p) {
		e.Style(style.Background(cardGround(p)), style.Radius(p.r(padPill/2)), style.Height(padPill), style.PaddingLeft(space4), style.PaddingRight(space4))
	}
	return e
}

// barX is the room at the ends of a page's bar: its pills' edges are in
// line with the cards'.
func barX(p *pal) float32 {
	if flat(p) {
		return padGutter
	}
	return paneX
}

// focusFill is the ground of what has the attention.
func focusFill(p *pal) style.Color { return p.ink.Alpha(focusWash) }

// controlEdge is a control's ground and edge at rest: none on a tablet, the
// edge's room kept for skins and states that draw one.
func controlEdge(p *pal) style.Attr {
	if flat(p) {
		return style.Of(style.Background(style.Transparent), style.BorderWidth(1), style.BorderColor(style.Transparent))
	}
	return style.Of(style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair))
}

// hangs is the margin by which e, a control or a row with one at its end,
// hangs the control's padding out of the page's lines at the left or the
// right, so that its word is on them. e has no other margin at the sides.
func hangs(e ui.Element, p *pal, left, right bool) ui.Element {
	if !flat(p) {
		return e
	}
	if left {
		e.Style(style.MarginLeft(-ctlPadX(ctlM)))
	}
	if right {
		e.Style(style.MarginRight(-ctlPadX(ctlM)))
	}
	return e
}

// onLine puts e, at the end of a row that hangs at the right and itself
// with an edge to see, as a switch, back on the page's line.
func onLine(e ui.Element, p *pal) ui.Element {
	if flat(p) {
		e.Style(style.MarginRight(ctlPadX(ctlM)))
	}
	return e
}

// listUnder is the room under a list that stands over its detail.
func listUnder(p *pal) float32 {
	if flat(p) {
		return 0
	}
	return space2
}

// ruleRow is the line under a setting, from its words on.
func ruleRow() style.Attr { return style.BorderWidth(0, 0, 1, 0) }

// ruleB, ruleT and ruleR are the line under, over and at the right of a
// part, where the page has lines.
func ruleB(p *pal) style.Attr { return ruleIf(p, 0, 0, 1) }
func ruleT(p *pal) style.Attr { return ruleIf(p, 1, 0, 0) }
func ruleR(p *pal) style.Attr { return ruleIf(p, 0, 1, 0) }

func ruleIf(p *pal, top, right, bottom float32) style.Attr {
	if flat(p) {
		return style.BorderWidth(0)
	}
	return style.BorderWidth(top, right, bottom, 0)
}

// pagePane makes e, a list's detail, its page: the ground with room around
// its cards, or a sheet.
func pagePane(e ui.Element, p *pal) ui.Element {
	if !flat(p) {
		return e.Style(style.Background(p.sheet))
	}
	left := float32(0) // beside the list, which keeps it
	if ui.Untrack(sideStrip) {
		left = padGutter
	}
	if remoteUI() { // the focus's ground shows through, around the cards
		return e.Style(style.Padding(0, padGutter, padGutter, remoteHang))
	}
	return e.Style(style.Background(p.paper), style.Padding(0, padGutter, padGutter, left))
}

// remoteHang is a detail's room at its left and its list's at the right for
// a remote, for the ground of the focus to show there as at the other
// sides. The two do not overlap: the arrows go by where things are.
const remoteHang = 12
