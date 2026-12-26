package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skingallery"
	"github.com/oboo/moho/internal/skinpack"
)

// downloadFormerSkins has every skin that was built in once here in the
// tests, as on a computer that downloaded them all: most of what the
// interface draws is tried in several of them.
func downloadFormerSkins() {
	for _, id := range formerSkins {
		if _, err := skinpack.Register(filepath.Join("skins", id)); err != nil {
			panic(err)
		}
	}
	skinsMade.remake()
}

// freshSkins is this computer as a new one, with the default skin alone,
// until the test is over.
func freshSkins(t *testing.T) {
	t.Helper()
	old := skinStoreP
	clear := func() {
		for _, id := range skinpack.IDs() {
			skinpack.Unregister(id)
		}
		skinsMade.remake()
	}
	clear()
	skinStoreOnce, skinStoreP = sync.Once{}, nil
	t.Cleanup(func() {
		clear()
		downloadFormerSkins()
		skinStoreOnce, skinStoreP = sync.Once{}, old
	})
}

// startAgain is the next start: the packs are read from the disk again.
func startAgain(a *App) {
	for _, id := range skinpack.IDs() {
		skinpack.Unregister(id)
	}
	skinsMade.remake()
	skinStoreOnce, skinStoreP = sync.Once{}, nil
	a.loadSkins()
}

// noNetwork fails every request, and says that one was made.
type noNetwork struct{ t *testing.T }

func (n noNetwork) RoundTrip(r *http.Request) (*http.Response, error) {
	n.t.Errorf("asked the network for %s", r.URL)
	return nil, io.ErrUnexpectedEOF
}

// TestOneSkinBuiltIn: a new install has the default skin and no other.
func TestOneSkinBuiltIn(t *testing.T) {
	freshSkins(t)
	if ids := settings.SkinIDs(); !slices.Equal(ids, []string{"paper"}) || !slices.Equal(ids, settings.BuiltinSkins) {
		t.Fatalf("a new install has %v; the settings' built-in ones are %v", ids, settings.BuiltinSkins)
	}
}

// TestUpdateKeepsSkin: whoever wears a skin that was built in before the
// update still wears it after, with their own theme color, without a
// network; it is a downloaded skin from then on, and deleted it stays so.
func TestUpdateKeepsSkin(t *testing.T) {
	if len(formerSkins) != 16 {
		t.Fatalf("%d skins were built in besides the default, 16 were", len(formerSkins))
	}
	for _, id := range formerSkins {
		t.Run(id, func(t *testing.T) {
			freshSkins(t)
			a, _, _ := cliApp(t)
			a.http = &http.Client{Transport: noNetwork{t}}
			if _, err := a.settings.Update(func(s *settings.Settings) { s.Skin, s.Accent = id, "#123456" }); err != nil {
				t.Fatal(err)
			}
			a.loadSkins()
			if s := a.settings.Get(); s.Skin != id || s.Accent != "#123456" || skinByID(id).id != id {
				t.Fatalf("after the update: %s %s, drawn as %s", s.Skin, s.Accent, skinByID(id).id)
			}
			if err := a.updateSettings(func(s *settings.Settings) { s.LargeText = true }); err != nil {
				t.Fatalf("another setting can't be saved: %v", err)
			}
			// The same files as the gallery's, so no update is offered.
			want, _ := os.ReadFile(filepath.Join("skins", id, "skin.json"))
			got, err := os.ReadFile(filepath.Join(a.dataDir, "skins", id, "skin.json"))
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("not the gallery's own files: %v", err)
			}
			startAgain(a)
			if got := a.settings.Get().Skin; got != id {
				t.Fatalf("after the next start: %s", got)
			}

			a.settings.Update(func(s *settings.Settings) { skinPick(s, "paper") })
			if err := skinStoreFor(a).Remove(id); err != nil {
				t.Fatal(err)
			}
			a.forgetSkin(id)
			startAgain(a)
			if a.settings.Get().Skin != "paper" || skinpack.Get(id) != nil {
				t.Errorf("deleted, it came back: wearing %s, %v", a.settings.Get().Skin, skinpack.IDs())
			}
		})
	}
}

// The tests below change between skins that are light and dark both: another
// appearance waits for the app's main loop, which a test has none of.

// TestUpdateKeepsWayBack: the skin to go back to comes over as well.
func TestUpdateKeepsWayBack(t *testing.T) {
	freshSkins(t)
	a, _, run := cliApp(t)
	a.settings.Update(func(s *settings.Settings) { s.Skin = "celadon" })
	b, _ := json.Marshal(lookBefore{Skin: "sakura", Accent: "#123456", To: "celadon"})
	os.MkdirAll(filepath.Join(a.dataDir, mySkinsDir), 0o755)
	if err := os.WriteFile(a.lookBeforePath(), b, 0o644); err != nil {
		t.Fatal(err)
	}
	a.loadSkins()
	if code, _, errOut := run("", "skin", "back"); code != 0 || a.settings.Get().Skin != "sakura" {
		t.Fatalf("back: %d %s, wearing %s", code, errOut, a.settings.Get().Skin)
	}
}

