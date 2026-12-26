package main

import (
	"image"
	"math"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// TestSkins: the skins are the settings' choices, in order; each palette
// is whole and reads, its own theme color included; a skin with one
// palette keeps its appearance.
func TestSkins(t *testing.T) {
	ids := make([]string, len(allSkins()))
	for i, k := range allSkins() {
		ids[i] = k.id
	}
	if !slices.Equal(ids, settings.SkinIDs()) {
		t.Fatalf("skins %v, settings %v", ids, settings.SkinIDs())
	}
	if !slices.Equal(builtinSkins, settings.BuiltinSkins) {
		t.Fatalf("built-in packs %v, settings' built-in skins %v", builtinSkins, settings.BuiltinSkins)
	}
	if allSkins()[0].id != settings.Defaults.Skin || skinByID("").id != settings.Defaults.Skin || skinByID("nope").id != settings.Defaults.Skin {
		t.Error("the default skin is not the first, or an unknown one is not it")
	}
	for _, k := range allSkins() {
		if !settings.ValidAccent(k.accent) {
			t.Errorf("%s: theme color %q", k.id, k.accent)
		}
		for _, base := range []*pal{k.light, k.dark} {
			if base == nil {
				continue
			}
			p := *base
			p.setAccent(k.accent)
			name := k.id + map[bool]string{false: "", true: " dark"}[p.dark]
			if p.font == "" || p.display == "" {
				t.Errorf("%s: no face", name)
			}
			if p.round < 0 || p.round > 2 {
				t.Errorf("%s: round %v", name, p.round)
			}
			if c := contrast(p.ink, p.paper); c < 7 {
				t.Errorf("%s: ink on paper is %.2f:1", name, c)
			}
			if c := contrast(p.mute, p.paper); c < 2.4 {
				t.Errorf("%s: muted text on paper is %.2f:1", name, c)
			}
			if c := contrast(p.onAccent, p.accent); c < 4.45 {
				t.Errorf("%s: text on its theme color is %.2f:1", name, c)
			}
			for _, id := range []string{"default", "ai", "media", "dev", "direct"} {
				if _, ok := p.route[id]; !ok {
					t.Errorf("%s: no color for route %s", name, id)
				}
			}
		}
	}
	s := settings.Defaults.Clone()
	s.Appearance = "light"
	if appearanceOf(s) != "light" {
		t.Errorf("paper, light: %s", appearanceOf(s))
	}
	skinPick(&s, "phosphor")
	if s.Skin != "phosphor" || s.Accent != "#46F08A" || appearanceOf(s) != "dark" {
		t.Errorf("phosphor: %s %s %s", s.Skin, s.Accent, appearanceOf(s))
	}
	if err := s.Validate(); err != nil {
		t.Error(err)
	}
	s.Skin = "chrome"
	if s.Validate() == nil {
		t.Error("an unknown skin passes")
	}
}

// TestSkinPick: a skin's card in the settings picks it and its theme
// color, and the windows draw in it at once.
func TestSkinPick(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	u.set.section.Set("look") // the skins are under 外观
	tt := ui.NewTesterWith(u.settingsView, 760, 3000, ui.TesterOptions{})
	tt.Advance(time.Second)
	if err := tt.Click("霓虹"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()
	s := u.shownSettings()
	if s.Skin != "neon" || s.Accent != "#FF3FA4" {
		t.Fatalf("after the card: skin %q, accent %q", s.Skin, s.Accent)
	}
	if !tt.HasText("这款皮肤只有深色") {
		t.Error("the appearance does not say the skin keeps the dark")
	}
	home := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	home.Frame()
	r, g, b, _ := home.Image().At(200, 370).RGBA()
	if q := skinByID("neon").dark.paper; r>>8 > uint32(q.R)+24 || g>>8 > uint32(q.G)+24 || b>>8 > uint32(q.B)+24 {
		t.Errorf("the main window draws %d %d %d, not on neon's paper", r>>8, g>>8, b>>8)
	}
	noUntracked(t, tt)
}

// TestMrRobotSkin: 黑客军团 keeps the dark and brings its red, with white
// on it; it is a terminal, in one face with square corners; its texture is
// its own; and the main window draws on its near-black paper, which the
// texture leaves dark.
func TestMrRobotSkin(t *testing.T) {
	k := skinByID("mrrobot")
	cursorBlink := time.Duration(k.pack.Twinkle) * time.Millisecond
	cursorBlinkAt := cursorBlink*1000 + cursorBlink/4 // a quarter into a step
	if k.id != "mrrobot" || k.fixed() != "dark" {
		t.Fatalf("skin %q keeps %q", k.id, k.fixed())
	}
	s := settings.Defaults.Clone()
	s.Appearance = "light"
	skinPick(&s, "mrrobot")
	if s.Accent != "#E0242B" || appearanceOf(s) != "dark" {
		t.Errorf("picked: accent %s, appearance %s", s.Accent, appearanceOf(s))
	}
	if err := s.Validate(); err != nil {
		t.Error(err)
	}
	p := *k.dark
	p.setAccent(k.accent)
	if p.onAccent != mygostyle.Hex("#ffffff") || p.accentLine != p.accent {
		t.Errorf("on its red: text %v, line %v", p.onAccent, p.accentLine)
	}
	if p.font != faceMono || p.display != faceMono || p.round != 0 {
		t.Errorf("face %q, display %q, round %v", p.font, p.display, p.round)
	}
	if p.pack.Surface("window") == nil {
		t.Fatal("no texture")
	}
	for _, col := range []mygostyle.Color{p.ink2, p.signal, p.good, p.warn, p.route["default"], p.route["ai"], p.route["media"], p.route["dev"]} {
		if c := contrast(col, p.paper); c < 4.5 {
			t.Errorf("%v on its paper is %.2f:1", col, c)
		}
	}
	u := fixtureUI()
	u.editSnap(func(v *Snapshot) { v.Settings = s })
	// The clock starts on a step of the blink, the same in every run.
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: true, Now: time.Unix(0, 0).Add(cursorBlinkAt)})
	tt.Frame()
	// Between the scan lines, in the middle, where the texture is lightest.
	r, g, b, _ := tt.Image().At(200, 370).RGBA()
	if q := p.paper; r>>8 > uint32(q.R)+24 || g>>8 > uint32(q.G)+24 || b>>8 > uint32(q.B)+24 {
		t.Errorf("the main window draws %d %d %d, not on its paper", r>>8, g>>8, b>>8)
	}
	// The cursor, bottom right: red half of the time, and all of it for a
	// desktop that asks for less motion.
	lit := func(tt *ui.Tester) bool {
		r, g, _, _ := tt.Image().At(1048, 745).RGBA()
		return r>>8 > 150 && g>>8 < 90
	}
	on := 0
	for i := 0; i < 4; i++ {
		tt.Advance(cursorBlink)
		if lit(tt) {
			on++
		}
	}
	if on != 2 {
		t.Errorf("the cursor shows in %d of 4 half blinks", on)
	}
	still := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: true, ReduceMotion: true})
	for i := 0; i < 4; i++ {
		still.Advance(cursorBlink)
		if !lit(still) {
			t.Fatal("the cursor blinks for a desktop that asks for less motion")
		}
	}
	// Nor when the user asked skins to hold still.
	u.editSnap(func(v *Snapshot) { v.Settings.SkinStill = true })
	held := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: true})
	for i := 0; i < 4; i++ {
		held.Advance(cursorBlink)
		if !lit(held) {
			t.Fatal("the cursor blinks with skins held still")
		}
	}
	noUntracked(t, tt)
}

