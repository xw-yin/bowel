package skingallery

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// PreviewNames are the previews CI renders of each pack, as
// <surface>-<appearance>.png, and the keys of Entry.Previews. The first
// two are the covers: the app's main window wearing the pack (bowel skin
// render --surface app). app-map is the same window with the map open;
// window, map and card are one surface's layers alone, for a closer look.
var PreviewNames = []string{
	"app-light", "app-dark", "app-map-light", "app-map-dark",
	"window-light", "window-dark", "map-light", "map-dark", "card-light", "card-dark",
}

// ThumbLangs are the languages the thumbnails are drawn in.
var ThumbLangs = []string{"zh", "zh-Hant", "en", "ja"}

// ThumbNames are the covers again as the app lists them, small and in each
// language: thumb-<appearance>-<language>.png. The covers are for a page a
// few of them fill; thirty of those are 20 MB to download and half a GB of
// pixels.
func ThumbNames() []string {
	var out []string
	for _, look := range []string{"light", "dark"} {
		for _, l := range ThumbLangs {
			out = append(out, "thumb-"+look+"-"+l)
		}
	}
	return out
}

// Thumb is the thumbnail to show for e in the given appearance and
// language: in the other appearance when the pack has one alone, in
// English when there is none in lang, and the cover of an older index.
func (e Entry) Thumb(lang string, dark bool) string {
	looks := [2]string{"light", "dark"}
	if dark {
		looks[0], looks[1] = looks[1], looks[0]
	}
	for _, l := range []string{lang, "en"} {
		for _, look := range looks {
			if _, ok := e.Previews["thumb-"+look+"-"+l]; ok {
				return "thumb-" + look + "-" + l
			}
		}
	}
	return e.Cover(dark)
}

// Cover is the preview to show for e in the given appearance: the app
// wearing the pack, in that appearance if there is one, else in the other;
// a texture-only preview when an older index has no app ones. "" for none.
func (e Entry) Cover(dark bool) string {
	looks := [2]string{"light", "dark"}
	if dark {
		looks[0], looks[1] = looks[1], looks[0]
	}
	for _, surface := range []string{"app", "window"} {
		for _, look := range looks {
			if _, ok := e.Previews[surface+"-"+look]; ok {
				return surface + "-" + look
			}
		}
	}
	for _, n := range PreviewNames {
		if _, ok := e.Previews[n]; ok {
			return n
		}
	}
	return ""
}

// zipTime is every file's time in a pack's zip, so that the same pack
// makes the same zip, byte for byte, and its hash only moves with it.
var zipTime = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

// Build is what BuildIndex makes.
type Build struct {
	Index Index
	JSON  []byte            // index.json as published
	Zips  map[string][]byte // name → zip, relative to the index
}

// BuildIndex packs every skins/<id>/ under root: it checks each, zips it
// as packs/<id>-<version>.zip and lists it with each file's hash. previews
// is the folder holding previews/<id>/<name>.png, which are listed when
// they exist; "" lists none.
func BuildIndex(root, previews string, schema *jsonschema.Schema, engine Checker, now time.Time) (*Build, error) {
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	b := &Build{Index: Index{Format: IndexFormat, Generated: now.UTC().Format(time.RFC3339)}, Zips: map[string][]byte{}}
	var bad []string
	for _, d := range ents {
		if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, d.Name())
		if _, err := os.Stat(filepath.Join(dir, "skin.json")); err != nil {
			continue
		}
		m, fs := Check(dir, "", schema, engine)
		if len(fs) > 0 {
			bad = append(bad, fmt.Sprintf("%s:\n%v", d.Name(), fs))
			continue
		}
		zb, files, err := zipPack(dir)
		if err != nil {
			return nil, err
		}
		name := "packs/" + m.ID + "-" + m.Version + ".zip"
		b.Zips[name] = zb
		e := Entry{
			ID: m.ID, Version: m.Version, MinApp: m.MinApp, Author: m.Author, License: m.License,
			Names: m.Names, Notes: m.Notes, Tags: m.Tags, Accent: m.Accent,
			Light: len(m.Light) > 0 && string(m.Light) != "null", Dark: len(m.Dark) > 0 && string(m.Dark) != "null",
			Zip: name, ZipSHA: sha(zb), ZipSize: int64(len(zb)), Files: files,
		}
		if previews != "" {
			for _, p := range append(ThumbNames(), PreviewNames...) {
				rel := "previews/" + m.ID + "/" + p + ".png"
				if _, err := os.Stat(filepath.Join(previews, filepath.FromSlash(rel))); err == nil {
					if e.Previews == nil {
						e.Previews = map[string]string{}
					}
					e.Previews[p] = rel
				}
			}
		}
		b.Index.Packs = append(b.Index.Packs, e)
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("packs that don't pass the checks:\n%s", strings.Join(bad, "\n"))
	}
	sort.Slice(b.Index.Packs, func(i, j int) bool { return b.Index.Packs[i].ID < b.Index.Packs[j].ID })
	b.JSON, err = json.MarshalIndent(b.Index, "", "  ")
	if err != nil {
		return nil, err
	}
	b.JSON = append(b.JSON, '\n')
	return b, nil
}

// zipPack zips the files of the pack in dir, in name order, and answers
// each one's hash. Hidden files are left out, as Check leaves them.
func zipPack(dir string) ([]byte, map[string]string, error) {
	var names []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") && p != dir {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(dir, p)
			names = append(names, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(names)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{}
	for _, n := range names {
		body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n)))
		if err != nil {
			return nil, nil, err
		}
		h := &zip.FileHeader{Name: n, Method: zip.Deflate, Modified: zipTime}
		if ext := path.Ext(n); ext == ".png" || ext == ".webp" {
			h.Method = zip.Store // already compressed
		}
		h.SetMode(0o644)
		w, err := zw.CreateHeader(h)
		if err != nil {
			return nil, nil, err
		}
		w.Write(body)
		files[n] = sha(body)
	}
	if err := zw.Close(); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), files, nil
}

// Write puts the build under out: index.json, index.json.sig when sig is
// not empty, and the zips.
func (b *Build) Write(out, sig string) error {
	write := func(rel string, body []byte) error {
		p := filepath.Join(out, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		return os.WriteFile(p, body, 0o644)
	}
	for name, z := range b.Zips {
		if err := write(name, z); err != nil {
			return err
		}
	}
	if sig != "" {
		if err := write("index.json.sig", []byte(sig+"\n")); err != nil {
			return err
		}
	}
	return write("index.json", b.JSON)
}
