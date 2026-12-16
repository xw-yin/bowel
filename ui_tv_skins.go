package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// A TV lays out as the desktop does, at 960×540dp (ui_tv.go), and is read
	// from a sofa two or three meters away: what a skin draws faintly or
	// lays over the window is weighed for that here. Nothing here changes
	// what a desktop or a phone draws: each asks tvMode first.
)

// tvMuteContrast and tvFaintContrast are what a TV's muted and faint
// colors keep against the paper and the cards: muted text is read, so
// it reads as body text must (4.5:1); faint is the line and the empty
// mark, which a TV's own contrast and the distance would otherwise lose.
const (
	tvMuteContrast  = 4.5
	tvFaintContrast = 2.6
)

// tvLook is p as a TV draws the main window: its muted and faint colors
// taken toward the ink until they read on the paper and on the cards.
// Off a TV it is p.
func tvLook(p *pal) *pal {
	if !tvMode() {
		return p
	}
	q := *p
	lift := tvLifted(p)
	q.mute = readable(p.mute, p.ink, tvMuteContrast, p.paper, p.card, lift)
	// Faint marks the empty and the unchosen; under the focus they are
	// words read there (a mode not in use, an arrow that can't move), so on
	// the lift they read as muted text does.
	q.faint = readable(readable(p.faint, p.ink, tvFaintContrast, p.paper, p.card), p.ink, tvMuteContrast, lift)
	// Taken toward the ink that far, faint may pass muted; it stays a
	// step under it, at most muted itself.
	for _, bg := range []s.Color{p.paper, p.card, lift} {
		if contrast(q.faint, bg) > contrast(q.mute, bg) {
			q.faint = q.mute
			break
		}
	}
	return &q
}

// readable is col taken toward ink, in small steps, until it stands at
// least want:1 against each of bgs; col itself when it already does.
func readable(col, ink s.Color, want float64, bgs ...s.Color) s.Color {
	enough := func(c s.Color) bool {
		for _, bg := range bgs {
			if contrast(c, bg) < want {
				return false
			}
		}
		return true
	}
	for t := float32(0); t < 1; t += .05 {
		if c := col.Mix(ink, t); enough(c) {
			return c
		}
	}
	return ink
}

// homeRows is how many rows a cell of 代理's board lists, of the n it
// would: on a TV, 540dp tall, the cells along the bottom hold three
// above their last line, which more would run over.
func homeRows(n int) int {
	if tvMode() {
		return min(n, 3)
	}
	return n
}

// The Christmas skin on a TV (skins.go): the window lays none of its
// decoration on a TV (tvPlain), but the map still draws its scene, whose
// foot the TV's short window fills with the day's traffic and the legend.

// christmasTree is where the decorated tree stands in the map's scene r,
// and how tall. On a TV, 540dp tall, the map is short and the day's
// traffic and the routes' legend fill its foot: the tree would stand on
// them, so a TV has none.
func christmasTree(r ui.Rect) (x, h float32, ok bool) {
	if tvMode() {
		return 0, 0, false
	}
	return r.X + r.W*.71, 104, true
}

// christmasPine says whether a small pine stands at at (a share of the
// map's width) in its scene: on a TV not at the right, where the routes'
// legend is.
func christmasPine(at float32) bool { return !tvMode() || at < .75 }
