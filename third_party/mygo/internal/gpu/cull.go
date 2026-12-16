package gpu

import (
	"math"

	"github.com/egoist/mygo/internal/scene"
)

// Occlusion culling. A later opaque fill replaces what the ops before it
// drew inside the part of its shape where its coverage is exactly 1, and
// blending it leaves nothing of the destination (the destination times
// one minus the source's alpha, plus the source), so an op whose pixels all
// lie in that part never shows. Windows stack such fills (a page, a panel
// on it, a card on that), and a renderer shading every layer of a window
// spends its fill rate on pixels that are overwritten: 1.9 ms of GPU time
// for each full-window layer on an M1 Pro at 3456×2000.
//
// planCull finds those ops in a pass over the scene backwards, which keeps
// the few largest occluders seen so far, and Build leaves the ops out. Of a
// large fill that they hide in part, Build draws the part that shows
// (exposed): a phone's pages lie on each other between the status bar and
// the home indicator, over a window that shows only under those. The
// result is identical to drawing them; the rules that make it so are in
// occluderOf and visibleOf.

// cullOccluders is how many occluders the backward pass keeps. The largest
// cover the most; a bound keeps the pass linear in the ops.
const cullOccluders = 8

// cullMargin returns how far, in pixels, the antialiased edge of an op with
// the transform m reaches out of its rectangle: a pixel whose center is
// within half a pixel of the edge is covered in part, and the shader draws
// one more around a quad it maps. A transformed quad is grown by the map's
// reach in the shader (see its vertex stage), a pixel or two.
func cullMargin(m scene.Affine) float32 {
	if m.Set {
		return 3
	}
	return 1
}

type cullInfo struct {
	// vis holds what the op can change: its bounds within its clip's
	// scissor rectangle. Empty for ops that cannot be culled.
	vis Scissor
	// occ is the part of the frame the op, as an occluder, certainly
	// covers whole: empty unless it qualifies.
	occ Scissor
	// barrier tells that the op reads the frame drawn so far (an effect
	// with a backdrop), so what comes after it cannot hide what came
	// before.
	barrier bool
}

// shadowSupport returns the rectangle, in the shadow's own units, outside
// which the shadow op draws nothing: its box (the caster's, for an inner
// shadow), grown by the blur. The vertex shaders grow the quad of a shadow by
// 3 sigma + 1 = 1.5 blur + 1 before mapping it, and the blur is evaluated in
// those units, so a transform scales the reach with the rest of the shape:
// the margin is added here, before the map, not in device pixels after it.
// 2 blur + 1 has slack over the shader's growth. addShadow's reach (3 sigma)
// is the same bound, as the shader has it.
func shadowSupport(op *scene.Op) scene.Rect {
	r := op.Rect
	if op.Inset {
		r = op.Cast
	}
	// Negative blur is a hard shadow, as Build clamps its sigma to zero.
	g := 2*max(op.Blur, 0) + 1
	return scene.Rect{X: r.X - g, Y: r.Y - g, W: r.W + 2*g, H: r.H + 2*g}
}

// squareFill reports whether op, a fill, has square corners and no
// transform: its coverage is then the area of each pixel inside it, which
// is exactly 0 in the pixels it does not reach and 1 in those it holds.
func squareFill(op *scene.Op) bool {
	return !op.Transform.Set && op.Radii == [4]float32{}
}

// trimmable reports whether op, a fill, draws the same pixels in pieces as
// whole, and is worth drawing without the part others hide: vis, what it
// can change, is large.
func trimmable(op *scene.Op, vis Scissor) bool {
	return squareFill(op) && op.Paint == scene.PaintSolid && (op.BorderColor.A == 0 || !scene.HasBorder(op.Border)) && vis.area() >= opaqueMin
}

