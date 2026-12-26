package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSkinLinkID(t *testing.T) {
	for _, c := range []struct {
		raw string
		id  string
		ok  bool
	}{
		{"bowel://skin/christmas", "christmas", true},
		{"bowel://skin/christmas/", "christmas", true},
		{"BOWEL://Skin/Aurora", "aurora", true},
		{"bowel:skin/sakura", "sakura", true},
		{"bowel://skin", "", true},
		{"bowel://skin/a/b", "", true},
		{"bowel://add-provider?url=https%3A%2F%2Fa.example%2Fs", "", false},
		{"https://bowel.dev/skin/christmas", "", false},
	} {
		id, ok := skinLinkID(c.raw)
		if id != c.id || ok != c.ok {
			t.Errorf("skinLinkID(%q) = %q, %v; want %q, %v", c.raw, id, ok, c.id, c.ok)
		}
	}
}

// A bowel://skin/<id> link opens the settings on the gallery with that skin
// first. Nothing downloads until it is pressed.
func TestSkinLinkOpensGallery(t *testing.T) {
	onlyPaper(t)
	g := newTestGallery(t, threePacks)
	st := engineStore(t, g, "sakura-night")
	u, tt, pump := galleryPage(t, st, 760, 700, func(u *UI) {
		u.set.section.Set("about")
		skinGal.update(func(s *skinGalleryState) { s.tab = skinTabMine })
		u.openSkinLink("sakura-night")
		if u.set.section.Peek() != "look" || u.set.opened != 1 {
			t.Fatalf("the link didn't open 外观: section %q, opened %d", u.set.section, u.set.opened)
		}
	})
	readGallery(t, pump)
	if !tt.HasText("一个链接要打开「夜樱」，它排在最前面。") {
		t.Errorf("the link isn't said: %q", tt.Texts())
	}
	linked, ok := tt.AccessByRole(ui.RoleButton, "夜樱，下载")
	other, _ := tt.AccessByRole(ui.RoleButton, "蓝图 Pro，下载")
	if !ok || linked.Bounds.Y > other.Bounds.Y || linked.Bounds.Y == other.Bounds.Y && linked.Bounds.X > other.Bounds.X {
		t.Errorf("it isn't the first: %v, another %v", linked.Bounds, other.Bounds)
	}
	if linked.Bounds.Y < 0 || linked.Bounds.Y+linked.Bounds.H > 700 {
		t.Errorf("it isn't in view: %v", linked.Bounds)
	}
	if len(st.Installed()) != 0 {
		t.Fatal("something downloaded before a press")
	}
	shot(t, tt, "skin-link")
	press(t, tt, "夜樱，下载")
	pump("the download", func() bool { return skinGal.st.Peek().busy["sakura-night"] == "" })
	press(t, tt, "夜樱，使用")
	if s := u.shownSettings(); s.Skin != "sakura-night" {
		t.Errorf("wearing %q", s.Skin)
	}
	noUntracked(t, tt)
}

// A link to a skin the gallery doesn't have says so, over the whole
// gallery; one with no skin opens the gallery.
func TestSkinLinkUnknown(t *testing.T) {
	onlyPaper(t)
	g := newTestGallery(t, threePacks)
	for _, id := range []string{"no-such-skin", ""} {
		_, tt, pump := galleryPage(t, testStore(g, &packRegistry{}), 760, 1500, func(u *UI) { u.openSkinLink(id) })
		readGallery(t, pump)
		if said := tt.HasText("皮肤库里没有「" + id + "」这款皮肤。"); said != (id != "") || !hasButton(tt, "夜樱，下载") {
			t.Errorf("link %q: said %v: %q", id, said, tt.Texts())
		}
		noUntracked(t, tt)
	}
}
