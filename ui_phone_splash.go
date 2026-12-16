package main

// The phone's opening: on a cold start the logo's line draws itself on
// the paper, and as soon as the core and the first snapshot are in, or
// at the latest a second on, it fades into the home. It takes no press:
// what is under it can be used at once.

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	splashDraw  = 450 * time.Millisecond  // the line drawing itself
	splashLeast = 550 * time.Millisecond  // shown at least, the line done
	splashMost  = 1100 * time.Millisecond // shown at most, ready or not
	splashFade  = 250 * time.Millisecond
)

// phoneSplash draws the opening over the window, until it is done: once,
// as the window's view is made.
func (u *UI) phoneSplash(p *pal) {
	c := ui.Current()
	done := u.phone.splashDone
	if done.Peek() {
		return
	}
	// drawn is how much of the line is drawn, 0 to 1; shown the opening's
	// opacity, which goes to 0 as it leaves.
	drawn := ui.NewAnimated(0, ui.Animation{Duration: splashDraw, Ease: ui.CubicBezier(.32, .72, 0, 1)})
	shown := ui.NewAnimated(1, ui.Animation{Duration: splashFade, Ease: ui.Linear, NonMotion: true})
	ready := func() bool {
		st := u.snap.Get().Core.State
		return st != "" && st != "starting"
	}
	least, out := false, false
	leave := func() {
		if out {
			return
		}
		out = true
		shown.Set(0)
		c.After(splashFade, func() { done.Set(true) })
	}
	c.Post(func() { drawn.Set(1) })
	c.After(splashLeast, func() {
		least = true
		if ui.Untrack(ready) {
			leave()
		}
	})
	c.After(splashMost, leave)
	ui.Watch(ready, func(r, _ bool) {
		if r && least {
			leave()
		}
	})
	ui.Show(func() bool { return !done.Get() }, func() {
		ui.Overlay(func() {
			ui.Column().Key("splash").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Background(p.paper), ui.LiveOpacity(shown), style.Align(style.Center), style.Justify(style.Center)).IgnoreInput(true).AccessHidden(true).Children(func() {
				logoDrawing(p.ink, 96, drawn.Get).Style(style.Scale(func() float32 { return .94 + .06*drawn.Get() }))
			})
		})
	})
}

// logoDrawing is logoMark with only the first part of its line, frac of
// it, drawn; it follows frac.
func logoDrawing(col style.Color, h float32, frac func() float32) ui.Element {
	const x0, y0, span = 15 - logoWidth/2, 18 - logoWidth/2, 182 - 18 + logoWidth
	s := h / span
	w := (185 - 15 + logoWidth) * s
	e := ui.Box().Style(style.Width(w), style.Height(h), style.NoShrink(true))
	ui.Watch(frac, func(float32, float32) { e.Repaint() })
	return e.Draw(func(pt *ui.Painter, r ui.Rect) {
		n := int(float32(len(logoPoints)/2) * ui.Untrack(frac))
		if n < 2 {
			return
		}
		var line ui.Path
		for i := 0; i < n; i++ {
			x, y := r.X+(float32(logoPoints[2*i])-x0)*s, r.Y+(float32(logoPoints[2*i+1])-y0)*s
			if i == 0 {
				line.MoveTo(x, y)
			} else {
				line.LineTo(x, y)
			}
		}
		line.Cap(ui.RoundCap).Join(ui.RoundJoin)
		pt.StrokePath(&line, logoWidth*s, col)
	})
}