// trimEnds returns s without its ends that the occluders occ cover whole.
func trimEnds(s Scissor, occ []Scissor) Scissor {
	for again := true; again && !s.Empty(); {
		again = false
		for _, o := range occ {
			was := s
			if o.Left <= s.Left && o.Right >= s.Right {
				if o.Top <= s.Top {
					s.Top = max(s.Top, o.Bottom)
				}
				if o.Bottom >= s.Bottom {
					s.Bottom = min(s.Bottom, o.Top)
				}
			}
			if o.Top <= s.Top && o.Bottom >= s.Bottom {
				if o.Left <= s.Left {
					s.Left = max(s.Left, o.Right)
				}
				if o.Right >= s.Right {
					s.Right = min(s.Right, o.Left)
				}
			}
			if s.Empty() {
				return Scissor{}
			}
			again = again || s != was
		}
	}
	return s
}

// exposed returns the parts of vis that the occluders occ leave to show, as
// one rectangle, or two where one of them crosses vis between its ends.
// What they cover of the parts too, as a panel inside them, stays in.
func exposed(vis Scissor, occ []Scissor) [2]Scissor {
	s := trimEnds(vis, occ)
	var parts [2]Scissor
	left := s.area()
	for _, o := range occ {
		a, b := s, s
		switch {
		case o.Left <= s.Left && o.Right >= s.Right && o.Top > s.Top && o.Bottom < s.Bottom && !o.Empty():
			a.Bottom, b.Top = o.Top, o.Bottom
		case o.Top <= s.Top && o.Bottom >= s.Bottom && o.Left > s.Left && o.Right < s.Right && !o.Empty():
			a.Right, b.Left = o.Left, o.Right
		default:
			continue
		}
		a, b = trimEnds(a, occ), trimEnds(b, occ)
		if n := a.area() + b.area(); n < left {
			parts, left = [2]Scissor{a, b}, n
		}
	}
	if parts == ([2]Scissor{}) {
		parts[0] = s
	}
	return parts
}

// maxParts is how many pieces a translucent fill is drawn in at most, each
// an instance of the same draw call, and partMin how many pixels the hole
// an occluder makes in it must spare for the pieces around it.
const (
	maxParts = 16
	partMin  = 4096
)

// cutOut appends to out, emptied, the parts of vis that the occluders occ
// leave to show, as rectangles that do not overlap: what shows of a panel
// behind a board of cards, the gaps between them. Unlike exposed, it cuts
// occluders out of the middle, which takes more pieces: for fills that are
// blended, as a renderer shades every pixel of those, hidden or not.
func cutOut(out []Scissor, vis Scissor, occ []Scissor) []Scissor {
	out = append(out[:0], vis)
	for _, o := range occ {
		if o.Empty() {
			continue
		}
		spared, n := int64(0), len(out)
		for _, p := range out {
			if h := o.intersect(p); !h.Empty() {
				spared += h.area()
				n--
				for _, left := range p.Around(h) {
					if !left.Empty() {
						n++
					}
				}
			}
		}
		if spared < partMin || n > maxParts {
			continue
		}
		for i, end := 0, len(out); i < end; {
			p := out[i]
			h := o.intersect(p)
			if h.Empty() {
				i++
				continue
			}
			// The last not yet looked at takes its place, and one of those
			// made the place of that.
			end--
			out[i], out[end] = out[end], out[len(out)-1]
			out = out[:len(out)-1]
			for _, left := range p.Around(h) {
				if !left.Empty() {
					out = append(out, left)
				}
			}
		}
	}
	return out
}

// Around returns p without hole, which lies in it: above, below, and left
// and right of the hole between those.
func (p Scissor) Around(hole Scissor) [4]Scissor {
	return [4]Scissor{
		{p.Left, p.Top, p.Right, hole.Top},
		{p.Left, hole.Bottom, p.Right, p.Bottom},
		{p.Left, hole.Top, hole.Left, hole.Bottom},
		{hole.Right, hole.Top, p.Right, hole.Bottom},
	}
}

// partRange is where the parts of an op are in Builder.partRects: none for
// an op drawn whole.
type partRange struct{ lo, hi int32 }

