package skinpack

import (
	"bytes"
	"image"
	_ "image/png" // packs' images
	"math"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Shapes are the particles' shapes, which the engine draws (a pack can't
// add one), by their number in particleShader's data.
var Shapes = map[string]float32{"dot": 0, "star6": 1, "petal": 2, "square": 3}

// particlesOf draws a field of falling things. Each has a hashed depth
// from 0 (far) to 1 (near); size, speed, sway and alpha go from the first
// value to the second with it, size eased by depth². Go works out where
// each is; the GPU draws them all in one call (particleShader).
func (d *drawer) particlesOf(o *Obj) {
	density := d.num(o.Get("density"))
	if density < 100 {
		density = 100
	}
	n := int(d.W * d.H / density)
	d.particles += n
	if d.pt == nil || n == 0 {
		return
	}
	shapes := []float32{0}
	if list, ok := d.res(o.Get("shapes")).([]any); ok && len(list) > 0 {
		shapes = shapes[:0]
		for _, s := range list {
			shapes = append(shapes, Shapes[d.str(s)])
		}
	}
	starAbove := float32(2)
	if o.Has("starAbove") {
		starAbove = d.num(o.Get("starAbove"))
	}
	s0, s1 := d.pairOr(o.Get("size"), 1, 2)
	v0, v1 := d.pairOr(o.Get("speed"), 10, 40)
	w0, w1 := d.pairOr(o.Get("sway"), 0, 0)
	a0, a1 := d.pairOr(o.Get("alpha"), .3, .8)
	spin := float64(d.num(o.Get("spin")))
	col := d.col(o.Get("color"))
	fall := d.str(o.Get("fall"))
	t := d.env.Time
	k := max(d.unit, .5)
	W, H := d.W, d.H
	if fall == "left" || fall == "right" {
		W, H = H, W
	}
	in := shader.Instances{Rects: make([]ui.Rect, 0, n), Data: make([]float32, 0, n*4), Stride: 4}
	for i := 0; i < n; i++ {
		depth := Hash(5*i + 3)
		size := (s0 + (s1-s0)*depth*depth) * k
		speed := float64(v0 + (v1-v0)*depth)
		span := H + 20
		y := -10 + float32(math.Mod(float64(Hash(5*i+1)*span)+t*speed, float64(span)))
		sway := float32(math.Sin(t*(.4+.5*float64(Hash(5*i+4)))+float64(Hash(5*i+2))*6.28)) * (w0 + (w1-w0)*depth)
		x := Hash(5*i)*W + sway
		shape := shapes[0]
		if len(shapes) > 1 && depth > starAbove {
			shape = shapes[1]
		}
		switch shape {
		case 1:
			size *= 2.6
		case 2:
			size *= 2.2
		default:
			size *= 1.6 // a dot's soft edge
		}
		// x runs across the fall and y along it; turned for the others.
		switch fall {
		case "up":
			y = H - y
		case "right":
			x, y = y, x
		case "left":
			x, y = H-y, x
		}
		turn := t*spin + float64(Hash(i))*6.28
		in.Rects = append(in.Rects, ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size})
		in.Data = append(in.Data, a0+(a1-a0)*depth, shape, float32(math.Cos(turn)), float32(math.Sin(turn)))
	}
	particleShader().DrawInstances(d.pt, in, shader.Options{Uniforms: map[string]any{"Col": col}})
}

func (d *drawer) pairOr(v any, a, b float32) (float32, float32) {
	if l, ok := d.res(v).([]any); ok && len(l) == 2 {
		return d.num(l[0]), d.num(l[1])
	}
	return a, b
}

// particleShader draws a particle in its quad. Its data: opacity, its
// shape (Shapes), and the cosine and sine of the way it is turned. A dot
// is soft and round; a star6 three lines through its middle, the first
// along its turn; a petal an ellipse along its turn; a square a square.
// It is compiled when particles are first drawn, which most skins have none
// of.
var particleShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Col vec4

func Fragment(dst vec4, pos vec2) vec4 {
	a := instanceData(0)
	shape := instanceData(1)
	d := vec2(instanceData(2), instanceData(3))
	s := rectSize()
	p := pos - s/2
	r := s.x / 2
	px := 1 / pixelScale()
	cov := 1 - smoothstep(r*0.35, r, length(p))
	if shape > 0.5 && shape < 1.5 {
		d2 := vec2(d.x*0.5-d.y*0.8660254, d.x*0.8660254+d.y*0.5)
		d3 := vec2(-d.x*0.5-d.y*0.8660254, d.x*0.8660254-d.y*0.5)
		l := min(abs(p.x*d.y-p.y*d.x), min(abs(p.x*d2.y-p.y*d2.x), abs(p.x*d3.y-p.y*d3.x)))
		w := max(r*0.09, px*0.6)
		cov = (1 - smoothstep(w, w+px, l)) * (1 - smoothstep(r-px, r, length(p)))
	}
	if shape > 1.5 && shape < 2.5 {
		q := vec2(p.x*d.x+p.y*d.y, -p.x*d.y+p.y*d.x)
		e := length(q / vec2(r, r*0.55))
		cov = 1 - smoothstep(1-px/r, 1, e)
	}
	if shape > 2.5 {
		q := vec2(p.x*d.x+p.y*d.y, -p.x*d.y+p.y*d.x)
		m := max(abs(q.x), abs(q.y))
		cov = 1 - smoothstep(r*0.7-px, r*0.7, m)
	}
	alpha := Col.a * a * cov
	return vec4(Col.rgb*alpha, alpha)
}
`)
})

// bitmap is a pack's image, decoded once.
func (p *Pack) bitmap(src string) *ui.Bitmap {
	if src == "" {
		return nil
	}
	p.mu.Lock()
	if bm, ok := p.images[src]; ok {
		p.mu.Unlock()
		return bm
	}
	p.mu.Unlock()
	var bm *ui.Bitmap
	if data, err := p.readFile(src); err == nil {
		if strings.HasSuffix(strings.ToLower(src), ".png") {
			if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
				bm = ui.NewBitmap(img)
			}
		} else if b, err := ui.DecodeBitmap(data); err == nil {
			bm = b
		}
	}
	p.mu.Lock()
	if p.images == nil {
		p.images = map[string]*ui.Bitmap{}
	}
	p.images[src] = bm
	p.mu.Unlock()
	return bm
}