// TestSkinMotionSwitch: the settings' skin page has a switch for skins'
// motion, on unless held still; turning it off holds them still, and that
// leaves the core alone.
func TestSkinMotionSwitch(t *testing.T) {
	u, dark := skinned(fixtureUI(), "christmas")
	u.set.section.Set("look")
	tt := ui.NewTesterWith(u.settingsView, 760, 2000, ui.TesterOptions{Dark: dark})
	tt.Advance(time.Second)
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "皮肤动效")
	if !ok {
		t.Fatalf("no switch for skins' motion among %q", tt.Texts())
	}
	if !sw.Checked {
		t.Error("skins' motion is off by default")
	}
	b := sw.Bounds
	tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	tt.Advance(time.Second)
	if !u.shownSettings().SkinStill {
		t.Fatal("turning the switch off does not hold skins still")
	}
	if sw, _ = tt.AccessByRole(ui.RoleSwitch, "皮肤动效"); sw.Checked {
		t.Error("the switch still says skins move")
	}
	old := settings.Defaults.Clone()
	next := old.Clone()
	next.SkinStill = true
	if !appOnly(old, next) {
		t.Error("holding skins still reloads the core")
	}
	noUntracked(t, tt)
}

// TestSkinAbilitiesDefault: what a skin may change beyond its colors,
// faces, corners and texture is left alone by every skin that does not
// ask for it, so they draw as they did.
func TestSkinAbilitiesDefault(t *testing.T) {
	for _, k := range allSkins() {
		if k.id == "mrrobot" || k.id == "machine" || k.id == "samaritan" {
			continue
		}
		for _, p := range []*pal{k.light, k.dark} {
			if p == nil {
				continue
			}
			if snow := p.pack.HasAdorn("tab-track"); snow != (k.id == "christmas") {
				t.Errorf("%s: snow %v", k.id, snow)
			}
			if p.pick != "" || p.tags != "" || p.marker != "" || p.label != "" || p.caps || p.console {
				t.Errorf("%s: pick %q, tags %q, marker %q, label %q, caps %v, console %v", k.id, p.pick, p.tags, p.marker, p.label, p.caps, p.console)
			}
		}
	}
}

// near says whether the pixel of tt's frame at x, y is within d of col in
// each channel.
func near(tt *ui.Tester, x, y int, col mygostyle.Color, d int) bool {
	return nearIn(tt.Image(), x, y, col, d)
}

// nearIn is near in a picture already taken: taking one for each pixel
// of an area is slow.
func nearIn(img image.Image, x, y int, col mygostyle.Color, d int) bool {
	r, g, b, _ := img.At(x, y).RGBA()
	diff := func(a uint32, b uint8) bool { return int(a>>8)-int(b) <= d && int(b)-int(a>>8) <= d }
	return diff(r, col.R) && diff(g, col.G) && diff(b, col.B)
}

// dimmed says whether the pixel at x, y is col darkened, by no more than
// half: each channel the same share of col's.
func dimmed(tt *ui.Tester, x, y int, col mygostyle.Color) bool {
	r, g, b, _ := tt.Image().At(x, y).RGBA()
	k := float64(r>>8) / float64(col.R)
	if k < .5 || k > 1.05 {
		return false
	}
	close := func(got uint32, want uint8) bool { return math.Abs(float64(got>>8)-k*float64(want)) <= 14 }
	return close(g, col.G) && close(b, col.B)
}

