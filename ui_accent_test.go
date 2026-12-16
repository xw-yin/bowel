package main

import (
	"math"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/settings"
)

// TestAccent: text on the accent is its own hue, dark or light as reads
// (inkOn), a pale accent leaves lines to ink, and each preset has a color
// that reads on the paper it is drawn on.
func TestAccent(t *testing.T) {
	for _, a := range accentPresets {
		if !settings.ValidAccent(a.hex) {
			t.Errorf("preset %s is not a valid setting", a.hex)
		}
	}
	p := lightPal
	p.setAccent("#ECFF8A") // typed in, drawn as it is
	if p.accent != s.Hex("#ECFF8A") || !darkOfHue(p.onAccent, p.accent) || p.accentLine != p.ink {
		t.Errorf("pale: %v, text %v, line %v", p.accent, p.onAccent, p.accentLine)
	}
	p.setAccent("#DDFB4C")
	if p.accent != s.Hex("#7A9E00") || p.accentLine != p.accent {
		t.Errorf("lime on paper: %v, line %v", p.accent, p.accentLine)
	}
	d := darkPal
	d.setAccent("#DDFB4C")
	if d.accent != s.Hex("#DDFB4C") {
		t.Errorf("lime on graphite: %v", d.accent)
	}
	for _, a := range accentPresets {
		if a.hex == "ink" {
			continue
		}
		for _, base := range []pal{lightPal, darkPal} {
			q := base
			q.setAccent(a.hex)
			if c := contrast(q.accent, q.paper); c < 2.5 {
				t.Errorf("%s (dark %v): %v is %.2f:1 on its paper", a.hex, q.dark, q.accent, c)
			}
			if c := contrast(q.onAccent, q.accent); c < 4.5 {
				t.Errorf("%s (dark %v): text on it is %.2f:1", a.hex, q.dark, c)
			}
		}
	}
	p.setAccent("#4B3BF5")
	if l, _, _ := oklchOf(p.onAccent); l < .97 || contrast(p.onAccent, p.accent) < 4.5 || p.accentLine != p.accent {
		t.Errorf("indigo: text %v, line %v", p.onAccent, p.accentLine)
	}
	p.setAccent("ink")
	if p.accent != p.ink || p.onAccent != p.paper {
		t.Errorf("ink: %v on %v", p.onAccent, p.accent)
	}
	for _, bad := range []string{"", "DDFB4C", "#DDFB4", "#GGGGGG", "lime"} {
		if settings.ValidAccent(bad) {
			t.Errorf("%q passes as a theme color", bad)
		}
	}
}

func TestAccentShots(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	for _, a := range []string{"#4B3BF5", "#FF6A3D"} {
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) { s.Settings.Accent = a })
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
		tt.Frame()
		shot(t, tt, "accent-"+a[1:])
	}
}

// darkOfHue says whether text is a dark of fill's own hue that reads on
// it: neither black nor gray, at 4.5:1 or more.
func darkOfHue(text, fill s.Color) bool {
	tl, tc, th := oklchOf(text)
	_, _, fh := oklchOf(fill)
	dh := math.Abs(float64(th - fh))
	dh = math.Min(dh, 360-dh)
	return tl < .5 && tc > .01 && dh < 12 && contrast(text, fill) >= 4.5
}

// TestInkOn: the text on a fill is its hue in the dark, or the skin's
// colored ink where that reads, or near white on a dark fill; never
// under 4.5:1 where black or white reaches it.
func TestInkOn(t *testing.T) {
	gray := s.Hex("#151413")
	lime := s.Hex("#DDFB4C")
	if c := inkOn(lime, gray); !darkOfHue(c, lime) || contrast(c, lime) < 7 {
		t.Errorf("on lime: %v, %.1f:1", c, contrast(c, lime))
	}
	pink := s.Hex("#FF48A0")
	if c := inkOn(pink, s.Hex("#1b2466")); c != s.Hex("#1b2466") {
		t.Errorf("riso's pink takes its blue ink, not %v", c)
	}
	if c := inkOn(pink, gray); !darkOfHue(c, pink) {
		t.Errorf("pink with a gray ink: %v, %.1f:1", c, contrast(c, pink))
	}
	red := s.Hex("#B3261E")
	if c := inkOn(red, gray); contrast(c, red) < 4.5 || c == s.Hex("#ffffff") {
		t.Errorf("on red: %v, %.1f:1", c, contrast(c, red))
	}
	// A red whose white only just reads keeps plain white.
	if c := inkOn(s.Hex("#E0242B"), gray); c != s.Hex("#ffffff") {
		t.Errorf("on a bright red: %v", c)
	}
}

