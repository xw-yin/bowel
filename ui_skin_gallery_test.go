package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skingallery"
	"github.com/oboo/moho/internal/skinpack"
	skinfiles "github.com/oboo/moho/skins"
)

// TestReleaseKeyIsUpdatesKey: the gallery trusts the key that signs the
// app's updates, the one CI signs the index with.
func TestReleaseKeyIsUpdatesKey(t *testing.T) {
	var cfg struct {
		Updates struct{ PublicKey string } `json:"updates"`
	}
	b, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(b, &cfg)
	if cfg.Updates.PublicKey != skingallery.ReleaseKey {
		t.Fatalf("mygo.json updates.publicKey %q, skingallery.ReleaseKey %q", cfg.Updates.PublicKey, skingallery.ReleaseKey)
	}
}

// testGallery serves a signed gallery of packs made from paper's
// skin.json, with previews drawn by the app itself in a built-in skin.
type testGallery struct {
	srv  *httptest.Server
	pub  ed25519.PublicKey
	root string
}

type testPack struct {
	id, version, minApp, look, accent string
	names, notes                      map[string]any
	tags                              []any
	// plain gives the pack previews of one color, galleryGreen, in place
	// of look's, which draw the whole window; thumbs gives it thumbnails
	// too, galleryBlue, in every language.
	plain, thumbs bool
}

// galleryGreen is the color of a plain pack's previews, galleryBlue of its
// thumbnails.
var galleryGreen, galleryBlue = color.RGBA{0, 0xff, 0, 0xff}, color.RGBA{0, 0, 0xff, 0xff}

func newTestGallery(t *testing.T, packs []testPack) *testGallery {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(nil)
	root := t.TempDir()
	skinsDir, previews, out := filepath.Join(root, "skins"), filepath.Join(root, "previews-src"), filepath.Join(root, "site")
	paper, _ := os.ReadFile("skins/paper/skin.json")
	for _, pk := range packs {
		var m map[string]any
		json.Unmarshal(paper, &m)
		m["id"], m["version"], m["minApp"], m["accent"] = pk.id, pk.version, pk.minApp, pk.accent
		m["names"], m["notes"], m["tags"] = pk.names, pk.notes, pk.tags
		b, _ := json.MarshalIndent(m, "", "  ")
		os.MkdirAll(filepath.Join(skinsDir, pk.id), 0o755)
		os.WriteFile(filepath.Join(skinsDir, pk.id, "skin.json"), b, 0o644)
		if pk.look != "" || pk.plain {
			for _, dark := range []bool{false, true} {
				name := map[bool]string{false: "app-light", true: "app-dark"}[dark]
				p := filepath.Join(previews, "previews", pk.id, name+".png")
				os.MkdirAll(filepath.Dir(p), 0o755)
				if pk.plain {
					writePlain(t, p, galleryGreen)
				} else {
					writePreview(t, p, pk.look, dark)
				}
			}
		}
		if pk.thumbs {
			for _, name := range skingallery.ThumbNames() {
				writePlain(t, filepath.Join(previews, "previews", pk.id, name+".png"), galleryBlue)
			}
		}
	}
	schema, err := skingallery.CompileSchema(skinfiles.Schema)
	if err != nil {
		t.Fatal(err)
	}
	b, err := skingallery.BuildIndex(skinsDir, previews, schema, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Write(out, skingallery.Sign(priv, b.JSON)); err != nil {
		t.Fatal(err)
	}
	os.CopyFS(out, os.DirFS(previews))
	srv := httptest.NewServer(http.StripPrefix("/skins/", http.FileServer(http.Dir(out))))
	t.Cleanup(srv.Close)
	return &testGallery{srv: srv, pub: pub, root: root}
}

// writePreview draws the home window in a built-in skin, small, as the
// preview CI renders with `bowel skin render`.
func writePreview(t *testing.T, path, look string, dark bool) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone(); skinPick(&s.Settings, look) })
	tt := ui.NewTesterWith(u.view, 1280, 800, ui.TesterOptions{Dark: dark, ReduceMotion: true})
	tt.Advance(time.Second)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, tt.Image())
}