// lighter says whether the pixel at x, y is lighter than col by at least d.
func lighter(tt *ui.Tester, x, y int, col mygostyle.Color, d int) bool {
	r, g, b, _ := tt.Image().At(x, y).RGBA()
	return int(r>>8)+int(g>>8)+int(b>>8) >= int(col.R)+int(col.G)+int(col.B)+3*d
}

// TestMachineSkin: The Machine keeps the dark and brings its yellow, with
// dark text on it; white is what is well, yellow what is chosen and red
// what failed; labels are in Jost and data in the bundled monospace, with
// square corners; it asks for brackets, solid tags, capitals, boxes on the
// map and a terminal's manners; and its texture leaves the paper black,
// with a bracket in each corner of the window and ticks along its edges.
func TestMachineSkin(t *testing.T) {
	k := skinByID("machine")
	if k.id != "machine" || k.fixed() != "dark" {
		t.Fatalf("skin %q keeps %q", k.id, k.fixed())
	}
	s := settings.Defaults.Clone()
	s.Appearance = "light"
	skinPick(&s, "machine")
	if s.Accent != "#F2E02A" || appearanceOf(s) != "dark" {
		t.Errorf("picked: accent %s, appearance %s", s.Accent, appearanceOf(s))
	}
	if err := s.Validate(); err != nil {
		t.Error(err)
	}
	p := *k.dark
	p.setAccent(k.accent)
	if !darkOfHue(p.onAccent, p.accent) || p.accentLine != p.accent {
		t.Errorf("on its yellow: text %v, line %v", p.onAccent, p.accentLine)
	}
	if p.good != p.ink || p.warn != p.accent {
		t.Errorf("well is %v and a warning %v, not its white and its yellow", p.good, p.warn)
	}
	if p.font != facePlex || p.display != faceJost || p.label != faceJost || p.round != 0 || p.glow.A != 0 {
		t.Errorf("face %q, display %q, label %q, round %v, glow %v", p.font, p.display, p.label, p.round, p.glow)
	}
	if p.pick != "bracket" || p.tags != "solid" || p.marker != "box" || !p.caps || !p.console {
		t.Errorf("pick %q, tags %q, marker %q, caps %v, console %v", p.pick, p.tags, p.marker, p.caps, p.console)
	}
	for _, col := range []mygostyle.Color{p.ink2, p.mute, p.signal, p.warn, p.route["default"], p.route["ai"], p.route["media"], p.route["dev"]} {
		if c := contrast(col, p.paper); c < 4.5 {
			t.Errorf("%v on its paper is %.2f:1", col, c)
		}
	}
	u := fixtureUI()
	u.editSnap(func(v *Snapshot) { v.Settings = s })
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: true})
	tt.Frame()
	if !near(tt, 200, 370, p.paper, 24) {
		t.Errorf("the main window does not draw on its paper at 200, 370: %v", tt.Image().At(200, 370))
	}
	// A bracket's upright arm, top left, and a tick on the top edge.
	if !lighter(tt, 6, 14, p.paper, 60) {
		t.Errorf("no bracket in the window's corner: %v", tt.Image().At(6, 14))
	}
	if !lighter(tt, 125, 1, p.paper, 40) {
		t.Errorf("no tick on the window's edge: %v", tt.Image().At(125, 1))
	}
	noUntracked(t, tt)
}

// TestSamaritanSkin: Samaritan follows the appearance, white or dark,
// and brings its red, with white on it, in both; it is in
// one monospace with square corners; it asks for a block under the current
// exit, outlined tags, capitals, crosshairs on the map and a terminal's
// manners; and its texture leaves each paper its own, with a bracket in
// each corner of the window.
func TestSamaritanSkin(t *testing.T) {
	k := skinByID("samaritan")
	if k.id != "samaritan" || k.fixed() != "" || k.light == nil || k.dark == nil {
		t.Fatalf("skin %q keeps %q", k.id, k.fixed())
	}
	for _, app := range []string{"light", "dark"} {
		s := settings.Defaults.Clone()
		s.Appearance = app
		skinPick(&s, "samaritan")
		if s.Accent != "#E3202B" || appearanceOf(s) != app {
			t.Errorf("picked in the %s: accent %s, appearance %s", app, s.Accent, appearanceOf(s))
		}
		if err := s.Validate(); err != nil {
			t.Error(err)
		}
		dark := app == "dark"
		p := *k.pal(dark)
		p.setAccent(k.accent)
		if p.dark != dark {
			t.Fatalf("the %s palette is not", app)
		}
		if p.onAccent != mygostyle.Hex("#ffffff") || p.accentLine != p.accent {
			t.Errorf("%s, on its red: text %v, line %v", app, p.onAccent, p.accentLine)
		}
		if p.font != facePlex || p.display != facePlex || p.label != facePlex || p.round != 0 || p.glow.A != 0 {
			t.Errorf("%s: face %q, display %q, label %q, round %v, glow %v", app, p.font, p.display, p.label, p.round, p.glow)
		}
		if p.pick != "block" || p.tags != "outline" || p.marker != "cross" || !p.caps || !p.console {
			t.Errorf("%s: pick %q, tags %q, marker %q, caps %v, console %v", app, p.pick, p.tags, p.marker, p.caps, p.console)
		}
		for _, col := range []mygostyle.Color{p.ink2, p.mute, p.signal, p.warn, p.route["default"], p.route["media"], p.route["dev"]} {
			if c := contrast(col, p.paper); c < 4.5 {
				t.Errorf("%s: %v on its paper is %.2f:1", app, col, c)
			}
		}
		// Its red fills and draws lines; it is not the color of small text.
		if c := contrast(p.accent, p.paper); c < 3 {
			t.Errorf("%s: its red on its paper is %.2f:1", app, c)
		}
		u := fixtureUI()
		u.editSnap(func(v *Snapshot) { v.Settings = s })
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		tt.Frame()
		if !near(tt, 200, 370, p.paper, 24) {
			t.Errorf("%s: the main window does not draw on its paper at 200, 370: %v", app, tt.Image().At(200, 370))
		}
		if near(tt, 6, 14, p.paper, 30) {
			t.Errorf("%s: no bracket in the window's corner: %v", app, tt.Image().At(6, 14))
		}
	}
}

