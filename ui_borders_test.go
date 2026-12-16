package main

import (
	"bytes"
	"image"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/settings"
)

// TestBordersTwisted: with twisted borders the board draws its lines,
// which straight ones don't, and a cell focused and let go leaves the
// board as it was: its wall twists out again. (The wall's own shape is
// TestWobblyFrame's.) The board's live chart, which moves with the
// clock, is left out of the comparisons.
func TestBordersTwisted(t *testing.T) {
	defer func(f func() time.Time) { uiNow = f }(uiNow)
	now := time.Now()
	uiNow = func() time.Time { return now } // the map's night stays put
	u := windowFixture(t)
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone(); s.Settings.Borders = "twisted" })
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(time.Second)
	step := func() {
		tt.Frame()
		tt.Advance(2 * time.Second)
	}
	borders := func(b string) {
		u.editSnap(func(s *Snapshot) { s.Settings.Borders = b })
		step()
	}
	twisted := tt.Image()
	var live image.Rectangle
	for range 3 {
		step()
		live = live.Union(changed(twisted, tt.Image()))
	}
	// The rings round the map's exits may be a little wider in between.
	live = live.Inset(-4)
	u.home.x.Set("hero")
	step()
	u.home.x.Set("")
	step()
	if n := differ(twisted, tt.Image(), live); n != 0 {
		t.Errorf("%d pixels left changed after the focus went: the wall stays", n)
	}
	borders("straight")
	if n := differ(twisted, tt.Image(), live); n == 0 {
		t.Error("twisted borders draw nothing straight ones don't: no lines between the cells")
	}
	noUntracked(t, tt)
}

// changed is the box round the pixels a and b, the same size, differ in.
func changed(a, b *image.RGBA) image.Rectangle {
	var r image.Rectangle
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

// differ is how many pixels a and b, the same size, differ in outside
// skip, by more than blending rounds off.
func differ(a, b *image.RGBA, skip image.Rectangle) int {
	n := 0
	for i := 0; i+3 < len(a.Pix); i += 4 {
		x, y := i/4%a.Rect.Dx(), i/4/a.Rect.Dx()
		if image.Pt(x, y).In(skip) {
			continue
		}
		for c := range 4 {
			if d := int(a.Pix[i+c]) - int(b.Pix[i+c]); d > 4 || d < -4 {
				n++
				break
			}
		}
	}
	return n
}

// TestWobblyFrame: the wall keeps within its swing of the edge, its
// corners' middles cut it into four sides in order, and the paths built
// from it close round the cell.
func TestWobblyFrame(t *testing.T) {
	r := ui.Rect{X: 10, Y: 20, W: 300, H: 200}
	pts, cuts := wobblyFrame(r, wallRound, wallSwing, wallWave, 0)
	if len(pts) == 0 {
		t.Fatal("no wall")
	}
	const eps = .01
	for _, q := range pts {
		if q[0] < r.X-wallSwing-eps || q[0] > r.X+r.W+wallSwing+eps || q[1] < r.Y-wallSwing-eps || q[1] > r.Y+r.H+wallSwing+eps {
			t.Fatalf("point %v strays from %+v", q, r)
		}
	}
	for i := 1; i < 4; i++ {
		if cuts[i] <= cuts[i-1] {
			t.Errorf("cuts out of order: %v", cuts)
		}
	}
	// The top right corner's middle is up and to the right of the cell's middle.
	if q := pts[cuts[0]]; q[0] < r.X+r.W-wallRound || q[1] > r.Y+wallRound {
		t.Errorf("top right cut at %v", q)
	}
	var wp wallPaths
	wp.build(r, r, wallSwing, 0)
	for i := range 4 {
		if b := wp.wall[i].Bounds(); b.W <= 0 && b.H <= 0 {
			t.Errorf("side %d has no line", i)
		}
		// A side's strip is thin across its edge.
		ob := wp.out[i].Bounds()
		if thin := min(ob.W, ob.H); thin > wallRound+lineReach+wallSwing+1 {
			t.Errorf("side %d's paper is %+v, not a strip", i, ob)
		}
	}
	if !wp.out[0].Contains(r.X+r.W/2, r.Y-lineReach+.5) || wp.out[0].Contains(r.X+r.W/2, r.Y+wallSwing+1) {
		t.Error("the paper above the top is not outside the line")
	}
	// Flat, nothing bulges past the edge.
	wp.build(r, r, 0, 0)
	for i := range 4 {
		if b := wp.in[i].Bounds(); b.W > 0 && b.H > 0 {
			t.Errorf("side %d bulges flat: %+v", i, b)
		}
	}
}

func TestSettingsBorders(t *testing.T) {
	s := settings.Defaults.Clone()
	if s.Borders != "straight" {
		t.Errorf("default borders %q, want straight", s.Borders)
	}
	for _, b := range []string{"", "straight", "twisted"} {
		s.Borders = b
		if err := s.Validate(); err != nil {
			t.Errorf("borders %q: %v", b, err)
		}
	}
	s.Borders = "wiggly"
	if s.Validate() == nil {
		t.Error("unknown borders pass")
	}
}

// TestTwistedExpandNoPathSpill ensures expanding and switching cells with
// twisted borders at 2x DPI does not overflow the shared mask atlas into CPU
// pathSpill (previously caused by L-shaped W×H line paths).
func TestTwistedExpandNoPathSpill(t *testing.T) {
	var logs bytes.Buffer
	prevOut := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(prevOut)

	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone(); s.Settings.Borders = "twisted" })
	tt := ui.NewTester(u.view, 1280, 800)
	tt.SetScale(2)
	tt.Advance(time.Second)

	for _, cell := range []string{"routes", "traffic", "map", ""} {
		u.home.x.Set(cell)
		for range 25 {
			tt.Advance(16 * time.Millisecond)
		}
	}
	if strings.Contains(logs.String(), "drawing paths on the CPU") {
		t.Fatalf("twisted borders spilled paths to CPU during expand/switch:\n%s", logs.String())
	}
}
