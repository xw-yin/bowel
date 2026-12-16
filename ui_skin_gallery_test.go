package main

import (
	"bytes"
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
	// of look's, which draw the whole window.
	plain bool
}

// galleryGreen is the color of a plain pack's previews.
var galleryGreen = color.RGBA{0, 0xff, 0, 0xff}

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
					writePlain(t, p)
				} else {
					writePreview(t, p, pk.look, dark)
				}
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

// writePlain writes a preview all galleryGreen.
func writePlain(t *testing.T, path string) {
	img := image.NewRGBA(image.Rect(0, 0, 320, 200))
	draw.Draw(img, img.Bounds(), image.NewUniform(galleryGreen), image.Point{}, draw.Src)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

// TestSkinGalleryInstallRemove: from Settings → 皮肤, the gallery opens on
// a signed index with its previews; a pack downloads, shows under
// 下载的皮肤 and is removed; a pack for a newer Bowel can't be installed.
// With MOHO_SHOTS set, it saves each step.
func TestSkinGalleryInstallRemove(t *testing.T) {
	g := newTestGallery(t, []testPack{
		{id: "sakura-night", version: "1.2.0", minApp: "0.4.0", look: "sakura", accent: "#E85D8E",
			names: map[string]any{"zh": "夜樱", "en": "Night Sakura", "ja": "夜桜", "zh-Hant": "夜櫻"},
			notes: map[string]any{"zh": "樱花粉与飘落的花瓣，夜里更静", "en": "Cherry pink and falling petals, quieter at night"},
			tags:  []any{"seasonal", "animated"}},
		{id: "blueprint-pro", version: "2.0.1", minApp: "0.4.0", look: "blueprint", accent: "#3B7BFF",
			names: map[string]any{"zh": "蓝图 Pro", "en": "Blueprint Pro"},
			notes: map[string]any{"zh": "工程蓝底与网格", "en": "Drafting blue and a grid"},
			tags:  []any{"cool", "grid"}},
		{id: "far-future", version: "1.0.0", minApp: "9.0.0", look: "neon", accent: "#FF3FA4",
			names: map[string]any{"zh": "未来", "en": "Far Future"},
			notes: map[string]any{"zh": "要更新的 Bowel", "en": "Needs a newer Bowel"},
			tags:  []any{"dark"}},
	})

	schema, _ := skingallery.CompileSchema(skinfiles.Schema)
	reg := &packRegistry{}
	st := &skingallery.Store{
		Dir: filepath.Join(g.root, "config", "skins"), IndexURL: g.srv.URL + "/skins/index.json", PublicKey: g.pub,
		AppVersion: "0.4.13", Builtin: settings.Skins, Schema: schema, Registry: reg,
	}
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
	u.set.section.Set("look")
	tt := ui.NewTesterWith(u.settingsView, 900, 1700, ui.TesterOptions{ReduceMotion: true})
	tt.Advance(time.Second)
	// pump runs what the downloads send back until want holds.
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

	if !tt.HasText("下载的皮肤") || !tt.HasText("还没有下载的皮肤。打开皮肤库挑一款，或从文件夹载入自己做的。") {
		t.Fatalf("no 下载的皮肤 under the skins: %q", tt.Texts())
	}
	if err := tt.Click("皮肤库…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	pump("the index", func() bool { return skinGal.st.Peek().idx != nil || skinGal.st.Peek().err != "" })
	if skinGal.st.Peek().err != "" {
		t.Fatal(skinGal.st.Peek().err)
	}
	// The previews come in one by one.
	pump("the previews", func() bool { return len(skinGal.st.Peek().previews) == 3 })
	for _, want := range []string{"夜樱", "蓝图 Pro", "未来", "需要 Bowel 9.0.0", "v1.2.0"} {
		if !tt.HasText(want) {
			t.Errorf("the gallery lacks %q: %q", want, tt.Texts())
		}
	}
	shot(t, tt, "skin-gallery-1-open")

	if err := tt.Click("下载"); err != nil { // the first card: 蓝图 Pro
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("正在下载…") {
		t.Error("no 正在下载… while it downloads")
	}
	pump("the download", func() bool { return skinGal.st.Peek().busy["blueprint-pro"] == "" })
	if got := st.Installed(); len(got) != 1 || got[0].ID != "blueprint-pro" || got[0].Version != "2.0.1" {
		t.Fatalf("installed %+v; toasts %q", got, u.set.toasts)
	}
	if _, err := os.Stat(filepath.Join(st.Dir, "blueprint-pro", "skin.json")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("已下载") || !tt.HasText("已下载「蓝图 Pro」2.0.1") {
		t.Errorf("the card doesn't say 已下载, or no toast: %q", tt.Texts())
	}
	shot(t, tt, "skin-gallery-2-installed")
	// The card's 删除 asks too.
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("确认删除") || len(st.Installed()) != 1 {
		t.Fatalf("the card's 删除 doesn't ask first: %q", tt.Texts())
	}
	shot(t, tt, "skin-gallery-2-card-confirm")
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("v2.0.1") || tt.HasText("还没有下载的皮肤。打开皮肤库挑一款，或从文件夹载入自己做的。") {
		t.Fatalf("蓝图 Pro is not under 下载的皮肤: %q", tt.Texts())
	}
	shot(t, tt, "skin-gallery-3-listed")

	// Installing the pack for a newer Bowel is refused by the store too.
	for _, e := range skinGal.st.Peek().idx.Packs {
		if e.ID == "far-future" {
			if err := st.Install(context.Background(), e); err == nil {
				t.Error("a pack for Bowel 9.0.0 installs on 0.4.13")
			}
		}
	}

	// 删除 asks first, naming the skin, and removes nothing until confirmed.
	const asks = "「蓝图 Pro」会从这台电脑删除，之后可以在皮肤库重新下载"
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(asks) || !tt.HasText("确认删除") || !tt.HasText("取消") {
		t.Fatalf("删除 doesn't ask first: %q", tt.Texts())
	}
	if len(st.Installed()) != 1 || skinGal.st.Peek().busy["blueprint-pro"] != "" {
		t.Fatal("removed on the first press")
	}
	shot(t, tt, "skin-gallery-4-confirm")
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(asks) || len(st.Installed()) != 1 {
		t.Fatalf("取消 doesn't step back: %q", tt.Texts())
	}
	// Left alone, it stops asking.
	tt.Click("删除")
	tt.Frame()
	tt.Advance(skinConfirmFor + time.Second)
	tt.Frame()
	if tt.HasText(asks) || tt.HasText("确认删除") || len(st.Installed()) != 1 {
		t.Fatalf("still asking after %v: %q", skinConfirmFor, tt.Texts())
	}
	tt.Click("删除")
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	pump("the removal", func() bool { return skinGal.st.Peek().busy["blueprint-pro"] == "" })
	if len(st.Installed()) != 0 {
		t.Fatal("still installed")
	}
	if _, err := os.Stat(filepath.Join(st.Dir, "blueprint-pro")); !os.IsNotExist(err) {
		t.Errorf("its folder stays: %v", err)
	}
	if !tt.HasText("还没有下载的皮肤。打开皮肤库挑一款，或从文件夹载入自己做的。") {
		t.Errorf("not gone from the list: %q", tt.Texts())
	}
	if !tt.HasText("已删除「蓝图 Pro」") {
		t.Error("no toast says it was removed")
	}
	shot(t, tt, "skin-gallery-5-removed")
	noUntracked(t, tt)
}

// TestSkinGalleryRevertAsks: a newer version of a built-in pack, from the
// gallery, goes back to the built-in one only on a confirmed 还原内置.
func TestSkinGalleryRevertAsks(t *testing.T) {
	g := newTestGallery(t, []testPack{{id: "paper", version: "2.0.0", minApp: "0.4.0", accent: "#5B7A1E",
		names: map[string]any{"zh": "纸墨", "en": "Paper"}, notes: map[string]any{"en": "x"}, tags: []any{}}})
	schema, _ := skingallery.CompileSchema(skinfiles.Schema)
	st := &skingallery.Store{
		Dir: filepath.Join(g.root, "config", "skins"), IndexURL: g.srv.URL + "/skins/index.json", PublicKey: g.pub,
		AppVersion: "0.4.13", Builtin: settings.Skins, Schema: schema, Registry: &packRegistry{},
		BuiltinVersion: func(string) string { return "1.0.0" },
	}
	idx, err := st.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Install(context.Background(), idx.Packs[0]); err != nil {
		t.Fatal(err)
	}
	defer func(s *skingallery.Store) { skinStoreP = s }(skinStoreP)
	skinStoreP = st
	skinGal = newSkinGallery()
	defer func() { skinGal = newSkinGallery() }()
	updates := make(chan func(), 4)
	defer func(f func(*UI, func())) { galleryUpdate = f }(galleryUpdate)
	galleryUpdate = func(_ *UI, fn func()) { updates <- fn }
	defer i18n.Set("zh")
	i18n.Set("zh")

	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	u.set.section.Set("look")
	tt := ui.NewTesterWith(u.settingsView, 900, 1700, ui.TesterOptions{ReduceMotion: true})
	tt.Advance(time.Second)
	if err := tt.Click("还原内置"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("删除下载的「纸墨」2.0.0，换回内置的版本") || !tt.HasText("确认还原") {
		t.Fatalf("还原内置 doesn't ask first: %q", tt.Texts())
	}
	if !st.Has("paper") || !fileExists(filepath.Join(st.Dir, "paper", "skin.json")) {
		t.Fatal("reverted on the first press")
	}
	if err := tt.Click("确认还原"); err != nil {
		t.Fatal(err)
	}
	select {
	case fn := <-updates:
		fn()
	case <-time.After(10 * time.Second):
		t.Fatal("no removal")
	}
	if fileExists(filepath.Join(st.Dir, "paper", "skin.json")) {
		t.Error("the downloaded paper stays")
	}
	noUntracked(t, tt)
}

// TestSkinGalleryRefusesForgedIndex: an index signed with another key is
// not shown, and the dialog says why.
func TestSkinGalleryRefusesForgedIndex(t *testing.T) {
	g := newTestGallery(t, []testPack{{id: "forged", version: "1.0.0", minApp: "0.4.0", accent: "#123456",
		names: map[string]any{"zh": "伪造", "en": "Forged"}, notes: map[string]any{"en": "x"}, tags: []any{}}})
	other, _, _ := ed25519.GenerateKey(nil)
	st := &skingallery.Store{Dir: t.TempDir(), IndexURL: g.srv.URL + "/skins/index.json", PublicKey: other, Builtin: settings.Skins}
	defer func(s *skingallery.Store) { skinStoreP = s }(skinStoreP)
	skinStoreP = st
	skinGal = newSkinGallery()
	defer func() { skinGal = newSkinGallery() }()
	updates := make(chan func(), 4)
	defer func(f func(*UI, func())) { galleryUpdate = f }(galleryUpdate)
	galleryUpdate = func(_ *UI, fn func()) { updates <- fn }

	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	u.set.section.Set("look")
	tt := ui.NewTesterWith(u.settingsView, 900, 1700, ui.TesterOptions{})
	tt.Advance(time.Second)
	if err := tt.Click("皮肤库…"); err != nil {
		t.Fatal(err)
	}
	select {
	case fn := <-updates:
		fn()
	case <-time.After(10 * time.Second):
		t.Fatal("no answer")
	}
	tt.Frame()
	if skinGal.st.Peek().idx != nil || tt.HasText("伪造") {
		t.Fatal("a forged index is shown")
	}
	if !tt.HasText("读不到皮肤库：皮肤库的签名不对，可能被篡改，没有使用") {
		t.Errorf("doesn't say why: %q", tt.Texts())
	}
	noUntracked(t, tt)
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

// TestSkinGalleryLostAnswer: when the index's answer never reaches the
// dialog, it stops waiting, says so and offers 刷新; a late answer to the
// old fetch isn't shown; opening the gallery again after a failure fetches
// again.
func TestSkinGalleryLostAnswer(t *testing.T) {
	g := newTestGallery(t, []testPack{{id: "sakura-night", version: "1.2.0", minApp: "0.4.0", accent: "#E85D8E",
		names: map[string]any{"zh": "夜樱", "en": "Night Sakura"}, notes: map[string]any{"en": "x"}, tags: []any{}}})
	schema, _ := skingallery.CompileSchema(skinfiles.Schema)
	st := &skingallery.Store{Dir: t.TempDir(), IndexURL: g.srv.URL + "/skins/index.json", PublicKey: g.pub,
		AppVersion: "0.4.13", Builtin: settings.Skins, Schema: schema}
	defer func(s *skingallery.Store) { skinStoreP = s }(skinStoreP)
	skinStoreP = st
	skinGal = newSkinGallery()
	defer func() { skinGal = newSkinGallery() }()
	lost := make(chan func(), 4)
	updates := make(chan func(), 8)
	deliver := false
	defer func(f func(*UI, func())) { galleryUpdate = f }(galleryUpdate)
	galleryUpdate = func(_ *UI, fn func()) {
		if deliver {
			updates <- fn
		} else {
			lost <- fn
		}
	}
	defer i18n.Set("zh")
	i18n.Set("zh")

	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	u.set.section.Set("look")
	tt := ui.NewTesterWith(u.settingsView, 900, 1700, ui.TesterOptions{ReduceMotion: true})
	tt.Advance(time.Second)
	if err := tt.Click("皮肤库…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("正在读取皮肤库…") || tt.HasText("刷新") {
		t.Fatalf("not reading: %q", tt.Texts())
	}
	var late func()
	select {
	case late = <-lost: // the answer, held back as if lost
	case <-time.After(10 * time.Second):
		t.Fatal("no fetch")
	}
	tt.Advance(skinFetchFor + 6*time.Second)
	tt.Frame()
	if !tt.HasText("读不到皮肤库：皮肤库没有回应，点「刷新」再试") || !tt.HasText("刷新") {
		t.Fatalf("still waiting after %v: %q", skinFetchFor, tt.Texts())
	}
	late()
	tt.Frame()
	if skinGal.st.Peek().idx != nil || !tt.HasText("刷新") {
		t.Fatal("a late answer to the old fetch is shown")
	}

	// Closed and opened again, it fetches again; this time the answer comes.
	deliver = true
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("皮肤库…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case fn := <-updates:
		fn()
	case <-time.After(10 * time.Second):
		t.Fatal("opening again after a failure doesn't fetch")
	}
	tt.Frame()
	if skinGal.st.Peek().idx == nil || !tt.HasText("夜樱") {
		t.Fatalf("not listed: %q", tt.Texts())
	}
	noUntracked(t, tt)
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

// The gallery's dialog on its own, as Settings → 皮肤 opens it: it runs
// while the settings screen waits to be ported.

// galleryParts is the gallery's dialog over st, closed, with what its
// downloads send back run by pump until want holds.
func galleryParts(t *testing.T, st *skingallery.Store) (u *UI, tt *ui.Tester, pump func(what string, want func() bool)) {
	t.Helper()
	old := skinStoreP
	skinStoreP = st
	skinGal = newSkinGallery()
	updates := make(chan func(), 32)
	oldUpdate := galleryUpdate
	galleryUpdate = func(_ *UI, fn func()) { updates <- fn }
	i18n.Set("zh")
	t.Cleanup(func() {
		skinStoreP, galleryUpdate, skinGal = old, oldUpdate, newSkinGallery()
		i18n.Set("zh")
	})
	u = snapUI()
	tt = ui.NewTesterWith(func() { u.skinGalleryDialog(palette(), st) }, 900, 900, ui.TesterOptions{ReduceMotion: true})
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

// openGallery opens the dialog and reads the index, as 皮肤库… does.
func openGallery(u *UI, tt *ui.Tester, st *skingallery.Store) {
	skinGal.open.Set(true)
	u.fetchSkinIndex(st)
	tt.Frame()
}

// The dialog reads the index, shows each pack with its preview, and
// downloads one; a pack for a newer Bowel says so. Closed, it goes.
func TestGalleryDialogDownloads(t *testing.T) {
	g := newTestGallery(t, []testPack{
		{id: "sakura-night", version: "1.2.0", minApp: "0.4.0", plain: true, accent: "#E85D8E",
			names: map[string]any{"zh": "夜樱", "en": "Night Sakura"}, notes: map[string]any{"zh": "樱花粉", "en": "x"}, tags: []any{"seasonal"}},
		{id: "blueprint-pro", version: "2.0.1", minApp: "0.4.0", accent: "#3B7BFF",
			names: map[string]any{"zh": "蓝图 Pro", "en": "Blueprint Pro"}, notes: map[string]any{"en": "x"}, tags: []any{}},
		{id: "far-future", version: "1.0.0", minApp: "9.0.0", accent: "#FF3FA4",
			names: map[string]any{"zh": "未来", "en": "Far Future"}, notes: map[string]any{"en": "x"}, tags: []any{}},
	})
	schema, _ := skingallery.CompileSchema(skinfiles.Schema)
	st := &skingallery.Store{Dir: filepath.Join(g.root, "config", "skins"), IndexURL: g.srv.URL + "/skins/index.json", PublicKey: g.pub,
		AppVersion: "0.4.13", Builtin: settings.Skins, Schema: schema, Registry: &packRegistry{}}
	u, tt, pump := galleryParts(t, st)
	if tt.HasText("皮肤库") {
		t.Fatalf("the dialog shows closed: %q", tt.Texts())
	}
	openGallery(u, tt, st)
	if !tt.HasText("正在读取皮肤库…") || tt.HasText("刷新") {
		t.Fatalf("not reading: %q", tt.Texts())
	}
	pump("the index", func() bool { return skinGal.st.Peek().idx != nil || skinGal.st.Peek().err != "" })
	if err := skinGal.st.Peek().err; err != "" {
		t.Fatal(err)
	}
	pump("the preview", func() bool { return len(skinGal.st.Peek().previews) == 1 })
	for _, want := range []string{"夜樱", "蓝图 Pro", "未来", "需要 Bowel 9.0.0", "v1.2.0", "seasonal", "刷新"} {
		if !tt.HasText(want) {
			t.Errorf("the gallery lacks %q: %q", want, tt.Texts())
		}
	}
	// The preview stands in for the swatch, above the card's name.
	r, ok := tt.Find("夜樱")
	if !ok {
		t.Fatalf("no 夜樱: %q", tt.Texts())
	}
	if x, y := int(r.X)+20, int(r.Y)-50; !near(tt, x, y, mygostyle.RGBA(galleryGreen.R, galleryGreen.G, galleryGreen.B, 1), 30) {
		t.Errorf("no preview above 夜樱: %v at %d, %d", tt.Image().At(x, y), x, y)
	}
	shot(t, tt, "gallery-dialog-open")

	if err := tt.Click("下载"); err != nil { // the first card: 蓝图 Pro
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("正在下载…") {
		t.Errorf("no 正在下载… while it downloads: %q", tt.Texts())
	}
	pump("the download", func() bool { return skinGal.st.Peek().busy["blueprint-pro"] == "" })
	if got := st.Installed(); len(got) != 1 || got[0].ID != "blueprint-pro" || got[0].Version != "2.0.1" {
		t.Fatalf("installed %+v; toasts %q", got, u.set.toasts)
	}
	if !tt.HasText("已下载") || !slices.Contains(u.set.toasts.Peek(), "已下载「蓝图 Pro」2.0.1") {
		t.Errorf("the card doesn't say 已下载, or no toast: %q, %q", tt.Texts(), u.set.toasts)
	}
	if _, ok := tt.Find("删除"); !ok {
		t.Errorf("a downloaded pack has no 删除: %q", tt.Texts())
	}
	shot(t, tt, "gallery-dialog-downloaded")
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if skinGal.open.Peek() || tt.HasText("蓝图 Pro") {
		t.Errorf("关闭 leaves the dialog: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// 还原内置 asks first, stops asking when left alone, and once confirmed
// takes the downloaded version of a built-in pack away.
func TestGalleryDialogRevertAsks(t *testing.T) {
	g := newTestGallery(t, []testPack{{id: "paper", version: "2.0.0", minApp: "0.4.0", accent: "#5B7A1E",
		names: map[string]any{"zh": "纸墨", "en": "Paper"}, notes: map[string]any{"en": "x"}, tags: []any{}}})
	schema, _ := skingallery.CompileSchema(skinfiles.Schema)
	st := &skingallery.Store{Dir: filepath.Join(g.root, "config", "skins"), IndexURL: g.srv.URL + "/skins/index.json", PublicKey: g.pub,
		AppVersion: "0.4.13", Builtin: settings.Skins, Schema: schema, Registry: &packRegistry{},
		BuiltinVersion: func(string) string { return "1.0.0" }}
	idx, err := st.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Install(context.Background(), idx.Packs[0]); err != nil {
		t.Fatal(err)
	}
	u, tt, pump := galleryParts(t, st)
	openGallery(u, tt, st)
	pump("the index", func() bool { return skinGal.st.Peek().idx != nil })
	const asks = "删除下载的「纸墨」2.0.0，换回内置的版本"
	if err := tt.Click("还原内置"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText(asks) || !tt.HasText("确认还原") || !tt.HasText("取消") {
		t.Fatalf("还原内置 doesn't ask first: %q", tt.Texts())
	}
	if !fileExists(filepath.Join(st.Dir, "paper", "skin.json")) {
		t.Fatal("reverted on the first press")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(asks) {
		t.Fatalf("取消 doesn't step back: %q", tt.Texts())
	}
	// Left alone, it stops asking.
	if err := tt.Click("还原内置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(asks) {
		t.Fatalf("还原内置 doesn't ask again: %q", tt.Texts())
	}
	tt.Advance(skinConfirmFor + time.Second)
	if tt.HasText(asks) || tt.HasText("确认还原") {
		t.Fatalf("still asking after %v: %q", skinConfirmFor, tt.Texts())
	}
	tt.Click("还原内置")
	tt.Frame()
	if err := tt.Click("确认还原"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	pump("the removal", func() bool { return skinGal.st.Peek().busy["paper"] == "" })
	if fileExists(filepath.Join(st.Dir, "paper", "skin.json")) {
		t.Error("the downloaded paper stays")
	}
	if !slices.Contains(u.set.toasts.Peek(), "已删除「纸墨」") {
		t.Errorf("no toast says it was removed: %q", u.set.toasts)
	}
	// The gallery's 2.0.0 is newer than the built-in one again.
	if !tt.HasText("下载") || tt.HasText("还原内置") {
		t.Errorf("the card doesn't offer the download again: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// An index signed with another key is not shown, and the dialog says why.
func TestGalleryDialogRefusesForgedIndex(t *testing.T) {
	g := newTestGallery(t, []testPack{{id: "forged", version: "1.0.0", minApp: "0.4.0", accent: "#123456",
		names: map[string]any{"zh": "伪造", "en": "Forged"}, notes: map[string]any{"en": "x"}, tags: []any{}}})
	other, _, _ := ed25519.GenerateKey(nil)
	st := &skingallery.Store{Dir: t.TempDir(), IndexURL: g.srv.URL + "/skins/index.json", PublicKey: other, Builtin: settings.Skins}
	u, tt, pump := galleryParts(t, st)
	openGallery(u, tt, st)
	pump("the answer", func() bool { return !skinGal.st.Peek().loading })
	if skinGal.st.Peek().idx != nil || tt.HasText("伪造") {
		t.Fatal("a forged index is shown")
	}
	if !tt.HasText("读不到皮肤库：皮肤库的签名不对，可能被篡改，没有使用") || !tt.HasText("刷新") {
		t.Errorf("doesn't say why, or no 刷新: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// When the index's answer never comes, the dialog stops waiting, says so
// and offers 刷新; a late answer to the old fetch isn't shown; 刷新
// fetches again.
func TestGalleryDialogLostAnswer(t *testing.T) {
	g := newTestGallery(t, []testPack{{id: "sakura-night", version: "1.2.0", minApp: "0.4.0", accent: "#E85D8E",
		names: map[string]any{"zh": "夜樱", "en": "Night Sakura"}, notes: map[string]any{"en": "x"}, tags: []any{}}})
	schema, _ := skingallery.CompileSchema(skinfiles.Schema)
	st := &skingallery.Store{Dir: t.TempDir(), IndexURL: g.srv.URL + "/skins/index.json", PublicKey: g.pub,
		AppVersion: "0.4.13", Builtin: settings.Skins, Schema: schema}
	u, tt, pump := galleryParts(t, st)
	lost := make(chan func(), 4)
	var deliver atomic.Bool
	pass := galleryUpdate
	galleryUpdate = func(u *UI, fn func()) {
		if deliver.Load() {
			pass(u, fn)
		} else {
			lost <- fn
		}
	}
	openGallery(u, tt, st)
	var late func()
	select {
	case late = <-lost: // the answer, held back as if lost
	case <-time.After(10 * time.Second):
		t.Fatal("no fetch")
	}
	tt.Advance(skinFetchFor + 6*time.Second)
	if !tt.HasText("读不到皮肤库：皮肤库没有回应，点「刷新」再试") || !tt.HasText("刷新") {
		t.Fatalf("still waiting after %v: %q", skinFetchFor, tt.Texts())
	}
	late()
	tt.Frame()
	if skinGal.st.Peek().idx != nil || !tt.HasText("刷新") {
		t.Fatal("a late answer to the old fetch is shown")
	}
	deliver.Store(true)
	if err := tt.Click("刷新"); err != nil {
		t.Fatal(err)
	}
	pump("the index", func() bool { return skinGal.st.Peek().idx != nil })
	if !tt.HasText("夜樱") {
		t.Fatalf("not listed: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// The dialog keeps what it shows inside its panel at every window size
// Bowel allows (#501): each card, 刷新 and 关闭, and the list with its
// scroll bar, the list starting under the title and its note.
func TestGalleryDialogFits(t *testing.T) {
	var packs []testPack
	// Notes of one line and of two make cards of different heights in a row.
	for i, id := range []string{"glow", "print", "sakura", "samaritan", "ink", "aurora", "obsidian"} {
		note := "短"
		if i%2 == 0 {
			note = "绿色荧光的老终端：等宽字、扫描线、直角，再多说几句"
		}
		packs = append(packs, testPack{id: id, version: "1.0.0", minApp: "0.4.0", plain: true, accent: "#E85D8E",
			names: map[string]any{"zh": id, "en": id}, notes: map[string]any{"zh": note, "en": "x"}, tags: []any{"soft", "seasonal"}})
	}
	g := newTestGallery(t, packs)
	schema, _ := skingallery.CompileSchema(skinfiles.Schema)
	st := &skingallery.Store{Dir: filepath.Join(g.root, "config", "skins"), IndexURL: g.srv.URL + "/skins/index.json", PublicKey: g.pub,
		AppVersion: "0.4.13", Builtin: settings.Skins, Schema: schema, Registry: &packRegistry{}}
	u, tt, pump := galleryParts(t, st)
	openGallery(u, tt, st)
	pump("the index", func() bool { return skinGal.st.Peek().idx != nil || skinGal.st.Peek().err != "" })
	if err := skinGal.st.Peek().err; err != "" {
		t.Fatal(err)
	}
	// With its preview, a card shows its name once, under it.
	pump("the previews", func() bool { return len(skinGal.st.Peek().previews) == len(packs) })
	inside := func(r, in ui.Rect) bool {
		const e = 0.5
		return r.X >= in.X-e && r.Y >= in.Y-e && r.X+r.W <= in.X+in.W+e && r.Y+r.H <= in.Y+in.H+e
	}
	// The settings window's least size, the main window's, and a wide one.
	for _, sz := range [][2]float32{{680, 440}, {960, 660}, {1400, 900}} {
		tt.Resize(sz[0], sz[1])
		tt.Advance(300 * time.Millisecond)
		panel, ok := tt.AccessByRole(ui.RoleDialog, "")
		if !ok {
			t.Fatalf("%v: no dialog", sz)
		}
		list, ok := tt.AccessByRole(ui.RoleScroll, "")
		if !ok {
			t.Fatalf("%v: no list", sz)
		}
		if !inside(panel.Bounds, ui.Rect{W: sz[0], H: sz[1]}) {
			t.Errorf("%v: the panel %v is outside the window", sz, panel.Bounds)
		}
		// The scroll bar is drawn along the list's right edge.
		if !inside(list.Bounds, panel.Bounds) {
			t.Errorf("%v: the list %v leaves the panel %v", sz, list.Bounds, panel.Bounds)
		}
		for _, s := range []string{"皮肤库", "刷新", "关闭"} {
			if r, ok := tt.Find(s); !ok || !inside(r, panel.Bounds) {
				t.Errorf("%v: %s %v (shown %v) leaves the panel %v", sz, s, r, ok, panel.Bounds)
			}
		}
		note, _ := tt.Find("来自 bowel.dev/skins 的皮肤，都只是数据，不运行代码。下载前会核对皮肤库的签名和每个文件的哈希。")
		if !inside(note, panel.Bounds) {
			t.Errorf("%v: the note %v leaves the panel %v", sz, note, panel.Bounds)
		}
		if list.Bounds.Y < note.Y+note.H {
			t.Errorf("%v: the list (top %v) starts under the note (bottom %v)", sz, list.Bounds.Y, note.Y+note.H)
		}
		// Each card's name, in a row of the list, sits across the panel's
		// width; the first row shows whole, its preview under the note.
		for _, pk := range packs {
			r, ok := tt.Find(pk.id)
			if !ok {
				t.Fatalf("%v: no card %s: %q", sz, pk.id, tt.Texts())
			}
			if r.X < list.Bounds.X || r.X+r.W > list.Bounds.X+list.Bounds.W {
				t.Errorf("%v: card %s %v leaves the list %v", sz, pk.id, r, list.Bounds)
			}
			// Scrolled to the top, no card starts above the list: its
			// preview (padding 6, 118 high, gap 6) is over its name.
			if top := r.Y - 6 - 118 - 6; top < list.Bounds.Y-1 {
				t.Errorf("%v: card %s (top %v) is cut by the list's top %v", sz, pk.id, top, list.Bounds.Y)
			}
		}
		shot(t, tt, fmt.Sprintf("gallery-dialog-fits-%vx%v", sz[0], sz[1]))
	}
}

// A pack whose theme color is missing or not one, as in a skin.json put in
// the folder by hand, is listed in ink and can be removed, and a gallery
// entry like it has its card: neither takes the app down.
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
				u.skinGallerySection(&p, settings.Settings{})
				for _, e := range idx.Packs {
					u.galleryCard(&p, st, e, "")
				}
			})
		}, 900, 2400, ui.TesterOptions{ReduceMotion: true})
		tt.Advance(time.Second)
		for id, a := range accents {
			if texts := tt.Texts(); !slices.Contains(texts, id) || !slices.Contains(texts, "card "+id) {
				t.Errorf("dark %v: no row or no card for %s: %q", dark, id, texts)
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
