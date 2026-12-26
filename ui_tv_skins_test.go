package main

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/settings"
)

// tvSkinPages are what TestTVSkinShots takes of each skin: the four pages,
// Provider without providers, a route group open and a connection open in
// 活动.
var tvSkinPages = []struct {
	name string
	set  func(u *UI)
}{
	{"home", func(u *UI) {}},
	{"activity", func(u *UI) { u.page.Set("activity"); u.act.apply(actFixtureConns(), actFixtureLogs()) }},
	{"providers", func(u *UI) { u.page.Set("providers") }},
	{"providers-empty", func(u *UI) { u.page.Set("providers"); u.editSnap(func(s *Snapshot) { s.Providers = nil }) }},
	{"settings", func(u *UI) { u.page.Set("settings") }},
	{"group", func(u *UI) { u.home.open("routes", "ai") }},
	{"conn", func(u *UI) {
		u.page.Set("activity")
		u.act.open.Set("c04")
		u.act.apply(actFixtureConns(), actFixtureLogs())
	}},
}

// TestTVSkinShots draws every skin, light and dark, on a TV's 960×540dp
// screen, which lays out as the desktop's. With MOHO_TV_DESKTOP set it is
// the desktop's 1060×760 window instead, not on a TV, to compare before and
// after. Only with MOHO_SHOTS; each skin also gets a sheet of four.
func TestTVSkinShots(t *testing.T) {
	dir := os.Getenv("MOHO_SHOTS")
	if dir == "" {
		t.Skip()
	}
	w, h, tv := float32(960), float32(540), true
	if os.Getenv("MOHO_TV_DESKTOP") != "" {
		w, h, tv = 1060, 760, false
	}
	was := onTV
	onTV, tvOwn = tv, tv
	defer func() { onTV, tvOwn = was, was }()
	only := os.Getenv("MOHO_TV_SKIN")
	for _, k := range allSkins() {
		if only != "" && !strings.Contains(","+only+",", ","+k.id+",") {
			continue
		}
		for _, dark := range []bool{false, true} {
			if f := k.fixed(); f != "" && dark != (f == "dark") {
				continue
			}
			name := k.id + map[bool]string{false: "-light", true: "-dark"}[dark]
			var imgs []image.Image
			for _, pg := range tvSkinPages {
				u := fixtureUI()
				u.editSnap(func(s *Snapshot) {
					s.Settings = settings.Defaults.Clone()
					skinPick(&s.Settings, k.id)
				})
				pg.set(u)
				tt := ui.NewTesterWith(u.view, w, h, ui.TesterOptions{Dark: dark})
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
				shot(t, tt, name+"-"+pg.name)
				imgs = append(imgs, tt.Image())
				noUntracked(t, tt)
			}
			for i := 0; i < len(imgs); i += 4 {
				sheet(t, filepath.Join(dir, "sheet-"+name+"-"+string(rune('a'+i/4))+".png"), imgs[i:min(i+4, len(imgs))])
			}
		}
	}
}

// sheet saves up to four images two by two.
func sheet(t *testing.T, path string, imgs []image.Image) {
	b := imgs[0].Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()*2+8, b.Dy()*2+8))
	draw.Draw(out, out.Bounds(), image.NewUniform(image.Black), image.Point{}, draw.Src)
	for i, m := range imgs {
		at := image.Pt((i%2)*(b.Dx()+8), (i/2)*(b.Dy()+8))
		draw.Draw(out, m.Bounds().Sub(m.Bounds().Min).Add(at), m, m.Bounds().Min, draw.Src)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, out); err != nil {
		t.Fatal(err)
	}
}

// TestTVSkinLook: on a TV every skin's muted text reads at 4.5:1 on its paper,
// its cards and the focus's lift, its faint marks at 2.6:1, and faint words
// under the focus at 4.5:1 too; off a TV the palette is the
// skin's own, and 代理's board lists as many rows as before.
func TestTVSkinLook(t *testing.T) {
	was := onTV
	defer func() { onTV, tvOwn = was, was }()
	for _, k := range allSkins() {
		for _, base := range []*pal{k.light, k.dark} {
			if base == nil {
				continue
			}
			onTV, tvOwn = false, false
			if tvLook(base) != base || homeRows(4) != 4 {
				t.Fatalf("%s: off a TV the look changed", k.id)
			}
			onTV, tvOwn = true, true
			p := tvLook(base)
			for _, bg := range []s.Color{p.paper, p.card, tvLifted(p)} {
				if c := contrast(p.mute, bg); c < tvMuteContrast {
					t.Errorf("%s dark=%v: muted text %.2f:1", k.id, p.dark, c)
				}
				if c := contrast(p.faint, bg); c < tvFaintContrast {
					t.Errorf("%s dark=%v: faint %.2f:1", k.id, p.dark, c)
				}
			}
			// What the focus lifts keeps its words: the faint ones too (a mode
			// not in use, an arrow that can't move) read as body text there.
			if c := contrast(p.faint, tvLifted(p)); c < tvMuteContrast {
				t.Errorf("%s dark=%v: faint words on the focus %.2f:1", k.id, p.dark, c)
			}
			// Faint stays a step under muted, never over it.
			for _, bg := range []s.Color{p.paper, p.card, tvLifted(p)} {
				if f, m := contrast(p.faint, bg), contrast(p.mute, bg); f > m+.01 {
					t.Errorf("%s dark=%v: faint %.2f:1 stronger than muted %.2f:1", k.id, p.dark, f, m)
				}
			}
			if p.ink != base.ink || p.accent != base.accent || homeRows(4) != 3 {
				t.Errorf("%s: a TV changed more than the muted and faint", k.id)
			}
		}
	}
}
