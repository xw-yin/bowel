package main

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skingallery"
	"github.com/oboo/moho/internal/skinpack"
	skinfiles "github.com/oboo/moho/skins"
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

// A bowel://skin/<id> link opens the settings on the gallery, showing that
// one skin; 下载并使用 downloads it and puts it on. Nothing downloads before.
func TestSkinLinkDownloadAndUse(t *testing.T) {
	g := newTestGallery(t, []testPack{
		{id: "blueprint-pro", version: "2.0.1", minApp: "0.4.0", look: "blueprint", accent: "#3B7BFF",
			names: map[string]any{"zh": "蓝图 Pro", "en": "Blueprint Pro"},
			notes: map[string]any{"zh": "工程蓝底与网格", "en": "Drafting blue and a grid"}, tags: []any{}},
		{id: "sakura-night", version: "1.2.0", minApp: "0.4.0", look: "sakura", accent: "#E85D8E",
			names: map[string]any{"zh": "夜樱", "en": "Night Sakura"}, notes: map[string]any{"en": "x"}, tags: []any{}},
	})
	schema, _ := skingallery.CompileSchema(skinfiles.Schema)
	st := &skingallery.Store{
		Dir: filepath.Join(g.root, "config", "skins"), IndexURL: g.srv.URL + "/skins/index.json", PublicKey: g.pub,
		AppVersion: "0.5.0", Builtin: settings.Skins, Schema: schema, Registry: skinpackRegistry{},
	}
	t.Cleanup(func() { skinpack.Unregister("blueprint-pro") })
	defer func(s *skingallery.Store) { skinStoreP = s }(skinStoreP)
	skinStoreP = st
	skinGal = newSkinGallery()
	defer func() { skinGal = newSkinGallery() }()
	updates := make(chan func(), 32)
	defer func(f func(*UI, func())) { galleryUpdate = f }(galleryUpdate)
	galleryUpdate = func(_ *UI, fn func()) { updates <- fn }
	defer i18n.Set("zh")
	i18n.Set("zh")

	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	u.set.section.Set("about")
	u.openSkinLink("blueprint-pro")
	if u.set.section.Peek() != "look" || u.set.opened != 1 || !skinGal.open.Peek() || skinGal.st.Peek().focus != "blueprint-pro" {
		t.Fatalf("the link didn't open the gallery on its skin: section %q, opened %d, %+v", u.set.section, u.set.opened, skinGal)
	}
	tt := ui.NewTesterWith(u.settingsView, 900, 1180, ui.TesterOptions{ReduceMotion: true})
	tt.Advance(time.Second)
	pump := func(what string, want func() bool) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for !want() {
			select {
			case fn := <-updates:
				fn()
				tt.Frame()
			case <-deadline:
				t.Fatalf("%s: not after 10s; texts %q", what, tt.Texts())
			}
		}
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
	}
	pump("the index", func() bool { return skinGal.st.Peek().idx != nil || skinGal.st.Peek().err != "" })
	if skinGal.st.Peek().err != "" {
		t.Fatal(skinGal.st.Peek().err)
	}
	for _, want := range []string{"一个链接要打开这款皮肤：", "蓝图 Pro", "下载并使用", "显示全部皮肤"} {
		if !tt.HasText(want) {
			t.Errorf("the linked skin's view lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("夜樱") || slices.Contains(tt.Texts(), "下载") {
		t.Errorf("the linked view shows other skins or the card's own 下载: %q", tt.Texts())
	}
	if len(st.Installed()) != 0 {
		t.Fatal("something downloaded before 下载并使用")
	}
	if err := tt.Click("下载并使用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	pump("the download", func() bool { return skinGal.st.Peek().busy["blueprint-pro"] == "" })
	if got := st.Installed(); len(got) != 1 || got[0].ID != "blueprint-pro" {
		t.Fatalf("installed %+v; toasts %q", got, u.set.toasts)
	}
	if s := u.shownSettings(); s.Skin != "blueprint-pro" {
		t.Fatalf("the skin in use is %q, not the one downloaded", s.Skin)
	}
	tt.Frame()
	if !tt.HasText("你正在用这款皮肤。") {
		t.Errorf("no 你正在用这款皮肤。 once it's on: %q", tt.Texts())
	}
	// 显示全部 goes back to the whole gallery.
	if err := tt.Click("显示全部皮肤"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if skinGal.st.Peek().focus != "" || !tt.HasText("夜樱") {
		t.Errorf("显示全部 didn't show the gallery: focus %q, %q", skinGal.st.Peek().focus, tt.Texts())
	}
	noUntracked(t, tt)
}

// A link to a skin the gallery doesn't have says so; one with no skin
// opens the whole gallery.
func TestSkinLinkUnknown(t *testing.T) {
	g := newTestGallery(t, []testPack{{id: "blueprint-pro", version: "2.0.1", minApp: "0.4.0", look: "blueprint", accent: "#3B7BFF",
		names: map[string]any{"zh": "蓝图 Pro", "en": "Blueprint Pro"}, notes: map[string]any{"en": "x"}, tags: []any{}}})
	schema, _ := skingallery.CompileSchema(skinfiles.Schema)
	st := &skingallery.Store{Dir: filepath.Join(g.root, "config", "skins"), IndexURL: g.srv.URL + "/skins/index.json", PublicKey: g.pub,
		AppVersion: "0.5.0", Builtin: settings.Skins, Schema: schema, Registry: &packRegistry{}}
	defer func(s *skingallery.Store) { skinStoreP = s }(skinStoreP)
	skinStoreP = st
	defer func() { skinGal = newSkinGallery() }()
	updates := make(chan func(), 8)
	defer func(f func(*UI, func())) { galleryUpdate = f }(galleryUpdate)
	galleryUpdate = func(_ *UI, fn func()) { updates <- fn }
	defer i18n.Set("zh")
	i18n.Set("zh")

	for _, id := range []string{"no-such-skin", ""} {
		skinGal = newSkinGallery()
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
		u.openSkinLink(id)
		tt := ui.NewTesterWith(u.settingsView, 900, 1180, ui.TesterOptions{ReduceMotion: true})
		select {
		case fn := <-updates:
			fn()
		case <-time.After(10 * time.Second):
			t.Fatal("no index")
		}
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		want := "皮肤库里没有「" + id + "」这款皮肤。"
		if id == "" {
			if !tt.HasText("蓝图 Pro") || tt.HasText("显示全部皮肤") {
				t.Errorf("a link with no skin didn't open the whole gallery: %q", tt.Texts())
			}
			continue
		}
		if !tt.HasText(want) || !tt.HasText("显示全部皮肤") {
			t.Errorf("link %q: no %q: %q", id, want, tt.Texts())
		}
		noUntracked(t, tt)
	}
}

// The gallery as a link opens it, on its own: the one skin with 下载并使用,
// following the skin in use; 显示全部皮肤 goes back to every pack; a skin
// the gallery hasn't is said.
func TestSkinLinkFocusParts(t *testing.T) {
	g := newTestGallery(t, []testPack{
		{id: "blueprint-pro", version: "2.0.1", minApp: "0.4.0", accent: "#3B7BFF",
			names: map[string]any{"zh": "蓝图 Pro", "en": "Blueprint Pro"}, notes: map[string]any{"en": "x"}, tags: []any{}},
		{id: "sakura-night", version: "1.2.0", minApp: "0.4.0", accent: "#E85D8E",
			names: map[string]any{"zh": "夜樱", "en": "Night Sakura"}, notes: map[string]any{"en": "x"}, tags: []any{}},
	})
	schema, _ := skingallery.CompileSchema(skinfiles.Schema)
	st := &skingallery.Store{Dir: filepath.Join(g.root, "config", "skins"), IndexURL: g.srv.URL + "/skins/index.json", PublicKey: g.pub,
		AppVersion: "0.5.0", Builtin: settings.Skins, Schema: schema, Registry: &packRegistry{}}
	u, tt, pump := galleryParts(t, st)
	skinGal.update(func(s *skinGalleryState) { s.focus = "blueprint-pro" })
	openGallery(u, tt, st)
	pump("the index", func() bool { return skinGal.st.Peek().idx != nil })
	for _, want := range []string{"一个链接要打开这款皮肤：", "蓝图 Pro", "下载并使用", "显示全部皮肤"} {
		if !tt.HasText(want) {
			t.Errorf("the linked skin's view lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("夜樱") || slices.Contains(tt.Texts(), "下载") {
		t.Errorf("the linked view shows other skins or the card's own 下载: %q", tt.Texts())
	}
	if len(st.Installed()) != 0 {
		t.Fatal("something downloaded before 下载并使用")
	}
	shot(t, tt, "skin-link-focus")
	// Downloaded, and then put on: the view follows both.
	u.installSkin(st, skinGal.st.Peek().idx.Packs[0], false)
	tt.Frame()
	if !tt.HasText("正在下载…") {
		t.Errorf("no 正在下载…: %q", tt.Texts())
	}
	pump("the download", func() bool { return skinGal.st.Peek().busy["blueprint-pro"] == "" })
	u.editSnap(func(s *Snapshot) { s.Settings.Skin = "blueprint-pro" })
	tt.Advance(time.Second)
	if !tt.HasText("你正在用这款皮肤。") || tt.HasText("下载并使用") {
		t.Errorf("no 你正在用这款皮肤。 once it's on: %q", tt.Texts())
	}
	if err := tt.Click("显示全部皮肤"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if skinGal.st.Peek().focus != "" || !tt.HasText("夜樱") {
		t.Errorf("显示全部 didn't show the gallery: focus %q, %q", skinGal.st.Peek().focus, tt.Texts())
	}
	// Closed, the link's skin is forgotten; a link to one the gallery
	// hasn't says so.
	skinGal.open.Set(false)
	tt.Frame()
	skinGal.update(func(s *skinGalleryState) { s.focus = "no-such-skin" })
	skinGal.open.Set(true)
	tt.Advance(time.Second)
	if !tt.HasText("皮肤库里没有「no-such-skin」这款皮肤。") || !tt.HasText("显示全部皮肤") {
		t.Errorf("an unknown skin isn't said: %q", tt.Texts())
	}
	noUntracked(t, tt)
}