// part returns r within p, whose sides are whole pixels: those of p that
// lie outside r, as a fill's between pixels do, leave r's own.
func (p Scissor) part(r scene.Rect) scene.Rect {
	x0, y0 := max(r.X, float32(p.Left)), max(r.Y, float32(p.Top))
	x1, y1 := min(r.X+r.W, float32(p.Right)), min(r.Y+r.H, float32(p.Bottom))
	return scene.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// planCull sets b.culled to the ops that later opaque fills cover whole, and
// b.parts to the parts that show of the fills they cover in part.
func (b *Builder) planCull(s *scene.Scene) {
	n := len(s.Ops)
	if cap(b.culled) < n {
		b.culled, b.parts = make([]bool, n), make([]partRange, n)
	}
	b.culled, b.parts = b.culled[:n], b.parts[:n]
	clear(b.culled)
	clear(b.parts)
	b.partRects = b.partRects[:0]
	b.Culled = 0
	if b.NoCull || n < 2 {
		return
	}
	// Sprite and glyph-only scenes have nothing that can hide an earlier op.
	// Avoid their bounds pass and per-op planning storage entirely. This is
	// deliberately conservative: clipping and wide alpha are checked below.
	candidate := false
	for i := range s.Ops {
		op := &s.Ops[i]
		if op.Kind == scene.OpFill && op.Paint == scene.PaintSolid && op.Color.A == 255 &&
			!op.Transform.Set && (op.Opacity == 0 || op.Opacity == 1) {
			candidate = true
			break
		}
	}
	if !candidate {
		return
	}
	if cap(b.plan) < n {
		b.plan = make([]cullInfo, n)
	}
	plan := b.plan[:n]
	clear(plan)

	// Forwards: what each op can change, and what it certainly covers,
	// with the clips as Build keeps them.
	root := clip{rect: scene.Rect{X: -1e6, Y: -1e6, W: 2e6, H: 2e6}, bounds: scene.Rect{W: float32(s.Width), H: float32(s.Height)},
		scissor: Scissor{0, 0, int32(s.Width), int32(s.Height)}, maskSlot: -1}
	stack := append(b.planStack[:0], root)
	haveOccluder := false
	rp := &b.rp
	if rp.recording {
		if cap(rp.plan) < n {
			rp.plan = make([]cullCache, n)
		}
		rp.plan = rp.plan[:n]
		clear(rp.plan)
	}
	for i := range s.Ops {
		op := &s.Ops[i]
		cur := &stack[len(stack)-1]
		switch op.Kind {
		case scene.OpPushClip:
			stack = append(stack, b.pushed(s, cur, op, i))
			continue
		case scene.OpPopClip:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		if rp.recording {
			// An op as it was, within the same clip, can change and covers
			// what it did (replay.go).
			if c, ok := b.cachedPlan(i, cur); ok {
				plan[i] = c.info
				rp.plan[i] = *c
			} else {
				b.planOp(s, op, cur, &plan[i])
				rp.plan[i] = cullCache{ok: true, clip: clipCtx{cur.rect, cur.radii, cur.scissor}, masked: cur.masked, info: plan[i]}
			}
		} else {
			b.planOp(s, op, cur, &plan[i])
		}
		haveOccluder = haveOccluder || !plan[i].occ.Empty()
	}
	b.planStack = stack[:0]
	if !haveOccluder {
		return
	}

	// Backwards: an op inside an occluder after it is left out.
	var occ [cullOccluders]Scissor
	var area [cullOccluders]int64
	count := 0
	for i := n - 1; i >= 0; i-- {
		op := &s.Ops[i]
		pi := &plan[i]
		if pi.barrier {
			count = 0
			continue
		}
		if count > 0 {
			vis := pi.vis
			if op.Kind == scene.OpGlyphs {
				vis = b.glyphsVisibleCached(s, i, op, pi.vis)
			}
			if !vis.Empty() {
				for k := 0; k < count; k++ {
					if occ[k].contains(vis) {
						b.culled[i] = true
						b.Culled++
						break
					}
				}
				if op.Kind == scene.OpFill && !b.culled[i] && trimmable(op, vis) {
					lo := int32(len(b.partRects))
					if op.Color.A < 255 {
						b.cut = cutOut(b.cut, vis, occ[:count])
						b.partRects = append(b.partRects, b.cut...)
					} else {
						for _, p := range exposed(vis, occ[:count]) {
							if !p.Empty() {
								b.partRects = append(b.partRects, p)
							}
						}
					}
					switch n := len(b.partRects) - int(lo); {
					case n == 0:
						b.culled[i] = true
						b.Culled++
					case n == 1 && b.partRects[lo] == vis:
						b.partRects = b.partRects[:lo]
					default:
						b.parts[i] = partRange{lo, lo + int32(n)}
					}
				}
			}
		}
		if pi.occ.Empty() {
			continue
		}
		a := pi.occ.area()
		if count < cullOccluders {
			occ[count], area[count] = pi.occ, a
			count++
			continue
		}
		small := 0
		for k := 1; k < count; k++ {
			if area[k] < area[small] {
				small = k
			}
		}
		if a > area[small] {
			occ[small], area[small] = pi.occ, a
		}
	}
}

// planOp finds what op, a drawing op within cur, can change, what it
// certainly covers, and whether it reads what was drawn before it.
func (b *Builder) planOp(s *scene.Scene, op *scene.Op, cur *clip, p *cullInfo) {
	switch op.Kind {
	case scene.OpEffect:
		if int(op.Start) < len(s.Effects) && s.Effects[op.Start].Effect != nil && s.Effects[op.Start].Effect.Backdrop {
			p.barrier = true
		}
	case scene.OpFill:
		if op.Rect.Empty() {
			return
		}
		margin := cullMargin(op.Transform)
		if squareFill(op) {
			margin = 0
		}
		p.vis = visibleOf(cur.scissor, op.Transform.Bounds(op.Rect), margin)
		p.occ = b.occluderOf(s, op, cur)
	case scene.OpShadow:
		if op.Rect.Empty() && !(op.Inset && !op.Cast.Empty()) {
			return
		}
		p.vis = visibleOf(cur.scissor, op.Transform.Bounds(shadowSupport(op)), cullMargin(op.Transform))
	case scene.OpHole, scene.OpImage:
		if !op.Rect.Empty() {
			p.vis = visibleOf(cur.scissor, op.Transform.Bounds(op.Rect), cullMargin(op.Transform))
		}
	case scene.OpGlyphs:
		// The run's quads are measured in the backward pass, when an
		// occluder can hide them.
		p.vis = cur.scissor
	}
}

func (s Scissor) contains(o Scissor) bool {
	return s.Left <= o.Left && s.Top <= o.Top && s.Right >= o.Right && s.Bottom >= o.Bottom
}

// visibleOf returns the pixels that something within bounds, grown by margin
// for its antialiased edge, can change within the scissor rectangle sc.
func visibleOf(sc Scissor, bounds scene.Rect, margin float32) Scissor {
	if sc.Empty() {
		return Scissor{}
	}
	x0 := math.Max(math.Floor(float64(bounds.X-margin)), float64(sc.Left))
	y0 := math.Max(math.Floor(float64(bounds.Y-margin)), float64(sc.Top))
	x1 := math.Min(math.Ceil(float64(bounds.X+bounds.W+margin)), float64(sc.Right))
	y1 := math.Min(math.Ceil(float64(bounds.Y+bounds.H+margin)), float64(sc.Bottom))
	if !(x1 > x0 && y1 > y0) { // also NaN
		return Scissor{}
	}
	return Scissor{int32(x0), int32(y0), int32(x1), int32(y1)}
}

// glyphsVisibleCached is glyphsVisible of op i, which the last frame's
// same op within the same clip found, kept for the next frame.
func (b *Builder) glyphsVisibleCached(s *scene.Scene, i int, op *scene.Op, sc Scissor) Scissor {
	rp := &b.rp
	if !rp.recording || i >= len(rp.plan) || !rp.plan[i].ok {
		return glyphsVisible(s, op, sc)
	}
	c := &rp.plan[i]
	if !c.glyphsOK {
		c.glyphs, c.glyphsOK = glyphsVisible(s, op, sc), true
	}
	return c.glyphs
}

// glyphsVisible returns what a run of glyphs, an OpGlyphs, can change: the
// union of its glyphs' quads within the scissor rectangle sc of its clip.
func glyphsVisible(s *scene.Scene, op *scene.Op, sc Scissor) Scissor {
	if sc.Empty() || op.Start < 0 || int(op.End) > len(s.Glyphs) || op.Start >= op.End {
		return Scissor{}
	}
	var u scene.Rect
	first := true
	margin := float32(0)
	for i := range s.Glyphs[op.Start:op.End] {
		g := &s.Glyphs[int(op.Start)+i]
		r := scene.Rect{X: float32(math.Round(float64(g.X))), Y: float32(math.Round(float64(g.Y))), W: float32(g.UW), H: float32(g.VH)}
		if op.Transform.Set || g.Transform.Set {
			m := op.Transform.Mul(g.Transform)
			margin = max(margin, cullMargin(m))
			r = m.Bounds(r)
		} else {
			// Untransformed, as most are: its quad, by cullMargin.
			margin = max(margin, 1)
		}
		if first {
			u, first = r, false
			continue
		}
		x0, y0 := min(u.X, r.X), min(u.Y, r.Y)
		x1, y1 := max(u.X+u.W, r.X+r.W), max(u.Y+u.H, r.Y+r.H)
		u = scene.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	}
	if first {
		return Scissor{}
	}
	return visibleOf(sc, u, margin)
}

// occluderOf returns the pixels that the fill op, within cur, certainly
// paints with its own opaque color, or the empty rectangle. That takes a
// solid paint of alpha 1 and opacity 1, untransformed (so that the
// coverage is the plain rectangle's), under a clip that is a plain
// rectangle too (no mask, no rounded corners: their antialiased edge
// covers by less than 1). It excludes the antialiased edge and the curves
// of round corners, as a shadow's caster does (shadowCore), the pixels a
// square side between pixels covers in part, and a border's width, so the
// part left is all the fill's color.
func (b *Builder) occluderOf(s *scene.Scene, op *scene.Op, cur *clip) Scissor {
	if op.Transform.Set || op.Paint != scene.PaintSolid || op.Color.A != 255 || (op.Opacity != 0 && op.Opacity != 1) ||
		cur.masked || cur.radii != [4]float32{} || cur.scissor.Empty() {
		return Scissor{}
	}
	if w := b.wideOf(s, op.Wide); w != nil && w.Set&scene.WideColor != 0 && w.Color[3] != 1 {
		return Scissor{}
	}
	radii := scene.Corners(op.Rect, op.Radii, op.Continuous)
	core := shadowCore(op.Rect, radii, op.Continuous)
	bw := [4]float32{}
	if op.BorderColor.A != 0 {
		bw = op.Border
	}
	if radii == [4]float32{} {
		// Square corners: the pixels inside the border's inner edges, each
		// covered by 1 exactly.
		r := op.Rect
		core = Scissor{
			int32(math.Ceil(float64(max(r.X+bw[3], float32(cur.scissor.Left))))), int32(math.Ceil(float64(max(r.Y+bw[0], float32(cur.scissor.Top))))),
			int32(math.Floor(float64(min(r.X+r.W-bw[1], float32(cur.scissor.Right))))), int32(math.Floor(float64(min(r.Y+r.H-bw[2], float32(cur.scissor.Bottom))))),
		}
	} else if scene.HasBorder(bw) {
		w := int32(math.Ceil(float64(max(bw[0], bw[1], bw[2], bw[3]))))
		core = Scissor{core.Left + w, core.Top + w, core.Right - w, core.Bottom - w}
	}
	// The clip's rectangle covers whole the pixels inside it.
	inner := Scissor{
		int32(math.Ceil(float64(cur.rect.X))), int32(math.Ceil(float64(cur.rect.Y))),
		int32(math.Floor(float64(cur.rect.X + cur.rect.W))), int32(math.Floor(float64(cur.rect.Y + cur.rect.H))),
	}
	return core.intersect(cur.scissor).intersect(inner)
}
