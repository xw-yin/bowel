package skingallery

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// gallery is a test gallery: packs built from a folder and served, signed
// with a key of the test's own.
type gallery struct {
	srv   *httptest.Server
	pub   ed25519.PublicKey
	priv  ed25519.PrivateKey
	files map[string][]byte
	mu    sync.Mutex
}

func newGallery(t *testing.T, root string) *gallery {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(nil)
	g := &gallery{pub: pub, priv: priv}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		b, ok := g.files[strings.TrimPrefix(r.URL.Path, "/skins/")]
		g.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(g.srv.Close)
	g.build(t, root)
	return g
}

func (g *gallery) build(t *testing.T, root string) {
	t.Helper()
	s, err := CompileSchema(repoSchemaT(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := BuildIndex(root, "", s, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"index.json": b.JSON, "index.json.sig": []byte(Sign(g.priv, b.JSON))}
	for k, v := range b.Zips {
		files[k] = v
	}
	g.mu.Lock()
	g.files = files
	g.mu.Unlock()
}

func (g *gallery) set(name string, body []byte) {
	g.mu.Lock()
	g.files[name] = body
	g.mu.Unlock()
}

func (g *gallery) url() string { return g.srv.URL + "/skins/index.json" }

func repoSchemaT(t *testing.T) []byte {
	b, err := os.ReadFile("../../skins/schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// writePack writes a pack: paper's skin.json under another id and version.
func writePack(t *testing.T, root, id, version, minApp string) {
	t.Helper()
	var m map[string]any
	b, _ := os.ReadFile("../../skins/paper/skin.json")
	json.Unmarshal(b, &m)
	m["id"], m["version"], m["minApp"] = id, version, minApp
	m["names"] = map[string]any{"zh": id + "（中）", "en": strings.ToUpper(id[:1]) + id[1:]}
	out, _ := json.MarshalIndent(m, "", "  ")
	dir := filepath.Join(root, id)
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "skin.json"), out, 0o644); err != nil {
		t.Fatal(err)
	}
}

type fakeRegistry struct {
	mu   sync.Mutex
	dirs map[string]string
	n    int
	fail bool
}

func (r *fakeRegistry) Register(dir string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fail {
		return errors.New("engine says no")
	}
	if r.dirs == nil {
		r.dirs = map[string]string{}
	}
	m, err := readMeta(dir)
	if err != nil {
		return err
	}
	r.dirs[m.ID] = dir
	r.n++
	return nil
}

func (r *fakeRegistry) Unregister(id string) {
	r.mu.Lock()
	delete(r.dirs, id)
	r.mu.Unlock()
}

func (r *fakeRegistry) has(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.dirs[id]
	return ok
}

func newStore(t *testing.T, g *gallery, reg Registry) *Store {
	return &Store{Dir: filepath.Join(t.TempDir(), "skins"), IndexURL: g.url(), PublicKey: g.pub,
		AppVersion: "0.5.0", Builtin: []string{"paper"}, SchemaJSON: repoSchemaT(t), Registry: reg}
}

func entry(t *testing.T, idx *Index, id string) Entry {
	for _, e := range idx.Packs {
		if e.ID == id {
			return e
		}
	}
	t.Fatalf("%s not in the index", id)
	return Entry{}
}

// TestInstallUpdateRemove: a pack from a signed index installs, lists,
// updates to a newer version and is removed; the selected skin then
// falls back to paper.
func TestInstallUpdateRemove(t *testing.T) {
	root := t.TempDir()
	writePack(t, root, "dusk-test", "1.0.0", "0.5.0")
	writePack(t, root, "future", "1.0.0", "9.0.0")
	g := newGallery(t, root)
	reg := &fakeRegistry{}
	s := newStore(t, g, reg)
	ctx := context.Background()

	idx, err := s.Fetch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Packs) != 2 {
		t.Fatalf("%d packs", len(idx.Packs))
	}
	e := entry(t, idx, "dusk-test")
	if e.Files["skin.json"] == "" || e.ZipSHA == "" || !e.Light || !e.Dark {
		t.Errorf("entry %+v", e)
	}
	if err := s.Install(ctx, e); err != nil {
		t.Fatal(err)
	}
	if got := s.Installed(); len(got) != 1 || got[0].ID != "dusk-test" || got[0].Version != "1.0.0" {
		t.Fatalf("installed %+v", got)
	}
	if !reg.has("dusk-test") || s.Resolve("dusk-test") != "dusk-test" {
		t.Error("not registered, or not resolved")
	}

	// minApp newer than the app: listed, not installed.
	if err := s.Install(ctx, entry(t, idx, "future")); !errors.Is(err, ErrTooNew) {
		t.Errorf("future installs: %v", err)
	}

	// A newer version is offered, and installs in place of the old one.
	writePack(t, root, "dusk-test", "1.1.0", "0.5.0")
	g.build(t, root)
	idx, _ = s.Fetch(ctx)
	ups := s.Updates(idx)
	if len(ups) != 1 || ups[0].Entry.Version != "1.1.0" || ups[0].Installed.Version != "1.0.0" {
		t.Fatalf("updates %+v", ups)
	}
	if err := s.Install(ctx, ups[0].Entry); err != nil {
		t.Fatal(err)
	}
	if got := s.Installed(); len(got) != 1 || got[0].Version != "1.1.0" {
		t.Fatalf("after update %+v", got)
	}
	if len(s.Updates(idx)) != 0 {
		t.Error("still offered after updating")
	}
	if left, _ := filepath.Glob(filepath.Join(s.Dir, ".install-*")); len(left) > 0 {
		t.Errorf("left behind %v", left)
	}

	if err := s.Remove("paper"); !errors.Is(err, ErrBuiltin) {
		t.Errorf("paper removed: %v", err)
	}
	if err := s.Remove("dusk-test"); err != nil {
		t.Fatal(err)
	}
	if len(s.Installed()) != 0 || reg.has("dusk-test") {
		t.Error("still there after removing")
	}
	if s.Resolve("dusk-test") != Fallback || s.Resolve("") != Fallback || s.Resolve("paper") != "paper" {
		t.Error("no fallback to paper")
	}
}

// TestRefusesTampering: a changed index, a signature by another key, a
// changed zip and a zip with files the index doesn't list are refused,
// and leave nothing installed.
func TestRefusesTampering(t *testing.T) {
	root := t.TempDir()
	writePack(t, root, "dusk-test", "1.0.0", "0.5.0")
	g := newGallery(t, root)
	s := newStore(t, g, nil)
	ctx := context.Background()
	idx, err := s.Fetch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	e := entry(t, idx, "dusk-test")

	orig := g.files["index.json"]
	g.set("index.json", bytes.Replace(orig, []byte(`"1.0.0"`), []byte(`"1.0.1"`), 1))
	if _, err := s.Fetch(ctx); !errors.Is(err, ErrSignature) {
		t.Errorf("changed index: %v", err)
	}
	_, other, _ := ed25519.GenerateKey(nil)
	g.set("index.json", orig)
	g.set("index.json.sig", []byte(Sign(other, orig)))
	if _, err := s.Fetch(ctx); !errors.Is(err, ErrSignature) {
		t.Errorf("other key: %v", err)
	}

	z := g.files[e.Zip]
	bad := append([]byte{}, z...)
	bad[len(bad)/2] ^= 0xff
	g.set(e.Zip, bad)
	if err := s.Install(ctx, e); !errors.Is(err, ErrHash) {
		t.Errorf("changed zip: %v", err)
	}

	// The zip's hash matches (a forged index entry), but a file in it
	// climbs out of the pack.
	for _, name := range []string{"../evil.json", "/abs.json", "a/../../x.png", ".hidden"} {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, _ := zw.Create("skin.json")
		w.Write([]byte("{}"))
		w, _ = zw.Create(name)
		w.Write([]byte("x"))
		zw.Close()
		forged := e
		forged.ZipSHA = sha(buf.Bytes())
		forged.Files = map[string]string{"skin.json": sha([]byte("{}")), name: sha([]byte("x"))}
		g.set(e.Zip, buf.Bytes())
		if err := s.Install(ctx, forged); err == nil || !strings.Contains(err.Error(), "not a path") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(s.Installed()) != 0 {
		t.Error("something installed")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(s.Dir), "evil.json")); err == nil {
		t.Error("wrote outside the folder")
	}
}

// TestRefusesBadPack: a pack that fails the checks, or that the engine
// refuses, is not installed, and an installed version stays.
func TestRefusesBadPack(t *testing.T) {
	root := t.TempDir()
	writePack(t, root, "dusk-test", "1.0.0", "0.5.0")
	g := newGallery(t, root)
	reg := &fakeRegistry{}
	s := newStore(t, g, reg)
	ctx := context.Background()
	idx, _ := s.Fetch(ctx)
	if err := s.Install(ctx, entry(t, idx, "dusk-test")); err != nil {
		t.Fatal(err)
	}

	writePack(t, root, "dusk-test", "1.1.0", "0.5.0")
	g.build(t, root)
	idx, _ = s.Fetch(ctx)
	s.Engine = func(string) []string { return []string{"light.ink: 3.1:1 on paper; at least 7:1"} }
	err := s.Install(ctx, entry(t, idx, "dusk-test"))
	if err == nil || !strings.Contains(err.Error(), "light.ink") {
		t.Errorf("engine's finding: %v", err)
	}
	s.Engine = nil
	reg.fail = true
	if err := s.Install(ctx, entry(t, idx, "dusk-test")); err == nil {
		t.Error("the engine's refusal is ignored")
	}
	reg.fail = false
	if got := s.Installed(); len(got) != 1 || got[0].Version != "1.0.0" {
		t.Errorf("the installed version is gone: %+v", got)
	}
}

// TestCheckFiles: files a pack may not hold, and budgets.
func TestCheckFiles(t *testing.T) {
	root := t.TempDir()
	writePack(t, root, "dusk-test", "1.0.0", "0.5.0")
	dir := filepath.Join(root, "dusk-test")
	os.WriteFile(filepath.Join(dir, "run.sh"), []byte("#!/bin/sh"), 0o755)
	os.WriteFile(filepath.Join(dir, "bad.svg"), []byte(`<svg><script>alert(1)</script></svg>`), 0o644)
	os.WriteFile(filepath.Join(dir, "far.svg"), []byte(`<svg><image href="https://x.test/a.png"/></svg>`), 0o644)
	os.WriteFile(filepath.Join(dir, "fake.png"), []byte("not a png"), 0o644)
	os.WriteFile(filepath.Join(dir, "big.webp"), make([]byte, MaxImage+1), 0o644)
	os.WriteFile(filepath.Join(dir, ".DS_Store"), []byte("x"), 0o644)
	_, fs := Check(dir, "", nil, nil)
	got := fs.Error()
	for _, want := range []string{"run.sh: not a file", "bad.svg: holds", "far.svg: holds", "fake.png: not a PNG", "big.webp: 1024 KB"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "DS_Store") {
		t.Error(".DS_Store reported")
	}
	if _, fs := Check(dir, "other", nil, nil); !strings.Contains(fs.Error(), `the gallery lists it as "other"`) {
		t.Error("an id other than the index's passes")
	}
}

// TestLoadDir: a folder loaded for development is registered from where
// it is, registered again when saved, and reported when a save breaks it.
func TestLoadDir(t *testing.T) {
	WatchEvery = 20 * time.Millisecond
	root := t.TempDir()
	writePack(t, root, "dev-skin", "0.1.0", "0.5.0")
	reg := &fakeRegistry{}
	s := &Store{Dir: filepath.Join(t.TempDir(), "skins"), Registry: reg, Builtin: []string{"paper"}}
	got := make(chan error, 8)
	id, err := s.LoadDir(filepath.Join(root, "dev-skin"), func(id string, err error) { got <- err })
	if err != nil || id != "dev-skin" {
		t.Fatal(id, err)
	}
	if p := s.Installed(); len(p) != 1 || !p[0].Dev || !reg.has("dev-skin") {
		t.Fatalf("%+v", p)
	}
	time.Sleep(30 * time.Millisecond)
	writePack(t, root, "dev-skin", "0.2.0", "0.5.0")
	os.Chtimes(filepath.Join(root, "dev-skin", "skin.json"), time.Now().Add(time.Second), time.Now().Add(time.Second))
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the save was not seen")
	}
	os.WriteFile(filepath.Join(root, "dev-skin", "skin.json"), []byte("{"), 0o644)
	select {
	case err := <-got:
		if err == nil {
			t.Fatal("a broken save passes")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the broken save was not seen")
	}
	if err := s.Remove("dev-skin"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "dev-skin", "skin.json")); err != nil {
		t.Error("removing a dev folder deleted its files")
	}
	if len(s.Installed()) != 0 || reg.has("dev-skin") {
		t.Error("still loaded")
	}
}

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0}, {"1.0.1", "1.0.0", 1}, {"0.9.0", "0.10.0", -1}, {"v1.2", "1.2.0", 0},
		{"1.0.0-beta.1", "1.0.0", -1}, {"1.0.0-beta.2", "1.0.0-beta.10", -1}, {"1.0.0-alpha", "1.0.0-alpha.1", -1},
	} {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%s, %s) = %d", c.a, c.b, got)
		}
	}
}

