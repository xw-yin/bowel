package main

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// TestPhoneMapStripNames: the map strip at the top of the phone's home
// shows how fast traffic comes in, and names the places on it, not only
// you and the exit in use. No name covers another, a mark, the speed or
// the strip's edge; one that can't sit clear is left out, never drawn
// over something. At two phone sizes, light and dark, in three skins and
// the two with marks of their own (box, cross), in Chinese and English.
func TestPhoneMapStripNames(t *testing.T) {
	defer i18n.Set("zh")
	for _, lang := range []string{"zh", "en"} {
		for _, k := range []struct {
			skin string
			dark bool
		}{{"paper", false}, {"paper", true}, {"obsidian", true}, {"riso", false}, {"machine", false}, {"samaritan", false}} {
			for _, size := range [][2]int{{390, 844}, {360, 740}} {
				i18n.Set(lang)
				u, fixed := skinned(fixtureUI(), k.skin)
				u.tick.Update(func(k *Tick) { k.Down = 2_540_000 })
				tt := ui.NewTesterWith(u.view, float32(size[0]), float32(size[1]), ui.TesterOptions{Dark: k.dark || fixed})
				tt.SetInsets(32, 0, 16, 0)
				phoneSettle(tt)
				var box, speed ui.Rect
				var names []mapName
				mapTrace = func(r ui.Rect, n []mapName) { box, names = r, slices.Clone(n) }
				phoneSpeedTrace = func(r ui.Rect) { speed = r }
				tt.Frame()
				tt.Frame()
				mapTrace, phoneSpeedTrace = nil, nil
				at := fmt.Sprintf("%s-%s-%s-%dx%d", lang, k.skin, map[bool]string{false: "light", true: "dark"}[k.dark || fixed], size[0], size[1])
				shot(t, tt, "phone-map-"+at)
				if speed.W == 0 || !inside(speed, box) {
					t.Errorf("%s: the speed %+v is not on the strip %+v", at, speed, box)
				}
				if !tt.HasText("↓ " + fmtRate(u.tick.Peek().Down)) {
					t.Errorf("%s: no speed on the strip: %q", at, tt.Texts())
				}
				edge := ui.Rect{X: box.X + 6, Y: box.Y + 4, W: box.W - 12, H: box.H - 8}
				shown := 0
				var you bool
				for i, n := range names {
					if n.label.W == 0 {
						continue // left out
					}
					if n.text == "你" {
						you = true
					} else {
						shown++
					}
					if !inside(n.label, edge) {
						t.Errorf("%s: %s %+v leaves the strip %+v", at, n.text, n.label, box)
					}
					if meets(n.label, speed) {
						t.Errorf("%s: %s %+v covers the speed %+v", at, n.text, n.label, speed)
					}
					for j, o := range names {
						if j > i && o.label.W > 0 && meets(n.label, o.label) {
							t.Errorf("%s: %s %+v covers %s %+v", at, n.text, n.label, o.text, o.label)
						}
						if j != i && meets(n.label, o.mark) {
							t.Errorf("%s: %s %+v covers the mark of %s %+v", at, n.text, n.label, o.text, o.mark)
						}
					}
				}
				if !you {
					t.Errorf("%s: 你 has no name: %+v", at, names)
				}
				// The fixture's exits are in four places: the one in use
				// and at least two others are named.
				if shown < 3 {
					t.Errorf("%s: %d places named, want 3 or more: %+v", at, shown, names)
					noUntracked(t, tt)
				}
			}
		}
	}
}