// TestToContrast: the map's dots stand as far from the ground in every
// skin, whatever its ink's contrast.
func TestToContrast(t *testing.T) {
	for i := range skins {
		for _, p := range []*pal{skins[i].light, skins[i].dark} {
			if p == nil {
				continue
			}
			dot := toContrast(p.ink, p.paper, 1.6).Over(p.paper)
			if c := contrast(dot, p.paper); c < 1.5 || c > 1.7 {
				t.Errorf("%s (dark %v): dots %.2f:1 on paper", skins[i].id, p.dark, c)
			}
			if c := contrast(p.mute, dot); c < 1.6 {
				t.Errorf("%s (dark %v): muted text %.2f:1 on the dots", skins[i].id, p.dark, c)
			}
		}
	}
}

// TestPhoneAccentSwatchFingerTarget: on a phone the theme colors are
// pressed by a finger: each swatch takes at least 44×44, not the desktop's
// 26 (ux050 P1-3).
func TestPhoneAccentSwatchFingerTarget(t *testing.T) {
	u := fixtureUI()
	u.page.Set("settings")
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	if err := tt.Click("外观"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "phone-look-accent")
	for _, a := range accentPresets {
		r, ok := tt.Find(a.zh)
		if !ok {
			t.Fatalf("no swatch %s: %q", a.zh, tt.Texts())
		}
		if r.W < 44 || r.H < 44 {
			t.Errorf("swatch %s is %vx%v, want at least 44x44", a.zh, r.W, r.H)
		}
		if r.X+r.W > phoneW {
			t.Errorf("swatch %s runs off the screen: %v", a.zh, r)
		}
	}
}

// TestPhoneAccentDotSeen: on a phone each theme color is a dot about 26
// across, not 17 lost in its 44 press, and only the one in use is ringed
// (ux050 P1-3).
func TestPhoneAccentDotSeen(t *testing.T) {
	u := fixtureUI()
	u.page.Set("settings")
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	if err := tt.Click("外观"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	img := tt.Image()
	ink := skinByID(themeSkin).pal(false).ink
	cur := u.shownSettings().Accent
	near := func(x, y int, c s.Color) bool {
		pr, pg, pb, _ := img.At(x, y).RGBA()
		return math.Abs(float64(pr>>8)-float64(c.R))+math.Abs(float64(pg>>8)-float64(c.G))+math.Abs(float64(pb>>8)-float64(c.B)) < 40
	}
	for _, a := range accentPresets {
		if a.hex == "ink" {
			continue
		}
		r, ok := tt.Find(a.zh)
		if !ok {
			t.Fatalf("no swatch %s: %q", a.zh, tt.Texts())
		}
		col := s.Hex(accentHex(a.hex, false))
		y := int(r.Y + r.H/2)
		dot, ring := 0, 0
		for x := int(r.X); x < int(r.X+r.W); x++ {
			switch {
			case near(x, y, col):
				dot++
			case near(x, y, ink):
				ring++
			}
		}
		// 26 less the dot's 1 px edge on each side.
		if dot < 23 {
			t.Errorf("swatch %s: its dot is %d px across, want 26", a.zh, dot)
		}
		if on := strings.EqualFold(cur, a.hex); on && ring == 0 {
			t.Errorf("swatch %s is in use but shows no ring", a.zh)
		} else if !on && ring > 0 {
			t.Errorf("swatch %s is not in use but shows %d px of ring", a.zh, ring)
		}
	}
}