// TestBuildIsReproducible: the same packs make the same zips, so a zip's
// hash only moves when its pack does.
func TestBuildIsReproducible(t *testing.T) {
	s, _ := CompileSchema(repoSchemaT(t))
	a, err := BuildIndex("../../skins", "", s, nil, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := BuildIndex("../../skins", "", s, nil, time.Unix(0, 0))
	if !bytes.Equal(a.JSON, b.JSON) {
		t.Error("two builds differ")
	}
	if len(a.Index.Packs) < 2 {
		t.Errorf("%d packs", len(a.Index.Packs))
	}
}

// TestBuiltinUpdate: a built-in pack installs from the gallery only as a
// newer version than the app bundles, and removing it goes back to the
// bundled one; the bundled one itself can't be removed.
func TestBuiltinUpdate(t *testing.T) {
	root := t.TempDir()
	writePack(t, root, "paper", "1.1.0", "0.5.0")
	g := newGallery(t, root)
	reg := &fakeRegistry{}
	s := newStore(t, g, reg)
	ctx := context.Background()
	idx, _ := s.Fetch(ctx)
	e := entry(t, idx, "paper")

	if err := s.Install(ctx, e); !errors.Is(err, ErrBuiltinCurrent) {
		t.Errorf("with no bundled version known, it installs: %v", err)
	}
	s.BuiltinVersion = func(string) string { return "1.1.0" }
	if s.BuiltinUpdate(e) || !errors.Is(s.Install(ctx, e), ErrBuiltinCurrent) {
		t.Error("the same version as the bundled one installs")
	}
	s.BuiltinVersion = func(string) string { return "1.0.0" }
	if !s.BuiltinUpdate(e) {
		t.Fatal("1.1.0 is not an update of 1.0.0")
	}
	if err := s.Install(ctx, e); err != nil {
		t.Fatal(err)
	}
	if got := s.Installed(); len(got) != 1 || got[0].ID != "paper" || !reg.has("paper") {
		t.Fatalf("%+v", got)
	}
	if err := s.Remove("paper"); err != nil {
		t.Fatal(err)
	}
	if len(s.Installed()) != 0 || reg.has("paper") || !s.Has("paper") {
		t.Error("the update stays, or paper is gone with it")
	}
	if err := s.Remove("paper"); !errors.Is(err, ErrBuiltin) {
		t.Errorf("the bundled paper is removed: %v", err)
	}
}

// TestCover: the gallery's cover is the app wearing the pack, in the
// appearance in use when there is one, and an older index's window
// preview otherwise.
func TestCover(t *testing.T) {
	e := func(names ...string) Entry {
		m := map[string]string{}
		for _, n := range names {
			m[n] = "previews/x/" + n + ".png"
		}
		return Entry{Previews: m}
	}
	for _, c := range []struct {
		e    Entry
		dark bool
		want string
	}{
		{e("app-light", "app-dark", "window-light", "window-dark"), false, "app-light"},
		{e("app-light", "app-dark", "window-light", "window-dark"), true, "app-dark"},
		{e("app-dark", "window-light", "window-dark"), false, "app-dark"},
		{e("window-light", "window-dark"), true, "window-dark"},
		{e("card-light"), true, "card-light"},
		{e(), false, ""},
	} {
		if got := c.e.Cover(c.dark); got != c.want {
			t.Errorf("Cover(%v) of %v = %q, want %q", c.dark, c.e.Previews, got, c.want)
		}
	}
}

// The app's list shows the thumbnail in its language and appearance, else
// the nearest there is; an index made before thumbnails has its covers.
func TestThumb(t *testing.T) {
	all := map[string]string{"app-light": "a", "app-dark": "b"}
	for _, n := range ThumbNames() {
		all[n] = n
	}
	for _, c := range []struct {
		previews map[string]string
		lang     string
		dark     bool
		want     string
	}{
		{all, "zh", false, "thumb-light-zh"},
		{all, "zh-Hant", true, "thumb-dark-zh-Hant"},
		{all, "ko", true, "thumb-dark-en"},
		{map[string]string{"app-dark": "", "thumb-dark-ja": "", "thumb-dark-en": ""}, "ja", false, "thumb-dark-ja"},
		{map[string]string{"app-light": "", "app-dark": ""}, "zh", true, "app-dark"},
		{nil, "zh", false, ""},
	} {
		if got := (Entry{Previews: c.previews}).Thumb(c.lang, c.dark); got != c.want {
			t.Errorf("Thumb(%s, %v) of %v = %q, want %q", c.lang, c.dark, c.previews, got, c.want)
		}
	}
}
