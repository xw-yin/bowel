package ui

import (
	"runtime"
	"time"

	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// How pages slide over each other, as a phone's stack of screens shows
// them, by a transition (router.go) or a gesture (router_swipe.go): the
// page in front stands on a sheet, as tall as the window where the view
// takes all the room between the system's bars, with a shadow and a line
// along its edge, and the page beneath moves less, darkened by a dim
// between the two, less and less as the one in front goes. They are
// elements of the stage, hidden at rest.

const (
	// slideUnder is how far the page beneath goes, in percent of its width.
	slideUnder = 30
	// slideDim is how dark the dim is under a page that covers it, in the
	// light theme and in the dark one, where darkness shows less.
	slideDim, slideDimDark = 0.1, 0.35
)

// slideAnimation is how pages slide: on iOS fast at first with a long end,
// as UIKit's stacks move, elsewhere easing out over slideTime.
var slideAnimation = func() Animation {
	if runtime.GOOS == "ios" {
		return Animation{Duration: 500 * time.Millisecond, Ease: CubicBezier(0.32, 0.72, 0, 1)}
	}
	return Animation{Duration: slideTime, Ease: EaseOut}
}()

// throwMost is the longest a page goes on once a finger let it go.
const throwMost = 350 * time.Millisecond

// slideStyles are the styles of the pages, the sheet and the dim, x of the
// way back.
type slideStyles struct{ upper, lower, sheet, dim cstyle }

// pageSlide poses the pages of a view.
type pageSlide struct {
	slideStyles
	side  float32 // 1, or -1 right to left
	shade float32
}

// makeLayers makes the sheet and the dim, hidden, in the stage.
func (v *routeView) makeLayers() {
	v.dim = Box().Hidden(true).IgnoreInput(true).AccessHidden(true)
	v.sheet = Box().Hidden(true).IgnoreInput(true).AccessHidden(true)
}

// layer shows page pg over the others of the stage, on the sheet, the dim
// under it.
func (v *routeView) layer(pg *routePage) {
	e := v.c.e
	for _, el := range [3]Element{v.dim, v.sheet, pg.frame} {
		e.unlink(el.id)
		e.insert(v.stage.id, el.id, 0)
	}
	v.dim.Hidden(false)
	v.sheet.Hidden(false)
}

// hideLayers hides the sheet and the dim, the pages at rest.
func (v *routeView) hideLayers() {
	for _, el := range [2]Element{v.dim, v.sheet} {
		if el.Valid() && v.c.e.n(el.id).flags&flagHidden == 0 {
			v.stillElement(el)
			el.Hidden(true)
		}
	}
}

// stageReach returns how far the stage's pages reach past it under the
// system's bars at the top and the bottom, as it takes all the room
// between them, and whether it is as wide as the window.
func (v *routeView) stageReach() (top, bottom float32, wide bool) {
	e := v.c.e
	r := e.absRect(v.stage.id)
	near := func(a, b float32) bool { return a-b < 1 && b-a < 1 }
	if wide = near(r.X, 0) && near(r.W, e.width); !wide {
		return 0, 0, false
	}
	if t := float32(e.insets.Top); near(r.Y, t) {
		top = t
	}
	if b := float32(e.insets.Bottom); near(r.Y+r.H, e.height-b) {
		bottom = b
	}
	return top, bottom, true
}

// slide readies the stage for a page sliding over another, and returns
// how they are posed.
func (v *routeView) slide() pageSlide {
	e := v.c.e
	page := pageStyle()
	top, bottom, wide := v.stageReach()
	if wide {
		// The window cuts the pages, which reach under its bars.
		v.stage.baseStyle(page)
	} else {
		v.stage.baseStyle(page, style.Overflow(style.Clip))
	}
	over := func(top, bottom float32, as ...style.Attr) cstyle {
		return e.styles.resolveAttrs(append([]style.Attr{style.Position(style.Absolute), style.Top(-top), style.Bottom(-bottom), style.Left(0), style.Right(0)}, as...)...)
	}
	s := pageSlide{side: 1, shade: slideDim}
	line := style.RGBA(0, 0, 0, 0.08)
	if e.theme.Dark {
		s.shade, line = slideDimDark, style.RGBA(255, 255, 255, 0.12)
	}
	if e.rtlAt(v.stage.id) {
		s.side = -1
	}
	s.upper = e.styles.resolveAttrs(page, style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0))
	s.lower = e.styles.resolveAttrs(page)
	s.sheet = over(top, bottom, style.Background(style.Palette.Background),
		style.Shadow(style.BoxShadow{Spread: 1 / max(e.scale, 1), Color: line}, style.BoxShadow{Blur: 24, Color: style.RGBA(0, 0, 0, 0.18)}))
	s.dim = over(top, bottom, style.Background(style.RGBA(0, 0, 0, 1)))
	return s
}

// at returns the styles with the page in front x of the way back, from 0,
// where it covers the other, to 1.
func (s *pageSlide) at(x float32) slideStyles {
	pose := func(c cstyle, percent float32) cstyle {
		c.Pose.XPercent = percent * s.side
		c.mark(sa.UPoseXPercent)
		return c
	}
	dim := s.dim
	dim.Opacity = style.Frac(s.shade * (1 - x))
	dim.mark(sa.UOpacity)
	return slideStyles{upper: pose(s.upper, 100*x), sheet: pose(s.sheet, 100*x), lower: pose(s.lower, -slideUnder*(1-x)), dim: dim}
}

// throwAnimation is anim for a page a finger let go with way of its width
// left to go, at speed widths a second: as fast at first as the finger
// went, for no longer than anim takes nor a blink.
func throwAnimation(anim Animation, way, speed float32) Animation {
	most := anim.Duration
	if most <= 0 {
		most = anim.Spring.SettleTime()
	}
	most = min(most, throwMost)
	d := most
	if speed > 0 {
		// EaseOut, a cubic, sets off at three times its mean speed.
		d = time.Duration(3 * way / speed * float32(time.Second))
	}
	return Animation{Duration: max(120*time.Millisecond, min(d, most)), Ease: EaseOut}
}
