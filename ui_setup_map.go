package main

// The first run's ground: the world in dots, as the board's map draws it.
// The logo comes up in dots first, as if out of water, and rings go out
// from its middle: the dots set out for the land as the first comes to
// them, each taking as long, the far ones so faster, and more rings go
// over the land as it takes shape. A wave runs over them while a source is
// added, and then the places its nodes are in light up, the world turned so
// that they are clear of the steps. A TV's has fewer dots, larger.

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/geo"
)

const (
	setupMapLat0, setupMapLat1 = -56, 78 // Antarctica is left out
	setupMapLon                = 47      // the longitude in the middle, before there are nodes: the Americas at the left, under the steps
	setupMapMost               = 12      // places named

	setupRiseTime = 1400 * time.Millisecond // the logo comes up
	setupHoldTime = 160 * time.Millisecond  // is there
	setupPartTime = 2300 * time.Millisecond // and parts into the land
)

// setupBox is where the world is drawn in r, and the share of r's width the
// places are brought to: beside the steps where there is room, else in the
// strip over them, down to top. ok is false where that leaves too little.
func setupBox(r ui.Rect, narrow bool, top float32) (world ui.Rect, from, to float32, ok bool) {
	const shape = float32(setupMapLat1-setupMapLat0) / 360 * 1.25 // taller than equirectangular, whose north looks flat
	if !narrow {
		w := max(r.W, r.H*.8/shape)
		h := w * shape
		return ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}, .62, .93, true
	}
	const head = 44 // the bar with 设置
	room := top - 16 - (r.Y + head)
	if room < 80 {
		return ui.Rect{}, 0, 0, false
	}
	w := max(r.W, min(room/shape, r.W*1.7))
	h := w * shape
	return ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + head + (room-h)/2, W: w, H: h}, .1, .86, true
}

// setupPlaces are the places the nodes are in, the one with the most first.
func setupPlaces(nodes []NodeView) []Place {
	var out []Place
	count := map[string]int{}
	for _, n := range nodes {
		pl := n.Where.Place
		if pl == nil || pl.Lat == 0 && pl.Lon == 0 {
			continue
		}
		if count[pl.City]++; count[pl.City] == 1 {
			out = append(out, *pl)
		}
	}
	slices.SortStableFunc(out, func(a, b Place) int { return cmp.Compare(count[b.City], count[a.City]) })
	return out
}

// setupTurn is the longitude to have in the middle of the world, w wide in
// an area of width area, for as many of places as can be to be within from
// and to of the area's width; the least turn from setupMapLon that does it.
func setupTurn(places []Place, w, area, from, to float32) float64 {
	best, most := float64(setupMapLon), -1.0
	if len(places) == 0 || w <= 0 || area <= 0 {
		return best
	}
	for turn := 0; turn <= 180; turn += 5 {
		for _, mid := range []float64{setupMapLon + float64(turn), setupMapLon - float64(turn)} {
			in := 0.0
			for _, pl := range places {
				if x := .5 + float32(wrap180(pl.Lon-mid)/360)*w/area; x >= from && x <= to {
					in++
				}
			}
			if in > most {
				best, most = mid, in
			}
		}
	}
	return best
}

// wrap180 is d degrees of longitude as the short way round.
func wrap180(d float64) float64 { return d - 360*math.Round(d/360) }

// setupDot is a dot of the land, or of the logo: there, high is how far
// it stands over the line's edges, 1 along its middle, as on a round tube,
// along where on the line it is, 0 to 1, and size how large it is of them.
type setupDot struct{ x, y, high, along, size float32 }

// inSlabs orders dots by columns from left to right, each from the top, so
// that the dots as far in two such orders are about as far across and down:
// what goes from one to the other keeps its neighbors.
func inSlabs(dots []setupDot) {
	const slabs = 24
	slices.SortFunc(dots, func(a, b setupDot) int { return cmp.Or(cmp.Compare(a.x, b.x), cmp.Compare(a.y, b.y)) })
	for i := range slabs {
		slices.SortFunc(dots[i*len(dots)/slabs:(i+1)*len(dots)/slabs], func(a, b setupDot) int {
			return cmp.Or(cmp.Compare(a.y, b.y), cmp.Compare(a.x, b.x))
		})
	}
}

