package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestTVLook: 外观 in the TV's settings, by remote: down into the skins
// lands on the one worn, right and OK wear the next, with its theme color;
// down to light and dark lands on the one set, and OK sets another; down
// to the text size lands on the one set, and down again on the theme
// colors.
func TestTVLook(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := fixtureUI()
	u.page.Set("settings")
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(time.Second)
	for _, s := range []string{"外观", "深浅色", "主题色"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
	worn := skinByID(u.shownSettings().Skin)
	got := ""
	for i := 0; i < 12 && got != worn.name(); i++ {
		got = tvWalk(tt, ui.KeyDown)[0]
	}
	if got != worn.name() {
		t.Fatalf("down into the skins did not land on the one worn, %q: on %q", worn.name(), got)
	}
	shot(t, tt, "tvl-skins")
	next := tvWalk(tt, ui.KeyRight)[0]
	if next == worn.name() || next == "" {
		t.Fatalf("right from %q stayed or went nowhere: %q", worn.name(), next)
	}
	tt.Key(0, ui.KeyEnter)
	tvSettle(tt)
	now := skinByID(u.shownSettings().Skin)
	if now.name() != next {
		t.Fatalf("OK on %q wore %q", next, now.name())
	}
	if !strings.EqualFold(u.shownSettings().Accent, now.accent) {
		t.Errorf("the skin's theme color not taken: %q, want %q", u.shownSettings().Accent, now.accent)
	}
	// Back to a skin with light and dark.
	tvWalk(tt, ui.KeyLeft)
	tt.Key(0, ui.KeyEnter)
	tvSettle(tt)
	if skinByID(u.shownSettings().Skin).fixed() != "" {
		t.Fatalf("back on %q, a skin of one appearance", u.shownSettings().Skin)
	}
	if got := tvWalk(tt, ui.KeyDown)[0]; got != "跟随系统" {
		t.Fatalf("down to light and dark landed on %q, want the one set, 跟随系统", got)
	}
	if got := tvWalk(tt, ui.KeyRight, ui.KeyRight)[1]; got != "深色" {
		t.Fatalf("right twice: on %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	tvSettle(tt)
	if a := u.shownSettings().Appearance; a != "dark" {
		t.Fatalf("OK on 深色 set %q", a)
	}
	if got := tvWalk(tt, ui.KeyDown)[0]; got != "标准" {
		t.Fatalf("down to the text size landed on %q, want the one set, 标准", got)
	}
	got = tvWalk(tt, ui.KeyDown)[0]
	if got == "" || got == "标准" {
		t.Fatalf("down to the theme colors: on %q", got)
	}
	shot(t, tt, "tvl-accents")
	tvWalk(tt, ui.KeyRight)
	before := u.shownSettings().Accent
	tt.Key(0, ui.KeyEnter)
	tvSettle(tt)
	if u.shownSettings().Accent == before {
		t.Fatalf("OK on a theme color left it %q", before)
	}
	// The window is made anew in it, and scrolled to where the focus is.
	if name, r := tvFocusedBox(tt); r.H == 0 || r.Y+r.H > 540 {
		t.Errorf("the theme color picked, %q, is off the screen: %v", name, r)
	}
	shot(t, tt, "tvl-accent-picked")
	noUntracked(t, tt)
}

// TestTVGallery: after the skins on the TV come the gallery's. OK downloads
// one and puts it on, and the remote stays on it.
func TestTVGallery(t *testing.T) {
	onlyPaper(t)
	asTV(t)
	g := newTestGallery(t, threePacks)
	st := engineStore(t, g, "blueprint-pro", "sakura-night")
	u, _, pump := galleryPage(t, st, 760, 900, func(u *UI) { u.set.section.Set("about") })
	u.page.Set("settings")
	tt := ui.NewTester(u.view, 960, 540)
	tvSettle(tt)
	readGallery(t, pump)
	tvSettle(tt)
	if tt.HasText("未来") {
		t.Errorf("a skin for a newer Bowel is in the row: %q", tt.Texts())
	}
	got := ""
	for i := 0; i < 12 && got != "纸墨"; i++ {
		got = tvWalk(tt, ui.KeyDown)[0]
	}
	if got := tvWalk(tt, ui.KeyRight, ui.KeyRight); got[1] != "夜樱，下载" {
		t.Fatalf("right along the skins: %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	tvSettle(tt)
	if got := tvFocused(tt); got != "夜樱，正在下载…" {
		t.Errorf("OK on 夜樱: %q", got)
	}
	pump("the download", func() bool { return len(skinGal.st.Peek().busy) == 0 })
	tvSettle(tt)
	if s := u.shownSettings().Skin; s != "sakura-night" || tvFocused(tt) != "夜樱" {
		t.Errorf("wearing %s, the remote on %q", s, tvFocused(tt))
	}
	shot(t, tt, "tvl-gallery")
}
