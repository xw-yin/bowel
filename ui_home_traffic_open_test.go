package main

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
)

// routeInk counts the pixels of r in img drawn in a route group's color.
func routeInk(img image.Image, r image.Rectangle, cols []style.Color) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			pr, pg, pb, _ := img.At(x, y).RGBA()
			for _, c := range cols {
				d := abs32(float32(pr>>8)-float32(c.R)) + abs32(float32(pg>>8)-float32(c.G)) + abs32(float32(pb>>8)-float32(c.B))
				if d < 36 {
					n++
					break
				}
			}
		}
	}
	return n
}

// TestTrafficOpensClean: opening 流量分析 on the board, the rows of
// 路由组 squeezed above it never draw over its head on the way (they
// flew over its title and 连接 for 520 ms), and at rest no row cut short
// shows its color over the cell's top edge (ux050 P1-2).
func TestTrafficOpensClean(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	actPhoneSettle(tt)
	p := skinByID(themeSkin).pal(false)
	var cols []style.Color
	// The groups 路由组's compact rows draw, each with its color down
	// the side (compactRouteRows): 直连's gray reads as text, so it is left out.
	for _, r := range u.proxiedRoutes() {
		cols = append(cols, p.routeColor(r.ID))
	}
	cols = append(cols, p.routeColor(routes.Default))
	u.home.open("traffic", "")
	type frame struct {
		at    int
		img   image.Image
		title ui.Rect
		ok    bool
	}
	var frames []frame
	at := 0
	for _, ms := range []int{65, 65, 65, 65, 65, 65, 65, 65, 600} {
		at += ms
		tt.Advance(time.Duration(ms) * time.Millisecond)
		tt.Frame()
		title, ok := tt.Find("流量分析")
		frames = append(frames, frame{at, tt.Image(), title, ok})
		shot(t, tt, fmt.Sprintf("traffic-open-%03d", at))
	}
	last := frames[len(frames)-1]
	if !last.ok {
		t.Fatalf("no 流量分析: %q", tt.Texts())
	}
	// The head is where the cell is in that frame: it grows up into
	// 路由组's place, whose rows rightly show above it on the way.
	headOf := func(title ui.Rect) (image.Rectangle, int) {
		top := int(title.Y) - 35 // the open cell's top edge, over its kicker
		return image.Rect(int(title.X)-20, top+2, int(title.X+title.W), int(title.Y+title.H)+6), top
	}
	for _, f := range frames {
		if !f.ok {
			continue
		}
		head, _ := headOf(f.title)
		if n := routeInk(f.img, head, cols); n > 0 {
			t.Errorf("%d ms: %d pixels of a group's color over 流量分析's head %v", f.at, n, head)
		}
	}
	_, top := headOf(last.title)
	title := last.title
	edge := image.Rect(int(title.X)-20, top-12, int(title.X)+40, top)
	if n := routeInk(last.img, edge, cols); n > 0 {
		t.Errorf("at rest: %d pixels of a cut row's color over the cell's top edge %v", n, edge)
	}
	// The squeezed 主控 above-left keeps its list's last line whole: only
	// 路由组's rows end at the cell's padding.
	if r, ok := tt.Find("自动选最快"); !ok {
		t.Errorf("no 自动选最快 at rest: %q", tt.Texts())
	} else if low, want := lastInkRow(last.img, r), r.Y+.7*r.H; float32(low) < want {
		t.Errorf("自动选最快 at %v is cut at y=%d, its glyphs reach past %.1f", r, low, want)
	}
}

// lastInkRow is the lowest row of r in img with a dark pixel, text's.
func lastInkRow(img image.Image, r ui.Rect) int {
	low := -1
	for y := int(r.Y); y < int(r.Y+r.H)+1; y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			pr, pg, pb, _ := img.At(x, y).RGBA()
			if pr>>8+pg>>8+pb>>8 < 450 {
				low = y
				break
			}
		}
	}
	return low
}