// logoGrains are the dots of the logo in its own units (logoPoints'),
// strewn over it as evenly as they can be in no rows: each no nearer to
// another than logoGrain, and no room left for one more.
var logoGrains = sync.OnceValue(func() []setupDot {
	const box, tries = 200, 30000
	const half = float32(logoWidth) / 2
	const cell = logoGrain / math.Sqrt2 // holds one at most
	cells := int(math.Ceil(box / cell))
	points := len(logoPoints)/2 - 1
	rnd := rand.New(rand.NewPCG(7, 11)) // the same each time
	var out []setupDot
	grid := make([]int32, cells*cells) // the dot there, from 1
	for range tries {
		// Near a point of the line, so on it.
		on := rnd.IntN(points + 1)
		far, turn := half*float32(math.Sqrt(rnd.Float64())), rnd.Float64()*2*math.Pi
		x, y := float32(logoPoints[2*on])+far*float32(math.Cos(turn)), float32(logoPoints[2*on+1])+far*float32(math.Sin(turn))
		if x < 0 || y < 0 || x >= box || y >= box {
			continue
		}
		cx, cy := int(x/cell), int(y/cell)
		free := true
		for gy := max(0, cy-2); free && gy <= min(cells-1, cy+2); gy++ {
			for gx := max(0, cx-2); free && gx <= min(cells-1, cx+2); gx++ {
				if i := grid[gy*cells+gx]; i > 0 {
					dx, dy := out[i-1].x-x, out[i-1].y-y
					free = dx*dx+dy*dy >= logoGrain*logoGrain
				}
			}
		}
		if !free {
			continue
		}
		near, at := half*half, -1
		for k := range points {
			ax, ay := float32(logoPoints[2*k]), float32(logoPoints[2*k+1])
			vx, vy := float32(logoPoints[2*k+2])-ax, float32(logoPoints[2*k+3])-ay
			f := float32(0)
			if l := vx*vx + vy*vy; l > 0 {
				f = max(0, min(1, ((x-ax)*vx+(y-ay)*vy)/l))
			}
			dx, dy := x-ax-vx*f, y-ay-vy*f
			if d := dx*dx + dy*dy; d < near {
				near, at = d, k
			}
		}
		if at < 0 {
			continue
		}
		out = append(out, setupDot{x: x, y: y, high: float32(math.Sqrt(float64(1 - near/(half*half)))),
			along: float32(at) / float32(points), size: .82 + .36*rnd.Float32()})
		grid[cy*cells+cx] = int32(len(out))
	}
	return out
})

// logoGrain is how near the logo's dots are to each other at the least.
const logoGrain = 2.9

// setupLogoDots are the dots of the logo in r, and how far apart.
func setupLogoDots(r ui.Rect) (out []setupDot, pitch float32) {
	s, ox, oy := setupLogoAt(r)
	if s <= 0 {
		return nil, 0
	}
	out = slices.Clone(logoGrains())
	for i := range out {
		out[i].x, out[i].y = ox+out[i].x*s, oy+out[i].y*s
	}
	inSlabs(out)
	return out, logoGrain * s
}

// rise is how dot d of the logo is with the water k of the way down: how
// far up it is, 0 to 1, and how far below its place and beside it, in
// pitches. The middle of the line comes up before its edges, one end
// before the other, and the water is not still.
func (d setupDot) rise(k float32) (up, below, beside float32) {
	t := max(0, min(1, k*1.5-d.along*.5))
	swell := float32(math.Sin(float64(d.x/24+d.y/37-k*13))) * (1 - t)
	water := 1.12 - 1.3*t + .16*swell
	up = smooth((d.high - water) / .4)
	return up, (1 - up) * 2.2, (1 - up) * swell * .6
}

// ripple is a ring going out from x, y, at radius at, wide across, with a
// second and a third behind it, each lower.
type ripple struct{ x, y, at, wide float32 }