// TestFormerSkinByName: the command line and the settings take a former
// built-in by its id as they did, and the page of skins doesn't list it
// before that.
func TestFormerSkinByName(t *testing.T) {
	freshSkins(t)
	a, _, run := cliApp(t)
	a.loadSkins()
	if code, out, errOut := run("", "skin", "list"); code != 0 || strings.Contains(out, "sakura") {
		t.Fatalf("list: %d %s %s", code, out, errOut)
	}
	if code, _, errOut := run("", "skin", "use", "sakura"); code != 0 || a.settings.Get().Skin != "sakura" {
		t.Fatalf("use: %d %s, wearing %s", code, errOut, a.settings.Get().Skin)
	}
	if err := a.updateSettings(func(s *settings.Settings) { skinPick(s, "celadon") }); err != nil || a.settings.Get().Skin != "celadon" {
		t.Fatalf("set: %v, wearing %s", err, a.settings.Get().Skin)
	}
	if err := a.updateSettings(func(s *settings.Settings) { s.Skin = "nope" }); err == nil {
		t.Error("a skin there never was is taken")
	}
}

// TestImportSkin: a configuration in a skin that isn't here is imported
// all the same. One that was built in once is put on at once; the
// gallery's comes from there; and while neither is had, the skin worn here
// stays.
func TestImportSkin(t *testing.T) {
	freshSkins(t)
	mygo.App.SetName("Bowel")
	i18n.Set("zh")
	export := func(skin string) string {
		a, _, _ := cliApp(t)
		a.settings.Update(func(s *settings.Settings) { s.Skin, s.Accent, s.Borders = skin, "#123456", "twisted" })
		path := filepath.Join(t.TempDir(), "c.bowel")
		if err := a.exportConfig(path, ""); err != nil {
			t.Fatal(err)
		}
		return path
	}
	celadon, night := export("celadon"), export("sakura-night")

	g := newTestGallery(t, []testPack{{id: "sakura-night", version: "1.2.0", minApp: "0.4.0", accent: "#E85D8E",
		names: map[string]any{"zh": "夜樱", "en": "Night Sakura"}, notes: map[string]any{"zh": "x", "en": "x"}, tags: []any{"seasonal"}}})
	a, _, _ := cliApp(t)
	a.loadSkins()
	st := skinStoreFor(a)
	st.PublicKey, st.AppVersion = g.pub, "0.5.0"

	if err := a.importConfig(celadon, ""); err != nil {
		t.Fatal(err)
	}
	if s := a.settings.Get(); s.Skin != "celadon" || s.Accent != "#123456" || s.Borders != "twisted" {
		t.Fatalf("imported %s %s %s", s.Skin, s.Accent, s.Borders)
	}

	// The gallery can't be reached: the rest is imported.
	st.IndexURL = "http://127.0.0.1:1/index.json"
	a.settings.Update(func(s *settings.Settings) { s.Borders = "straight" })
	if err := a.importConfig(night, ""); err != nil {
		t.Fatal(err)
	}
	if s := a.settings.Get(); s.Skin != "celadon" || s.Borders != "twisted" {
		t.Fatalf("imported %s %s", s.Skin, s.Borders)
	}
	if err := a.fetchSkin(context.Background(), "sakura-night", "#654321"); err == nil || a.settings.Get().Skin != "celadon" {
		t.Fatalf("no gallery: %v, wearing %s", err, a.settings.Get().Skin)
	}
	st.IndexURL = g.srv.URL + "/skins/index.json"
	if err := a.importConfig(night, ""); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); a.settings.Get().Skin != "sakura-night"; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the gallery's skin never came: wearing %s, here %v", a.settings.Get().Skin, skinpack.IDs())
		}
	}
	if s := a.settings.Get(); s.Accent != "#123456" {
		t.Errorf("its theme color: %s", s.Accent)
	}
}

// TestSkinStoreClient: the gallery is reached as the app's other downloads
// are, by the system's proxy, and no download waits for ever.
func TestSkinStoreClient(t *testing.T) {
	freshSkins(t)
	a, _, _ := cliApp(t)
	tr := noNetwork{t}
	a.http = &http.Client{Transport: tr}
	if c := skinStoreFor(a).Client; c == nil || c.Transport != http.RoundTripper(tr) || c.Timeout == 0 {
		t.Errorf("the gallery's client: %+v", c)
	}
}

// TestSkinsNotOnIOS: what is named after others' brands is not offered in
// the App Store's Bowel, and each name is a pack of the repository's.
func TestSkinsNotOnIOS(t *testing.T) {
	for _, id := range skinsNotOnIOS {
		if !exists(filepath.Join("skins", id, "skin.json")) || !skingallery.ValidID(id) {
			t.Errorf("no pack %s", id)
		}
		if !skinOffered(id) {
			t.Errorf("%s is not offered on a computer", id)
		}
	}
	asIOS(t)
	for _, id := range skinsNotOnIOS {
		if skinOffered(id) {
			t.Errorf("%s is offered on iOS", id)
		}
	}
	if !skinOffered("neon") {
		t.Error("neon is not offered on iOS")
	}
}