// writePlain writes a preview all of one color.
func writePlain(t *testing.T, path string, c color.Color) {
	img := image.NewRGBA(image.Rect(0, 0, 320, 200))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

// TestSkinPreviews renders the gallery's previews of the packs in skins/
// that the app draws already, when BOWEL_SKIN_PREVIEWS names a directory:
// previews/<id>/app-light.png and app-dark.png there, the app's window
// wearing each, which are the gallery's covers. CI uses it until
// `bowel skin render --surface app` (internal/skinpack) draws any pack:
//
//	BOWEL_SKIN_PREVIEWS=build/previews go test -run SkinPreviews .
func TestSkinPreviews(t *testing.T) {
	out := os.Getenv("BOWEL_SKIN_PREVIEWS")
	if out == "" {
		t.Skip("BOWEL_SKIN_PREVIEWS not set")
	}
	dirs, _ := filepath.Glob("skins/*/skin.json")
	for _, p := range dirs {
		id := filepath.Base(filepath.Dir(p))
		if only := os.Getenv("BOWEL_SKIN_PREVIEW_IDS"); only != "" && !slices.Contains(strings.Fields(only), id) {
			continue
		}
		if !skinUsable(id) {
			t.Logf("%s: not drawn by this app; bowel skin render will draw it", id)
			continue
		}
		k := skinByID(id)
		for _, dark := range []bool{false, true} {
			if f := k.fixed(); (f == "dark" && !dark) || (f == "light" && dark) {
				continue
			}
			name := map[bool]string{false: "app-light", true: "app-dark"}[dark]
			path := filepath.Join(out, "previews", id, name+".png")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			writePreview(t, path, id, dark)
			t.Logf("wrote %s", path)
		}
	}
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// TestSkinStoreDevBuild: a development build honors BOWEL_SKIN_INDEX and
// BOWEL_SKIN_KEY even with a version, as a mygo dev bundle has; a
// production build never does.
func TestSkinStoreDevBuild(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(nil)
	t.Setenv("BOWEL_SKIN_INDEX", "http://127.0.0.1:1/skins/index.json")
	t.Setenv("BOWEL_SKIN_KEY", base64.StdEncoding.EncodeToString(pub))
	dev := newSkinStore(t.TempDir(), "0.4.13", true)
	if dev.IndexURL != "http://127.0.0.1:1/skins/index.json" || !bytes.Equal(dev.PublicKey, pub) {
		t.Errorf("a dev build with a version ignores the env: %q %x", dev.IndexURL, dev.PublicKey)
	}
	if dev.AppVersion != "0.4.13" {
		t.Errorf("AppVersion %q", dev.AppVersion)
	}
	rel := newSkinStore(t.TempDir(), "0.4.13", false)
	if rel.IndexURL != "" || rel.PublicKey != nil {
		t.Errorf("a production build honors the env: %q %x", rel.IndexURL, rel.PublicKey)
	}
}

// packRegistry stands in for the engine in these tests: it remembers what
// was registered, and draws nothing, so that test packs stay out of
// skinpack's registry.
type packRegistry struct {
	mu   sync.Mutex
	dirs map[string]string
}

func (r *packRegistry) Register(dir string) error {
	if _, err := os.Stat(filepath.Join(dir, "skin.json")); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dirs == nil {
		r.dirs = map[string]string{}
	}
	r.dirs[filepath.Base(dir)] = dir
	return nil
}

func (r *packRegistry) Unregister(id string) {
	r.mu.Lock()
	delete(r.dirs, id)
	r.mu.Unlock()
}

// testStore is a store of g's packs for Bowel 0.5.0, in g's own folder,
// that hands them to reg: packRegistry, which draws none, or the engine.
func testStore(g *testGallery, reg skingallery.Registry) *skingallery.Store {
	schema, _ := skingallery.CompileSchema(skinfiles.Schema)
	return &skingallery.Store{Dir: filepath.Join(g.root, "config", "skins"), Mine: filepath.Join(g.root, "config", "my-skins"),
		IndexURL: g.srv.URL + "/skins/index.json", PublicKey: g.pub, AppVersion: "0.5.0", Builtin: builtinSkins, Schema: schema, Registry: reg,
		BuiltinVersion: func(string) string { return "1.0.0" }}
}

// engineStore is testStore over the app's own engine, whose skins can be
// worn; ids are taken out of it as the test ends.
func engineStore(t *testing.T, g *testGallery, ids ...string) *skingallery.Store {
	t.Cleanup(func() {
		for _, id := range ids {
			skinpack.Unregister(id)
		}
	})
	return testStore(g, skinpackRegistry{})
}

// onlyPaper leaves the engine paper alone, as an app just installed has it,
// until the test ends.
func onlyPaper(t *testing.T) {
	for _, id := range skinpack.IDs() {
		if !slices.Contains(builtinSkins, id) {
			skinpack.Unregister(id)
		}
	}
	t.Cleanup(func() {
		downloadFormerSkins()
		skinsMade.remake()
	})
	skinsMade.remake()
}

// galleryParts is 外观's page over st as the settings window opens it, with
// what its downloads send back run by pump until want holds.
func galleryParts(t *testing.T, st *skingallery.Store) (u *UI, tt *ui.Tester, pump func(what string, want func() bool)) {
	t.Helper()
	return galleryPage(t, st, 760, 1500, nil)
}

func galleryPage(t *testing.T, st *skingallery.Store, w, h float32, before func(u *UI)) (u *UI, tt *ui.Tester, pump func(what string, want func() bool)) {
	t.Helper()
	old := skinStoreP
	skinStoreP = st
	skinGal = newSkinGallery()
	updates := make(chan func(), 64)
	oldUpdate := galleryUpdate
	galleryUpdate = func(_ *UI, fn func()) { updates <- fn }
	i18n.Set("zh")
	t.Cleanup(func() {
		skinStoreP, galleryUpdate, skinGal = old, oldUpdate, newSkinGallery()
		i18n.Set("zh")
	})
	u = snapUI()
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	u.set.section.Set("look")
	if before != nil {
		before(u)
	}
	tt = ui.NewTesterWith(u.settingsView, w, h, ui.TesterOptions{ReduceMotion: true})
	tt.Advance(time.Second)
	pump = func(what string, want func() bool) {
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
	return u, tt, pump
}

// readGallery waits for the index the page asked for by itself.
func readGallery(t *testing.T, pump func(string, func() bool)) {
	t.Helper()
	pump("the index", func() bool { return skinGal.st.Peek().idx != nil || skinGal.st.Peek().err != "" })
	if err := skinGal.st.Peek().err; err != "" {
		t.Fatal(err)
	}
}

// press clicks the button labeled label, as a screen reader finds it.
func press(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	n, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok {
		t.Fatalf("no button %q: %q", label, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: n.Bounds.X + n.Bounds.W/2, Y: n.Bounds.Y + n.Bounds.H/2})
	tt.Frame()
}

func hasButton(tt *ui.Tester, label string) bool {
	_, ok := tt.AccessByRole(ui.RoleButton, label)
	return ok
}

// skinTileOf is skin k's card among those on this device.
func skinTileOf(tt *ui.Tester, k *skin) (ui.Rect, bool) {
	for _, does := range []string{i18n.T("使用", "Use"), i18n.T("使用中", "In use")} {
		if n, ok := tt.AccessByRole(ui.RoleButton, k.name()+i18n.T("，", ", ")+does); ok {
			return n.Bounds, true
		}
	}
	return ui.Rect{}, false
}

var threePacks = []testPack{
	{id: "sakura-night", version: "1.2.0", minApp: "0.4.0", plain: true, accent: "#E85D8E",
		names: map[string]any{"zh": "夜樱", "en": "Night Sakura"}, notes: map[string]any{"zh": "樱花粉", "en": "x"}, tags: []any{"seasonal"}},
	{id: "blueprint-pro", version: "2.0.1", minApp: "0.4.0", plain: true, thumbs: true, accent: "#3B7BFF",
		names: map[string]any{"zh": "蓝图 Pro", "en": "Blueprint Pro"}, notes: map[string]any{"zh": "工程蓝底与网格", "en": "x"}, tags: []any{}},
	{id: "far-future", version: "1.0.0", minApp: "9.0.0", accent: "#FF3FA4",
		names: map[string]any{"zh": "未来", "en": "Far Future"}, notes: map[string]any{"en": "x"}, tags: []any{}},
}

// The whole of it, as a new user does it: 外观 opens on the gallery, which
// reads itself; one press downloads a skin, the next puts it on, on the
// same card in the same place; 我的皮肤 lists it, and one press there takes
// it away again, with paper back on when it was worn.
func TestSkinsDownloadUseRemove(t *testing.T) {
	onlyPaper(t)
	g := newTestGallery(t, threePacks)
	st := engineStore(t, g, "blueprint-pro", "sakura-night")
	u, tt, pump := galleryParts(t, st)
	if !tt.HasText("正在读取皮肤库…") {
		t.Fatalf("外观 doesn't read the gallery by itself: %q", tt.Texts())
	}
	readGallery(t, pump)
	pump("the pictures", func() bool { return len(skinGal.st.Peek().previews) == 2 })
	for _, want := range []string{"夜樱，下载", "蓝图 Pro，下载", "未来，需要 Bowel 9.0.0"} {
		if !hasButton(tt, want) {
			t.Errorf("no card %q: %q", want, tt.Texts())
		}
	}
	// The picture is over the name: the thumbnail where there is one, else
	// the cover.
	for name, c := range map[string]color.RGBA{"夜樱": galleryGreen, "蓝图 Pro": galleryBlue} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no %s", name)
		}
		if x, y := int(r.X)+40, int(r.Y)-50; !near(tt, x, y, mygostyle.RGBA(c.R, c.G, c.B, 1), 30) {
			t.Errorf("no picture over %s: %v at %d, %d", name, tt.Image().At(x, y), x, y)
		}
	}
	shot(t, tt, "skins-1-gallery")
	was, _ := tt.AccessByRole(ui.RoleButton, "蓝图 Pro，下载")

	press(t, tt, "蓝图 Pro，下载")
	if !hasButton(tt, "蓝图 Pro，正在下载…") {
		t.Errorf("the card doesn't say it downloads: %q", tt.Texts())
	}
	pump("the download", func() bool { return skinGal.st.Peek().busy["blueprint-pro"] == "" })
	if got := st.Installed(); len(got) != 1 || got[0].ID != "blueprint-pro" || got[0].Version != "2.0.1" {
		t.Fatalf("installed %+v; toasts %q", got, u.set.toasts)
	}
	if now, ok := tt.AccessByRole(ui.RoleButton, "蓝图 Pro，使用"); !ok || now.Bounds != was.Bounds {
		t.Fatalf("the card isn't in its place with 使用: %v, was %v: %q", now.Bounds, was.Bounds, tt.Texts())
	}
	if s := u.shownSettings(); s.Skin != "paper" {
		t.Fatalf("a download put %s on by itself", s.Skin)
	}
	shot(t, tt, "skins-2-downloaded")

	press(t, tt, "蓝图 Pro，使用")
	tt.Advance(time.Second)
	if s := u.shownSettings(); s.Skin != "blueprint-pro" || s.Accent != "#3B7BFF" {
		t.Fatalf("使用 put on %s with %s", s.Skin, s.Accent)
	}
	// The window is made anew in the skin; the gallery is still what shows.
	if !hasButton(tt, "蓝图 Pro，使用中") || !hasButton(tt, "夜樱，下载") {
		t.Errorf("not on the gallery with 使用中: %q", tt.Texts())
	}
	press(t, tt, "蓝图 Pro，使用中") // does nothing
	shot(t, tt, "skins-3-worn")

	// A pack for a newer Bowel does nothing on a press.
	press(t, tt, "未来，需要 Bowel 9.0.0")
	if len(st.Installed()) != 1 || len(skinGal.st.Peek().busy) != 0 {
		t.Error("a pack for a newer Bowel downloads")
	}

	if err := tt.Click("我的皮肤"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !hasButton(tt, "纸墨，使用") || !hasButton(tt, "蓝图 Pro，使用中") || hasButton(tt, "夜樱，下载") {
		t.Fatalf("我的皮肤 isn't what is here: %q", tt.Texts())
	}
	// Paper is part of the app: there is one 删除, the download's.
	if n := len(slices.DeleteFunc(tt.Texts(), func(s string) bool { return s != "删除" })); n != 1 {
		t.Errorf("%d 删除: %q", n, tt.Texts())
	}
	shot(t, tt, "skins-4-mine")
	press(t, tt, "删除")
	pump("the removal", func() bool { return skinGal.st.Peek().busy["blueprint-pro"] == "" })
	tt.Advance(time.Second)
	if len(st.Installed()) != 0 || fileExists(filepath.Join(st.Dir, "blueprint-pro")) {
		t.Fatal("still here")
	}
	if s := u.shownSettings(); s.Skin != "paper" {
		t.Errorf("wearing %s once it is gone", s.Skin)
	}
	if hasButton(tt, "蓝图 Pro，使用中") || !hasButton(tt, "纸墨，使用中") || !tt.HasText("已删除「蓝图 Pro」") {
		t.Errorf("not gone from the list, or not said: %q", tt.Texts())
	}
	// And the gallery has it to download again.
	if err := tt.Click("皮肤库"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !hasButton(tt, "蓝图 Pro，下载") {
		t.Errorf("not to download again: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// With skins on this device the page opens on them, and reads nothing from
// the network until the gallery is chosen.
func TestSkinsOpenOnMine(t *testing.T) {
	g := newTestGallery(t, threePacks)
	_, tt, pump := galleryParts(t, testStore(g, &packRegistry{}))
	if !hasButton(tt, "樱，使用") || skinGal.st.Peek().loading || !skinGal.fetchAt.IsZero() {
		t.Fatalf("not on 我的皮肤, or reading the gallery: loading %v, %q", skinGal.st.Peek().loading, tt.Texts())
	}
	if err := tt.Click("皮肤库"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	readGallery(t, pump)
	if !hasButton(tt, "夜樱，下载") {
		t.Errorf("no gallery: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// The user's own skin can't be had again, so its 删除 waits for a second
// press, and only so long; so does one the gallery has no more.
func TestOwnSkinRemovalAsks(t *testing.T) {
	onlyPaper(t)
	g := newTestGallery(t, threePacks)
	st := testStore(g, skinpackRegistry{})
	dir := filepath.Join(t.TempDir(), "mist")
	writeMist(t, dir)
	if _, err := st.Save(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { skinpack.Unregister("mist") })
	skinsMade.remake()
	_, tt, pump := galleryParts(t, st)
	press(t, tt, "删除")
	if !hasButton(tt, "再按一次删除") || !st.IsMine("mist") {
		t.Fatalf("gone on the first press, or doesn't ask: %q", tt.Texts())
	}
	shot(t, tt, "skins-5-own-asks")
	tt.Advance(skinConfirmFor + time.Second)
	if hasButton(tt, "再按一次删除") || !st.IsMine("mist") {
		t.Fatalf("still asking after %v: %q", skinConfirmFor, tt.Texts())
	}
	press(t, tt, "删除")
	press(t, tt, "再按一次删除")
	pump("the removal", func() bool { return skinGal.st.Peek().busy["mist"] == "" })
	if st.IsMine("mist") {
		t.Error("still here")
	}
	noUntracked(t, tt)
}

// writeMist writes a skin of the user's own, paper under another name.
func writeMist(t *testing.T, dir string) {
	t.Helper()
	b, err := os.ReadFile("skins/paper/skin.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	json.Unmarshal(b, &m)
	m["id"], m["names"] = "mist", map[string]string{"zh": "雾", "en": "Mist"}
	b, _ = json.Marshal(m)
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "skin.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A newer version in the gallery is offered on the skin's card in 我的皮肤.
func TestSkinUpdateOffered(t *testing.T) {
	onlyPaper(t)
	g := newTestGallery(t, threePacks)
	st := engineStore(t, g, "blueprint-pro")
	idx, err := st.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	e := idx.Packs[slices.IndexFunc(idx.Packs, func(e skingallery.Entry) bool { return e.ID == "blueprint-pro" })]
	if err := st.Install(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	// As it was before the gallery's 2.0.1.
	p := filepath.Join(st.Dir, "blueprint-pro", "skin.json")
	b, _ := os.ReadFile(p)
	if err := os.WriteFile(p, bytes.Replace(b, []byte(`"2.0.1"`), []byte(`"1.9.0"`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tt, pump := galleryPage(t, st, 760, 1500, func(*UI) { skinGal.update(func(s *skinGalleryState) { s.idx = idx }) })
	press(t, tt, "更新到 2.0.1")
	if !tt.HasText("正在更新…") {
		t.Errorf("not updating: %q", tt.Texts())
	}
	pump("the update", func() bool { return skinGal.st.Peek().busy["blueprint-pro"] == "" })
	if got := st.Installed(); len(got) != 1 || got[0].Version != "2.0.1" {
		t.Fatalf("installed %+v", got)
	}
	if hasButton(tt, "更新到 2.0.1") {
		t.Errorf("still offered: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// An index signed with another key is not shown, and the page says why.
func TestGalleryRefusesForgedIndex(t *testing.T) {
	onlyPaper(t)
	g := newTestGallery(t, threePacks)
	st := testStore(g, &packRegistry{})
	st.PublicKey, _, _ = ed25519.GenerateKey(nil)
	_, tt, pump := galleryParts(t, st)
	pump("the answer", func() bool { return !skinGal.st.Peek().loading && skinGal.st.Peek().err != "" })
	if skinGal.st.Peek().idx != nil || tt.HasText("夜樱") {
		t.Fatal("a forged index is shown")
	}
	if !tt.HasText("读不到皮肤库：皮肤库的签名不对，可能被篡改，没有使用") || !hasButton(tt, "重试") {
		t.Errorf("doesn't say why, or no 重试: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// When the index's answer never comes, the page stops waiting, says so and
// offers 重试; a late answer to the old fetch isn't shown; 重试 fetches
// again. 我的皮肤 works all along.
func TestGalleryLostAnswer(t *testing.T) {
	onlyPaper(t)
	g := newTestGallery(t, threePacks)
	st := testStore(g, &packRegistry{})
	lost := make(chan func(), 4)
	var deliver atomic.Bool
	_, tt, pump := galleryPage(t, st, 760, 1500, func(*UI) {
		pass := galleryUpdate
		galleryUpdate = func(u *UI, fn func()) {
			if deliver.Load() {
				pass(u, fn)
			} else {
				lost <- fn
			}
		}
	})
	var late func()
	select {
	case late = <-lost: // the answer, held back as if lost
	case <-time.After(10 * time.Second):
		t.Fatal("no fetch")
	}
	if err := tt.Click("我的皮肤"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !hasButton(tt, "纸墨，使用中") {
		t.Errorf("我的皮肤 waits for the gallery: %q", tt.Texts())
	}
	tt.Click("皮肤库")
	tt.Advance(skinFetchFor + 6*time.Second)
	if !tt.HasText("读不到皮肤库：皮肤库没有回应") || !hasButton(tt, "重试") {
		t.Fatalf("still waiting after %v: %q", skinFetchFor, tt.Texts())
	}
	late()
	tt.Frame()
	if skinGal.st.Peek().idx != nil || !hasButton(tt, "重试") {
		t.Fatal("a late answer to the old fetch is shown")
	}
	deliver.Store(true)
	press(t, tt, "重试")
	readGallery(t, pump)
	if !tt.HasText("夜樱") {
		t.Fatalf("not listed: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// Typing in the settings' search reads nothing from the network: the
// gallery among the results is a way to it.
func TestSkinSearchStaysOffline(t *testing.T) {
	onlyPaper(t)
	g := newTestGallery(t, threePacks)
	u, tt, pump := galleryPage(t, testStore(g, &packRegistry{}), 760, 1500, func(u *UI) { u.set.query.Set("皮肤库") })
	if !skinGal.fetchAt.IsZero() || !hasButton(tt, "打开皮肤库") {
		t.Fatalf("a search read the gallery, or doesn't find it: %q", tt.Texts())
	}
	press(t, tt, "打开皮肤库")
	readGallery(t, pump)
	if u.set.query.Peek() != "" || !hasButton(tt, "夜樱，下载") {
		t.Errorf("not on the gallery: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// iOS isn't offered the skins named after others' works.
func TestGalleryOnIOS(t *testing.T) {
	onlyPaper(t)
	asIOS(t)
	packs := append(slices.Clone(threePacks), testPack{id: "gundam", version: "1.0.0", minApp: "0.4.0", accent: "#123456",
		names: map[string]any{"zh": "高达", "en": "Gundam"}, notes: map[string]any{"en": "x"}, tags: []any{}})
	g := newTestGallery(t, packs)
	_, tt, pump := galleryPage(t, testStore(g, &packRegistry{}), 760, 1500, func(u *UI) { u.openSkinLink("gundam") })
	readGallery(t, pump)
	if tt.HasText("高达") || !tt.HasText("夜樱") || !tt.HasText("皮肤库里没有「gundam」这款皮肤。") {
		t.Errorf("on iOS: %q", tt.Texts())
	}
}

// The cards share the page's width at every size it has, two to a row at
// least, each with its name and what a press does inside it.
func TestSkinCardsFit(t *testing.T) {
	onlyPaper(t)
	packs := slices.Clone(threePacks)
	packs[0].names = map[string]any{"zh": "一个名字长得一行放不下的皮肤", "en": "x"}
	g := newTestGallery(t, packs)
	for _, w := range []float32{680, 760, 1100, 375} {
		_, tt, pump := galleryPage(t, testStore(g, &packRegistry{}), w, 1500, func(u *UI) { u.set.winSec.Set("look") })
		if w == 375 {
			phoneSettle(tt)
		}
		readGallery(t, pump)
		grid := []string{"一个名字长得一行放不下的皮肤，下载", "蓝图 Pro，下载", "未来，需要 Bowel 9.0.0"}
		var r [3]ui.Rect
		for i, l := range grid {
			n, ok := tt.AccessByRole(ui.RoleButton, l)
			if !ok {
				t.Fatalf("%v: no card %q: %q", w, l, tt.Texts())
			}
			r[i] = n.Bounds
			if n.Bounds.X < 0 || n.Bounds.X+n.Bounds.W > w {
				t.Errorf("%v: card %q %v leaves the window", w, l, n.Bounds)
			}
		}
		slices.SortFunc(r[:], func(a, b ui.Rect) int { return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X)) })
		if r[0].Y != r[1].Y || r[0].W != r[1].W || r[0].X+r[0].W > r[1].X {
			t.Errorf("%v: not two to a row: %v", w, r)
		}
		for _, word := range []string{"下载", "需要 Bowel 9.0.0"} {
			b, ok := tt.Find(word)
			if !ok || !slices.ContainsFunc(r[:], func(c ui.Rect) bool { return b.X >= c.X && b.X+b.W <= c.X+c.W+.5 && b.Y+b.H <= c.Y+c.H+.5 }) {
				t.Errorf("%v: %q at %v is outside its card %v", w, word, b, r)
			}
		}
		shot(t, tt, fmt.Sprintf("skins-fit-%v", w))
	}
}

// The button's 下载 is the act, not the traffic's direction, which the
// tables have for the word alone (下り); and Japanese, the longest, fits a
// phone's card.
func TestSkinDownloadWord(t *testing.T) {
	onlyPaper(t)
	packs := slices.Clone(threePacks)
	for lang, want := range map[string]string{"en": "Download", "ja": "ダウンロード", "zh-Hant": "下載"} {
		_, tt, pump := galleryPage(t, testStore(newTestGallery(t, packs), &packRegistry{}), 375, 1500, func(u *UI) {
			i18n.Set(lang)
			u.editSnap(func(s *Snapshot) { s.Settings.Language = lang })
			u.set.winSec.Set("look")
		})
		phoneSettle(tt)
		readGallery(t, pump)
		if b, ok := tt.Find(want); !ok || b.X < 0 || b.X+b.W > 375 {
			t.Errorf("%s: the button's %q at %v, %v: %q", lang, want, b, ok, tt.Texts())
		}
	}
}

// A pack whose theme color is missing or not one, as in a skin.json put in
// the folder by hand, can be removed, and a gallery entry like it has its
// card, in ink: neither takes the app down.
func TestSkinsWithoutAccent(t *testing.T) {
	dir := t.TempDir()
	accents := map[string]string{"missing": "", "word": "red", "ink": "ink", "short": "#12", "good": "#E85D8E"}
	idx := &skingallery.Index{}
	for id, a := range accents {
		d := filepath.Join(dir, id)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		b := fmt.Sprintf(`{"id":%q,"version":"0.1.0","accent":%q}`, id, a)
		if id == "missing" {
			b = `{"id":"missing","name":"终端","version":"0.1.0","sdk":1}`
		}
		if err := os.WriteFile(filepath.Join(d, "skin.json"), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
		idx.Packs = append(idx.Packs, skingallery.Entry{ID: id, Version: "0.1.0", Accent: a, Names: map[string]string{"zh": "card " + id}})
	}
	st := &skingallery.Store{Dir: dir, Registry: &packRegistry{}}
	u, _, _ := galleryParts(t, st)
	for _, dark := range []bool{false, true} {
		var p pal
		tt := ui.NewTesterWith(func() {
			p = *palette()
			p.dark = dark
			ui.Column().Children(func() {
				for _, e := range idx.Packs {
					u.galleryCard(&p, st, e, func() bool { return false })
					u.skinKeeping(&p, st, e.ID)
				}
			})
		}, 900, 2400, ui.TesterOptions{ReduceMotion: true})
		tt.Advance(time.Second)
		for id, a := range accents {
			if texts := tt.Texts(); !slices.Contains(texts, "card "+id) {
				t.Errorf("dark %v: no card for %s: %q", dark, id, texts)
			}
			if got := packAccent(&p, a); id != "good" && got != p.ink {
				t.Errorf("%s: accent %q draws %v, want ink", id, a, got)
			}
		}
		if got := packAccent(&p, accents["good"]); got != mygostyle.Hex("#E85D8E") {
			t.Errorf("dark %v: a pack's own color draws %v", dark, got)
		}
	}
}