// over is how high the water is at (x, y), 0 to 1, and which way is out.
func (w ripple) over(x, y float32) (high, outX, outY float32) {
	dx, dy := x-w.x, y-w.y
	d := float32(math.Hypot(float64(dx), float64(dy)))
	ring := func(at float32) float32 {
		if at <= 0 {
			return 0
		}
		v := (d - at) / w.wide
		return float32(math.Exp(-float64(v * v)))
	}
	if high = max(ring(w.at), .7*ring(w.at-3*w.wide), .45*ring(w.at-6*w.wide)); d > 1 {
		outX, outY = dx/d, dy/d
	}
	return high, outX, outY
}

// setupWorld draws the world behind the steps. narrow says they take the
// window's width, followed.
func (u *UI) setupWorld(p *pal, narrow func() bool) {
	box := ui.Box().Key("world").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).AccessHidden(true)
	size := box.Size()
	long := func(d time.Duration) ui.Animation { a := motion; a.Duration = d; return a }
	even := func(d time.Duration) ui.Animation { return ui.Animation{Duration: d, Ease: ui.Linear} } // eased dot by dot, and place by place
	up := animateIn(0, 1, even(setupRiseTime))
	apart := ui.NewAnimated(0, ui.Animation{Duration: setupPartTime, Ease: ui.Linear, Delay: setupHoldTime})
	ui.Watch(func() bool { return up.Get() >= 1 }, func(done, _ bool) {
		if done {
			apart.Set(1)
		}
	})
	places := ui.NewMemoFunc(func() []Place { return setupPlaces(u.snap.Get().Nodes) }, slices.Equal)
	lit := ui.AnimateTo(func() float32 {
		if u.setupReadyNow() && len(places.Get()) > 0 {
			return 1
		}
		return 0
	}, even(1400*time.Millisecond))
	mid := ui.AnimateTo(func() float32 {
		sz := size.Get()
		w, from, to, _ := setupBox(ui.Rect{W: sz.Width, H: sz.Height}, narrow(), sz.Height/3)
		return float32(setupTurn(places.Get(), w.W, sz.Width, from, to))
	}, long(1100*time.Millisecond))
	// The wave runs while a source is being added.
	var flow *ui.Animated
	ui.Show(func() bool { return u.pending("add") }, func() {
		flow = ui.Loop(2200*time.Millisecond, ui.Linear)
		ui.OnCleanup(func() { flow = nil; box.Repaint() })
		ui.Effect(func() { flow.Get(); box.Repaint() })
	})
	ui.Effect(func() {
		up.Get()
		apart.Get()
		places.Get()
		lit.Get()
		mid.Get()
		narrow()
		u.setup.bodySize.Get() // the steps moved, or grew
		box.Repaint()
	})
	var logo, dots []setupDot // the logo's and the land's, while one becomes the other in slabs
	var logoIn ui.Rect
	var logoPitch float32
	type landAt struct {
		world, r ui.Rect
		mid      float32
		slabs    bool
	}
	var landIn landAt
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		slim := narrow()
		var body ui.Rect
		if u.setup.body.Valid() {
			body = u.setup.body.LayoutBounds()
		}
		world, _, _, ok := setupBox(r, slim, body.Y)
		if !ok {
			return // the keyboard is up
		}
		beside := setupBeside(r.W)
		art := ui.Rect{X: r.X + r.W*(1-beside), Y: r.Y, W: r.W * beside, H: r.H}
		if slim {
			art = ui.Rect{X: r.X, Y: world.Y, W: r.W, H: world.H}
		}
		e := apart.Peek()
		if e < 1 && logoIn != art {
			logo, logoPitch = setupLogoDots(art)
			logoIn = art
		}
		if e <= 0 {
			k := up.Peek()
			for _, at := range logo {
				g, below, beside := at.rise(k)
				big := logoPitch * at.size * (.22 + .78*g)
				x, y := at.x+beside*logoPitch, at.y+below*logoPitch
				pt.Fill(ui.Rect{X: x - big/2, Y: y - big/2, W: big, H: big}, p.ink.Alpha(.16*min(1, k*8)*(1-g)+g), big/2)
			}
			return
		}

		m := float64(mid.Peek())
		pr := projection{lon0: m - 180, lon1: m + 180, lat0: setupMapLat0, lat1: setupMapLat1}
		pitch, d := float32(8), float32(2.75)
		switch {
		case slim:
			pitch, d = 6, 2
		case tvMode(): // seen from across a room, and drawn by a TV's GPU
			pitch, d = 11, 3.4
		}
		pitch = world.W / round(world.W/pitch) // the world meets itself
		pitch = max(pitch, world.W/260)        // a large screen has larger gaps, not more dots
		d *= max(1, pitch/8)
		ax, ay := pr.at(0, m-wrap180(m)) // a place on the map, so that the dots turn with it
		area := r
		area.Y, area.H = max(r.Y, world.Y), min(r.Y+r.H, world.Y+world.H)-max(r.Y, world.Y)
		if in := (landAt{world, r, mid.Peek(), e < 1}); in != landIn {
			landIn = in
			dots = dots[:0]
			landDots(pr, world, area, pitch, world.X+ax*world.W, world.Y+ay*world.H, func(x, y float32) { dots = append(dots, setupDot{x: x, y: y}) })
			if e < 1 {
				inSlabs(dots)
			}
		}

		// What the dots keep clear of: far around the steps, close by the
		// foot and 设置.
		quiet := func(x, y float32) float32 {
			far := float32(120)
			if slim {
				far = 28
			}
			v := smooth(outside(body, x, y) / far)
			for _, el := range []ui.Element{u.setup.foot, u.setup.gear} {
				if el.Valid() {
					v = min(v, max(0, (outside(el.LayoutBounds(), x, y)-4)/24))
				}
			}
			return v
		}

		type mark struct {
			x, y, k float32
			name    string
		}
		var marks []mark
		all := places.Peek()
		on := lit.Peek()
		for i := range all {
			// One after another, the last as lit comes to its end.
			step := min(float32(i), 8) / 8 * .5
			g := smooth((on - step) / .5)
			if g <= 0 {
				continue
			}
			fx, fy := pr.at(all[i].Lat, m+wrap180(all[i].Lon-m))
			x, y := world.X+fx*world.W, world.Y+fy*world.H
			if x < r.X+6 || x > r.X+r.W-6 || quiet(x, y) < .25 {
				continue
			}
			marks = append(marks, mark{x, y, g, geo.Display(all[i].City)})
		}

		ground := toContrast(p.ink, p.paper, 2.5)
		base := float32(ground.A) / 255
		const reach = 34
		ring := float32(-1)
		cx, cy := body.X+body.W/2, body.Y+body.H/2
		if flow != nil {
			ring = flow.Peek() * float32(math.Hypot(float64(r.W), float64(r.H))) * .85
		}
		// The rings from the middle of the logo, over the land as it comes
		// to be there, past the window's far corner shortly before the end.
		logoReach := max(1, min(art.W, art.H)*.36)
		heart := ripple{x: art.X + art.W/2, y: art.Y + art.H/2, wide: max(16, pitch*5)}
		far := float32(math.Hypot(float64(max(heart.x-r.X, r.X+r.W-heart.x)), float64(max(heart.y-r.Y, r.Y+r.H-heart.y))))
		if slim {
			far = max(r.W, world.H) * .7
		}
		heart.at = (far + 4*heart.wide) * (e - .34) / .6 // as the first dots land
		q := pt.Scale()
		// Parting, there is one for each dot of whichever has more: the
		// logo's come apart into several, or several into one, where all but
		// one fade on the way.
		many, was := len(dots), -1
		if e < 1 && many > 0 {
			many = max(many, len(logo))
		}
		for i := range many {
			to := i * len(dots) / many
			extra := to == was
			was = to
			at := dots[to]
			alpha, col, x, y, big := base*quiet(at.x, at.y), p.ink, at.x, at.y, d
			tint := float32(0)
			var outX, outY float32 // of the wave it is on
			swept := false
			for _, mk := range marks {
				if dd := (x-mk.x)*(x-mk.x) + (y-mk.y)*(y-mk.y); dd < reach*reach*4 {
					tint = max(tint, mk.k*float32(math.Exp(-float64(dd)/(reach*reach))))
					if dd < 100 {
						alpha *= 1 - mk.k // the place's own dot is there
					}
				}
			}
			if ring >= 0 {
				high, ox, oy := (ripple{cx, cy, ring, 46}).over(x, y)
				if high > .01 && high > tint {
					tint, outX, outY, swept = high, ox, oy, true
				}
			}
			if tint > .02 {
				col = col.Mix(p.accentLine, tint)
				alpha += (min(1, alpha*3) - alpha) * tint
				big *= 1 + .5*tint
			}
			if e < 1 {
				// It sets out as the first ring comes to it, from the middle
				// of the logo to its ends, not all at once and not quite in
				// step; what has farther to go is faster.
				from := logo[i*len(logo)/many]
				off := float32(math.Hypot(float64(from.x-heart.x), float64(from.y-heart.y))) / logoReach
				late := .17*min(1, off) + .05*frac(float32(math.Mod(float64(i)*.6180339887, 1)))
				g := smooth((e - late) / .46)
				up, _, _ := from.rise(1)
				x, y = from.x+(x-from.x)*g, from.y+(y-from.y)*g
				if extra {
					alpha = 0
				}
				// On its way it passes under the words: not through them.
				clear, last := smooth(outside(body, x, y)/40), g*g*g*g
				last *= last // of the way: there, quiet alone says
				alpha = ((1-g)*(.16*(1-up)+up)*(1-.45*smooth(g/.15)) + alpha*g) * (clear + (1-clear)*last)
				// Off the logo it is small at once, so that where many pass
				// they do not close into a blot.
				light := smooth(g / .15)
				big = logoPitch*from.size*(.22+.78*up)*(1-light) + big*1.15*light*(1-g) + big*light*g
				if high, ox, oy := heart.over(x, y); high > .01 {
					high *= 1 - smooth((e-.86)/.14) // it settles
					x, y = x+ox*high*pitch*1.7, y+oy*high*pitch*1.7
					big *= 1 + .8*high*g
					alpha = min(1, alpha*(1+1.9*high*g))
				}
			} else if swept {
				x, y = x+outX*tint*pitch*.7, y+outY*tint*pitch*.7
			} else {
				x, y = round(x*q)/q, round(y*q)/q
			}
			if alpha > .01 {
				pt.Fill(ui.Rect{X: x - big/2, Y: y - big/2, W: big, H: big}, col.Alpha(min(1, alpha)), big/2)
			}
		}

		// The places, and the names of those with room for one.
		var taken []ui.Rect
		for _, mk := range marks {
			taken = append(taken, ui.Rect{X: mk.x - 6, Y: mk.y - 6, W: 12, H: 12})
			halo, dot := 20*mk.k, 8*mk.k
			pt.Fill(ui.Rect{X: mk.x - halo/2, Y: mk.y - halo/2, W: halo, H: halo}, p.accentLine.Alpha(.2), halo/2)
			pt.Fill(ui.Rect{X: mk.x - dot/2, Y: mk.y - dot/2, W: dot, H: dot}, p.accentLine, dot/2)
		}
		face := style.Of(style.FontSize(textMeta), style.FontWeight(500))
		named := 0
		for i, mk := range marks {
			if named == setupMapMost {
				break
			}
			l := pt.ShapeText(mk.name, face, 0)
			for _, x := range []float32{mk.x + 11, mk.x - 11 - l.Width} {
				at := ui.Rect{X: x, Y: mk.y - l.Height/2, W: l.Width, H: l.Height}
				clash := at.X < r.X+8 || at.X+at.W > r.X+r.W-8 || quiet(at.X, mk.y) < .25 || quiet(at.X+at.W, mk.y) < .25
				for j, b := range taken {
					clash = clash || j != i && at.X < b.X+b.W && b.X < at.X+at.W && at.Y < b.Y+b.H && b.Y < at.Y+at.H
				}
				if clash {
					continue
				}
				pt.Fill(ui.Rect{X: at.X - 3, Y: at.Y - 1, W: at.W + 6, H: at.H + 2}, p.paper.Alpha(.86*mk.k), p.r(radiusTag))
				pt.Text(l, at.X, at.Y, p.ink.Alpha(mk.k))
				taken = append(taken, at)
				named++
				break
			}
		}
	})
}
