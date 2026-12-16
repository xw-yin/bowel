package gpu

import (
	"math/rand/v2"
	"testing"
)

// TestCutOut checks that the parts cutOut leaves and the occluders cover
// vis whole, that no two parts overlap, as a blended pixel would be drawn
// twice, and that they spare what lies behind a board of cards.
func TestCutOut(t *testing.T) {
	const size = 400
	vis := Scissor{0, 0, size, size}
	check := func(occ []Scissor) int64 {
		t.Helper()
		parts := cutOut(nil, vis, occ)
		if len(parts) > maxParts {
			t.Fatalf("%d parts", len(parts))
		}
		var n [size][size]uint8
		var area int64
		for _, p := range parts {
			area += p.area()
			for y := p.Top; y < p.Bottom; y++ {
				for x := p.Left; x < p.Right; x++ {
					n[y][x]++
				}
			}
		}
		for y := range int32(size) {
			for x := range int32(size) {
				hidden := false
				for _, o := range occ {
					hidden = hidden || o.contains(Scissor{x, y, x + 1, y + 1})
				}
				if c := n[y][x]; c > 1 || c == 0 && !hidden {
					t.Fatalf("pixel %d,%d drawn %d times, hidden %v, by %v of %v", x, y, c, hidden, parts, occ)
				}
			}
		}
		return area
	}
	cards := []Scissor{{0, 0, 99, 400}, {101, 0, 400, 99}, {101, 101, 249, 400}, {251, 101, 400, 400}}
	if a := check(cards); a > 3000 {
		t.Errorf("draws %d pixels behind cards that leave gaps of 2", a)
	}
	if a := check([]Scissor{{-10, -10, 500, 500}}); a != 0 {
		t.Errorf("draws %d hidden pixels", a)
	}
	r := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		var occ []Scissor
		for range 1 + r.IntN(cullOccluders) {
			x, y := r.Int32N(size)-20, r.Int32N(size)-20
			occ = append(occ, Scissor{x, y, x + r.Int32N(300), y + r.Int32N(300)})
		}
		check(occ)
	}
}