// skinned is the fixture in skin id, and whether that skin draws in the dark
// here.
func skinned(u *UI, id string) (*UI, bool) {
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone(); skinPick(&s.Settings, id) })
	return u, skinByID(id).fixed() == "dark"
}

// palOf is skin id's palette with its own theme color, as the windows
// draw it.
func palOf(id string, dark bool) *pal {
	k := skinByID(id)
	p := *k.pal(dark)
	p.setAccent(k.accent)
	return &p
}

// reddish says whether the pixel at x, y is a red: much more red than
// green.
func reddish(tt *ui.Tester, x, y int) bool {
	r, g, _, _ := tt.Image().At(x, y).RGBA()
	return int(r>>8)-int(g>>8) > 50
}

// TestSquareSwitch: a skin with a terminal's manners draws its switches
// square, a box with a square knob in the theme color when on, and they
// still switch; the others keep the toolkit's round one.
func TestSquareSwitch(t *testing.T) {
	title, _ := traySpeedLabel(runtime.GOOS)
	for _, id := range []string{"paper", "mrrobot"} {
		u, dark := skinned(fixtureUI(), id)
		p := palOf(id, dark)
		tt := ui.NewTesterWith(u.settingsView, 760, 2000, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		sw, ok := tt.AccessByRole(ui.RoleSwitch, title)
		if !ok {
			t.Fatalf("%s: no switch for the menu bar's speed among %q", id, tt.Texts())
		}
		b := sw.Bounds
		// A round switch leaves its box's corner to the paper.
		square := !near(tt, int(b.X), int(b.Y)+1, p.paper, 10)
		if square != p.console {
			t.Errorf("%s: the switch's corner is %v, square %v", id, tt.Image().At(int(b.X), int(b.Y)+1), square)
		}
		tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		tt.Advance(time.Second)
		if !u.shownSettings().TraySpeed {
			t.Fatalf("%s: the switch did not switch", id)
		}
		sw, _ = tt.AccessByRole(ui.RoleSwitch, title)
		if !sw.Checked {
			t.Errorf("%s: the switch does not say it is on", id)
		}
		// A skin's scan lines darken one row of pixels in a few, and its
		// vignette the whole knob the further down the window it is, both
		// by where the switch is laid out: the knob is the theme color,
		// dimmed by as much in each channel.
		x, y := int(b.X+b.W)-9, int(b.Y+b.H/2)
		if p.console && !dimmed(tt, x, y, p.accent) && !dimmed(tt, x, y+1, p.accent) {
			t.Errorf("%s: no knob in the theme color at the switch's end: %v, and %v a row down", id, tt.Image().At(x, y), tt.Image().At(x, y+1))
		}
		noUntracked(t, tt)
	}
}

// TestFailTag: a skin whose red also marks what is chosen says a failure
// in a solid block of the signal color; the others keep the word in it.
func TestFailTag(t *testing.T) {
	for _, id := range []string{"paper", "mrrobot"} {
		u, dark := skinned(actUI(t), id)
		u.act.status.Set(slices.Index(actStatuses, "failed"))
		p := palOf(id, dark)
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		r, ok := tt.Find("失败")
		if !ok {
			t.Fatalf("%s: no failed connection among %q", id, tt.Texts())
		}
		// Beside the word, inside a tag's padding; on two rows, since a
		// console skin's scanlines dim every other one.
		x, y := int(r.X)-3, int(r.Y+r.H/2)
		if block := near(tt, x, y, p.signal, 45) || near(tt, x, y+1, p.signal, 45); block != p.console {
			t.Errorf("%s: beside 失败 is %v, a block %v", id, tt.Image().At(x, y), block)
		}
	}
	// A tag like the others: in capitals where the skin's tags are.
	defer i18n.Set("zh")
	i18n.Set("en")
	failed := func() *UI {
		u := actUI(t)
		u.act.status.Set(slices.Index(actStatuses, "failed"))
		return u
	}
	if with, without := capWidths(failed, "Failed"); without[0] == 0 || with[0]-without[0] < capsWiden("Failed") {
		t.Errorf("The Machine: Failed is %.1f wide and %.1f without capitals, not in capitals", with[0], without[0])
	}
}

// capWidths is how wide the elements called names are in a view of The
// Machine, as it is and with its capitals taken away. A text drawn in
// capitals is listed by what it is called, so its capitals show only in
// how wide it is.
func capWidths(mk func() *UI, names ...string) (with, without []float32) {
	p := skinByID("machine").pal(true)
	defer func(c bool) { p.caps = c }(p.caps)
	for _, caps := range []bool{true, false} {
		p.caps = caps
		u, dark := skinned(mk(), "machine")
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		for _, n := range names {
			r, _ := tt.Find(n)
			if caps {
				with = append(with, r.W)
			} else {
				without = append(without, r.W)
			}
		}
	}
	return with, without
}

// capsWiden is the least that capitals widen s by: more than the spacing
// a skin with capitals sets its labels with, which a name gets too.
func capsWiden(s string) float32 { return .6*float32(len(s)) + 2 }

// TestConsoleSidebar: in a skin with a terminal's manners the settings'
// sidebar keeps its icons gray, where the toolkit draws them in the theme
// color, eleven red marks under 黑客军团; the page chosen is in the theme
// color, focus or not.
func TestConsoleSidebar(t *testing.T) {
	u, dark := skinned(fixtureUI(), "mrrobot")
	p := palOf("mrrobot", dark)
	tt := ui.NewTesterWith(u.settingsView, 760, 760, ui.TesterOptions{Dark: dark})
	tt.Advance(time.Second)
	r, ok := tt.Find("入站")
	if !ok {
		t.Fatalf("no 入站 among %q", tt.Texts())
	}
	red, gray := 0, 0
	for x := int(r.X) - 26; x < int(r.X)-6; x++ {
		for y := int(r.Y) - 2; y < int(r.Y+r.H)+2; y++ {
			if reddish(tt, x, y) {
				red++
			} else if lighter(tt, x, y, p.paper2, 40) {
				gray++
			}
		}
	}
	if red > 0 || gray == 0 {
		t.Errorf("the icon beside 入站 has %d red pixels and %d gray ones", red, gray)
	}
	r, _ = tt.Find("通用")
	// The label fills the row: look before the icon, inside the row,
	// where the skin's vignette darkens its red.
	if x, y := int(r.X)-29, int(r.Y+r.H/2); !reddish(tt, x, y) {
		t.Errorf("the chosen page's row is %v, not the theme color", tt.Image().At(x, y))
	}
	if err := tt.Click("入站"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if u.set.section.Peek() != "inbound" {
		t.Errorf("clicking 入站 chose %q", u.set.section)
	}
	noUntracked(t, tt)
}

// TestConsoleQuiet: a skin with a terminal's manners puts no halo around
// what is filled with its theme color, and 添加 with nothing to add is an
// outline, not a dim block of a red that reads as an error.
func TestConsoleQuiet(t *testing.T) {
	u, dark := skinned(providersUIFixture(t), "mrrobot")
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
	tt.Advance(time.Second)
	r, ok := tt.Find("提供商")
	if !ok {
		t.Fatalf("no tab among %q", tt.Texts())
	}
	// Just above the chosen tab, where a halo would spill, against the
	// same height above a tab that is not chosen.
	other, _ := tt.Find("活动")
	y := int(r.Y) - 6
	warm := func(x int) int {
		r, g, _, _ := tt.Image().At(x, y).RGBA()
		return int(r>>8) - int(g>>8)
	}
	if d := warm(int(r.X+r.W/2)) - warm(int(other.X+other.W/2)); d > 12 {
		t.Errorf("a halo above the chosen tab: %d redder than above another", d)
	}
	add, ok := tt.AccessByRole(ui.RoleButton, "添加")
	if !ok {
		t.Fatal("no 添加")
	}
	if x, y := int(add.Bounds.X)+5, int(add.Bounds.Y+add.Bounds.H/2); reddish(tt, x, y) {
		t.Errorf("添加 with nothing to add is filled: %v", tt.Image().At(x, y))
	}
	if skinByID("mrrobot").dark.console != true || skinByID("phosphor").dark.console {
		t.Error("黑客军团 has a terminal's manners, 荧光屏 keeps its glow")
	}
	noUntracked(t, tt)
}

// TestCap: a skin that sets capitals says a short label in them when all
// its letters are Latin, whatever digits and marks it has; Chinese and
// Japanese, alone or mixed with Latin, stay as written, and so does
// everything in a skin that does not set them.
func TestCap(t *testing.T) {
	p := &pal{caps: true}
	for in, want := range map[string]string{
		"Proxy": "PROXY", "Route · Exit": "ROUTE · EXIT", "Active 13": "ACTIVE 13", "▶ Resume": "▶ RESUME", "Adding…": "ADDING…",
		"代理": "代理", "香港 03": "香港 03", "ログ": "ログ", "HK 香港": "HK 香港", "12 ms": "12 MS", "": "",
	} {
		if got := p.cap(in); got != want {
			t.Errorf("cap(%q) = %q, want %q", in, got, want)
		}
	}
	if got := (&pal{}).cap("Proxy"); got != "Proxy" {
		t.Errorf("without capitals, cap(Proxy) = %q", got)
	}
}

// TestMachineCaps: The Machine says its tabs, buttons, kickers and state
// in capitals in English and leaves Chinese alone; what a tab is called
// to assistive technology keeps its case, and sentences and names are not
// labels. A skin without capitals keeps "Control".
func TestMachineCaps(t *testing.T) {
	defer i18n.Set("zh")
	u, dark := skinned(fixtureUI(), "machine")
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
	tt.Advance(time.Second)
	for _, s := range []string{"总控", "活动", "提供商", "路由组"} {
		if !tt.HasText(s) {
			t.Errorf("no %s among %q", s, tt.Texts())
		}
	}
	i18n.Set("en")
	// labels are drawn in capitals; names, which the user gave, are not.
	caps := func(mk func() *UI, labels, names []string) {
		t.Helper()
		with, without := capWidths(mk, append(slices.Clone(labels), names...)...)
		for i, s := range append(slices.Clone(labels), names...) {
			switch d := with[i] - without[i]; {
			case without[i] == 0:
				t.Errorf("nothing called %s", s)
			case i < len(labels) && d < capsWiden(s):
				t.Errorf("%s is %.1f wide and %.1f without capitals: not in capitals", s, with[i], without[i])
			case i >= len(labels) && d >= capsWiden(s):
				t.Errorf("%s is %.1f wide and %.1f without capitals: a name was put in capitals", s, with[i], without[i])
			}
		}
	}
	caps(fixtureUI, []string{"Control", "Activity", "Provider", "Settings"}, nil)
	tt = ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
	tt.Advance(time.Second)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Control"); !ok {
		t.Error("no button called Control for assistive technology")
	}
	if !hasTextPart(tt, "Shadowsocks") || hasTextPart(tt, "SHADOWSOCKS") {
		t.Errorf("a sentence was put in capitals: %q", tt.Texts())
	}
	// The Provider page's small buttons are buttons like the others.
	// Add is as wide as it is made, whatever it says.
	// 扫码 is an icon now, and 全部更新 fills the list's width.
	caps(func() *UI { return providersUIFixture(t) }, []string{"Create composite node…", "Update", "More"}, nil)
	u, _ = skinned(providersUIFixture(t), "machine")
	tt = ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
	tt.Advance(time.Second)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Update all"); !ok {
		t.Error("no button called Update all for assistive technology")
	}
	// A route and an app are named by the user, not by the skin.
	caps(func() *UI {
		u := actUI(t)
		u.editSnap(func(s *Snapshot) { s.Routes = slices.Clone(s.Routes); s.Routes[1].Name = "Netflix" })
		u.act.conds.Set([]actCond{{Field: "route", Values: []string{u.snap.Peek().Routes[1].ID}}, {Field: "app", Values: []string{"curl"}}})
		return u
	}, []string{"Clear filter"}, []string{"Netflix", "curl"})
	u, dark = skinned(fixtureUI(), "paper")
	tt = ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
	tt.Advance(time.Second)
	if !slices.Contains(tt.Texts(), "Control") || slices.Contains(tt.Texts(), "CONTROL") {
		t.Errorf("纸墨 has no capitals: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestTagStyles: a small tag is tinted with its color, or as the skin
// says a solid block of it with text that reads on it, or a hairline box
// around nothing.
func TestTagStyles(t *testing.T) {
	for _, style := range []string{"", "solid", "outline"} {
		p := *palOf("paper", false)
		p.tags = style
		col := p.signal
		tt := ui.NewTesterWith(func() {
			ui.Row().Style(mygostyle.Padding(40), mygostyle.Align(mygostyle.Start), mygostyle.Background(p.paper)).Children(func() { tag(&p, "实测", col) })
		}, 200, 120, ui.TesterOptions{})
		tt.Frame()
		r, ok := tt.Find("实测")
		if !ok {
			t.Fatalf("%q: no tag among %q", style, tt.Texts())
		}
		y := int(r.Y + r.H/2)
		in := int(r.X) - 2 // inside the tag's padding
		edged := false     // a line of the color somewhere before the text
		for x := int(r.X) - 9; x < int(r.X); x++ {
			if !near(tt, x, y, p.paper, 60) && !near(tt, x, y, col, 12) {
				edged = true
			}
		}
		switch style {
		case "":
			if near(tt, in, y, p.paper, 3) || near(tt, in, y, col, 60) {
				t.Errorf("tinted: inside is %v", tt.Image().At(in, y))
			}
		case "solid":
			if !near(tt, in, y, col, 12) {
				t.Errorf("solid: inside is %v, not %v", tt.Image().At(in, y), col)
			}
		case "outline":
			if !near(tt, in, y, p.paper, 3) || !edged {
				t.Errorf("outline: inside is %v, a line %v", tt.Image().At(in, y), edged)
			}
		}
		noUntracked(t, tt)
	}
}

// anyNear says whether a pixel of the rectangle from x0, y0 to x1, y1 is
// within d of col.
func anyNear(tt *ui.Tester, x0, y0, x1, y1 int, col mygostyle.Color, d int) bool {
	img := tt.Image()
	for x := x0; x < x1; x++ {
		for y := y0; y < y1; y++ {
			if nearIn(img, x, y, col, d) {
				return true
			}
		}
	}
	return false
}

// tabFilled says whether the chosen tab's fill (chosenFill), no theme
// color, is at x, y.
func tabFilled(tt *ui.Tester, p *pal, x, y int) bool {
	if p.dark {
		return near(tt, x, y, p.paper.Mix(p.ink, .14), 6)
	}
	return near(tt, x, y, p.card, 3) && !near(tt, x, y, p.accent, 30)
}

// TestBracketPick: The Machine marks what is chosen with a box of
// brackets in its yellow, not with a fill: the chosen tab is paper inside
// with yellow at its corner, the chosen mode and the exit's name stand in
// a box, and the settings' chosen page is not a yellow row. A skin
// without brackets keeps its filled tab and draws no box.
func TestBracketPick(t *testing.T) {
	for _, id := range []string{"paper", "machine"} {
		u, dark := skinned(fixtureUI(), id)
		p := palOf(id, dark)
		brackets := p.pick == "bracket"
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		r, ok := tt.Find("总控")
		if !ok {
			t.Fatalf("%s: no tab among %q", id, tt.Texts())
		}
		// Inside the tab, before its word.
		x, y := int(r.X)-8, int(r.Y+r.H/2)
		if filled := tabFilled(tt, p, x, y); filled == brackets {
			t.Errorf("%s: inside the chosen tab is %v, filled %v", id, tt.Image().At(x, y), filled)
		}
		// The tab's top left corner, 16 before and 4 above its word.
		if corner := anyNear(tt, int(r.X)-18, int(r.Y)-6, int(r.X)-12, int(r.Y), p.accentLine, 40); brackets && !corner {
			t.Errorf("%s: no bracket at the chosen tab's corner", id)
		}
		r, ok = tt.Find("香港 03 IPLC")
		if !ok {
			t.Fatalf("%s: no exit among %q", id, tt.Texts())
		}
		// The line is a button, 8 wider than what it holds; before the
		// flag, where the box round the exit's name begins.
		if box := anyNear(tt, int(r.X)+4, int(r.Y)-8, int(r.X)+16, int(r.Y+r.H)+8, p.accentLine, 40); box != brackets {
			t.Errorf("%s: a box before the exit's flag %v", id, box)
		}
	}
	u, dark := skinned(fixtureUI(), "machine")
	p := palOf("machine", dark)
	tt := ui.NewTesterWith(u.settingsView, 760, 760, ui.TesterOptions{Dark: dark})
	tt.Advance(time.Second)
	r, ok := tt.Find("通用")
	if !ok {
		t.Fatalf("no 通用 among %q", tt.Texts())
	}
	if x, y := int(r.X)-29, int(r.Y+r.H/2); near(tt, x, y, p.accent, 60) {
		t.Errorf("the settings' chosen page is a filled row: %v", tt.Image().At(x, y))
	}
	if !anyNear(tt, int(r.X)-26, int(r.Y)-2, int(r.X)-6, int(r.Y+r.H)+2, p.accentLine, 60) {
		t.Error("the chosen page's icon is not in the theme color")
	}
	noUntracked(t, tt)
}

// TestBlockHero: Samaritan stands the exit's name on a block of its red,
// which hugs the flag and the name; the tab stays filled.
func TestBlockHero(t *testing.T) {
	for _, id := range []string{"paper", "samaritan"} {
		u, dark := skinned(fixtureUI(), id)
		p := palOf(id, dark)
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		r, ok := tt.Find("香港 03 IPLC")
		if !ok {
			t.Fatalf("%s: no exit among %q", id, tt.Texts())
		}
		// The line is a button, 8 wider than what it holds: before the flag.
		x, y := int(r.X)+13, int(r.Y+r.H/2)
		if block := near(tt, x, y, p.accent, 30); block != (p.pick == "block") {
			t.Errorf("%s: beside the exit's name is %v, a block %v", id, tt.Image().At(x, y), block)
		}
		// The block ends with the name, which keeps to one line in it: the
		// far side of the cell is paper.
		if r.H > 80 {
			t.Errorf("%s: the exit's name is %v high, on two lines", id, r.H)
		}
		if x := int(r.X+r.W) - 12; near(tt, x, y, p.accent, 30) {
			t.Errorf("%s: the block runs on past the name to %d", id, x)
		}
		r, _ = tt.Find("总控")
		if x, y := int(r.X)-8, int(r.Y+r.H/2); !tabFilled(tt, p, x, y) {
			t.Errorf("%s: the chosen tab is not filled: %v", id, tt.Image().At(x, y))
		}
		noUntracked(t, tt)
	}
}

// TestMapMarkers: the map marks its exits as the skin says. A ring, as
// ever, has none of the theme color; a box puts brackets in it round the
// exit in use; a cross stands that exit's name on a block of it.
func TestMapMarkers(t *testing.T) {
	k := skinByID("paper")
	defer func(m string) { k.light.marker = m }(k.light.marker)
	p := palOf("paper", false)
	render := func(marker string) image.Image {
		k.light.marker = marker
		u, _ := skinned(fixtureUI(), "paper")
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{ReduceMotion: true})
		tt.Advance(time.Second)
		return tt.Image()
	}
	// count is how much of the map in img is col and is not in but.
	count := func(img, but image.Image, col mygostyle.Color) int {
		n := 0
		for x := 402; x < 1058; x++ {
			for y := 52; y < 346; y++ { // the map ends at 350
				if nearIn(img, x, y, col, 12) && (but == nil || !nearIn(but, x, y, col, 12)) {
					n++
				}
			}
		}
		return n
	}
	rings, boxes, crosses := render(""), render("box"), render("cross")
	ring, box, cross := count(rings, nil, p.accentLine), count(boxes, nil, p.accentLine), count(crosses, nil, p.accentLine)
	if ring != 0 {
		t.Errorf("rings: %d pixels of the theme color on the map", ring)
	}
	// Four exits, each a circle of ink that a box is not.
	if n := count(rings, boxes, p.ink); n < 40 {
		t.Errorf("rings: %d pixels of ink where the boxes have none, no rings on the map", n)
	}
	if box < 8 {
		t.Errorf("boxes: %d pixels of the theme color, no brackets round the exit in use", box)
	}
	if cross < 150 || cross <= box {
		t.Errorf("crosses: %d pixels of the theme color, no block under the exit in use (boxes: %d)", cross, box)
	}
}

// TestMonoSkinsFit: a monospace face is wider than the one the layout
// was drawn for, and capitals wider again. In the skins that have them
// the settings' sidebar still holds "Developer networks", the empty
// provider page's "Subscription" stays on one line, the three buttons
// under the exit's name stay inside their cell, and the log's route
// filters go to a second line sooner than be cut off.
func TestMonoSkinsFit(t *testing.T) {
	defer i18n.Set("zh")
	for _, id := range []string{"phosphor", "mrrobot", "machine", "samaritan"} {
		i18n.Set("en")
		u, dark := skinned(fixtureUI(), id)
		p := palOf(id, dark)
		opts := ui.TesterOptions{Dark: dark}

		tt := ui.NewTesterWith(u.settingsView, 760, 760, opts)
		tt.Advance(time.Second)
		r, ok := tt.Find("Developer networks")
		if !ok {
			t.Fatalf("%s: no Developer networks among %q", id, tt.Texts())
		}
		if need := ui.ShapeText("Developer networks", mygostyle.Of(mygostyle.Font(p.font), mygostyle.FontSize(13), mygostyle.FontWeight(400)), 0).Width; need > r.W+1 {
			t.Errorf("%s: Developer networks needs %.0f and the sidebar gives it %.0f", id, need, r.W)
		}

		u, _ = skinned(providersUIFixture(t), id)
		u.editSnap(func(s *Snapshot) { s.Providers, s.Nodes = nil, nil })
		tt = ui.NewTesterWith(u.view, 1060, 760, opts)
		tt.Advance(time.Second)
		if r, ok = tt.Find("Subscription"); !ok {
			t.Fatalf("%s: no Subscription among %q", id, tt.Texts())
		}
		if r.H > 32 {
			t.Errorf("%s: Subscription is %.0f high, broken over two lines", id, r.H)
		}

		// How wide a face's letters come out is the system's font
		// rendering and the display's scale: a Linux desktop drew these
		// past the cell where another, and a Mac, did not.
		for _, scale := range []float32{1, 2} {
			u, _ = skinned(fixtureUI(), id)
			tt = ui.NewTesterWith(u.view, 1060, 760, opts)
			tt.SetScale(scale)
			tt.Advance(time.Second)
			// The last of the three buttons, the first thing called
			// Direct: the button where its word is in capitals, or else
			// the word, which the button pads by 11. The cell is 400 wide
			// and padded by 26.
			direct, ok := tt.Find("Direct")
			end := direct.X + direct.W
			if direct.H < 24 {
				end += 11
			}
			if !ok || end > 374+1 {
				t.Errorf("%s at %v×: the Direct button ends at %.0f, past its cell's padding", id, scale, end)
			}
		}

		// English has the longer words around the filter; the routes'
		// names are the fixture's in either. They are the route field's
		// values, in the filter's popover.
		for _, lang := range []string{"en", "zh"} {
			i18n.Set(lang)
			u, _ = skinned(actUI(t), id)
			u.act.pop.Set(true)
			u.act.popField.Set("route")
			tt = ui.NewTesterWith(u.view, 1060, 760, opts)
			tt.Advance(time.Second)
			// Find gives what shows of a text: two characters at 12 are
			// 24 wide, and less is a value cut off.
			for _, name := range []string{"直连", "拦截"} {
				// The table shows the names too: the value's row is the
				// button named by it alone, and its text is all of it.
				v, ok := tt.AccessByRole(ui.RoleButton, name)
				if !ok || v.Bounds.W < 100 {
					t.Errorf("%s, %s: the route value %s is %.0f wide (found %v)", id, lang, name, v.Bounds.W, ok)
				}
			}
		}
	}
}

func TestSkinShots(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	for _, k := range allSkins() {
		for _, dark := range []bool{false, true} {
			if f := k.fixed(); f != "" && dark != (f == "dark") {
				continue
			}
			suffix := map[bool]string{false: "", true: "-dark"}[dark]
			u := fixtureUI()
			u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone(); skinPick(&s.Settings, k.id) })
			tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
			tt.Advance(time.Second)
			shot(t, tt, "skin-"+k.id+suffix)
			u.home.x.Set("routes")
			tt.Frame()
			tt.Advance(2 * time.Second)
			shot(t, tt, "skin-"+k.id+"-routes"+suffix)
			st := ui.NewTesterWith(u.settingsView, 760, 760, ui.TesterOptions{Dark: dark})
			st.Advance(time.Second)
			shot(t, st, "skin-"+k.id+"-settings"+suffix)
		}
	}
}

