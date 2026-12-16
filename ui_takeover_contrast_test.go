package main

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// TestBoardRowsReadNotTakenOver: not taken over, 开发者配置's first rows on
// the board (the two ways, 局域网, 网关, 开发工具) are off, and their names
// still read as text against the cell, 4.5:1 at least; they were drawn in
// faint, a mark's color, at about 2:1 (ux050 P1-2).
func TestBoardRowsReadNotTakenOver(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Takeover.On = false; s.Takeover.Lan = false })
	u.home.devOpen.Set(true)
	tt := ui.NewTester(u.view, 1060, 760)
	actPhoneSettle(tt)
	shot(t, tt, "takeover-rows-off")
	p := skinByID(themeSkin).pal(false)
	img := tt.Image()
	words := []string{wayWord("sys"), wayWord("tun"), lanWord(), i18n.T("开发工具", "Dev tools")}
	if gatewaySupported() {
		words = append(words, gatewayWord())
	}
	for _, w := range words {
		r, ok := tt.Find(w)
		if !ok {
			t.Errorf("no %s on the board: %q", w, tt.Texts())
			continue
		}
		// The darkest pixel of the word is its color, over the cell.
		best := 1.0
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				if k := contrast(style.Color{R: c.R, G: c.G, B: c.B, A: 255}, p.paper); k > best {
					best = k
				}
			}
		}
		if best < 4.5 {
			t.Errorf("%s at %v reads %.2f:1 against the cell, want 4.5:1", w, r, best)
		}
	}
}