// TestCapsKeepNames: capitals are how a skin draws its labels, not what
// they are called. On every page, in the settings and in the panel,
// assistive technology gets each name as 纸墨 has it.
func TestCapsKeepNames(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("en")
	main := func(u *UI) func() { return u.view }
	views := []struct {
		name string
		ui   func() *UI
		view func(*UI) func()
		w, h float32
	}{
		{"home", fixtureUI, main, 1060, 760},
		{"log", func() *UI { return actUI(t) }, main, 1060, 760},
		{"log, failed", func() *UI { u := actUI(t); u.act.status.Set(slices.Index(actStatuses, "failed")); return u }, main, 1060, 760},
		{"provider", func() *UI { return providersUIFixture(t) }, main, 1060, 760},
		{"routes", func() *UI { u := fixtureUI(); u.openRoutes("", ""); return u }, main, 1060, 760},
		{"settings", fixtureUI, func(u *UI) func() { return u.settingsView }, 760, 1500},
		{"panel", fixtureUI, func(u *UI) func() { return u.panelView }, 320, 640},
	}
	for _, v := range views {
		names := func(id string) map[string]bool {
			u, dark := skinned(v.ui(), id)
			tt := ui.NewTesterWith(v.view(u), v.w, v.h, ui.TesterOptions{Dark: dark, ReduceMotion: true})
			tt.Advance(time.Second)
			got := map[string]bool{}
			for _, a := range tt.AccessAll() {
				got[a.Name] = true
			}
			return got
		}
		plain, fold := names("paper"), map[string]bool{}
		for n := range plain {
			fold[strings.ToLower(n)] = true
		}
		for _, id := range []string{"machine", "samaritan"} {
			for n := range names(id) {
				// A name of the skin's own, as that it is dark only, is
				// not one in capitals.
				if !plain[n] && fold[strings.ToLower(n)] {
					t.Errorf("%s, %s: called %q for assistive technology, which 纸墨 calls nothing", id, v.name, n)
				}
			}
		}
	}
}
