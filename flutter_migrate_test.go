package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/oboo/moho/internal/settings"
)

// flutterPhone lays out a package folder as the Flutter app left it.
func flutterPhone(t *testing.T) (app, old, data string) {
	t.Helper()
	app = t.TempDir()
	old = filepath.Join(app, "files", "core")
	data = filepath.Join(app, "files", "bowel")
	write := func(rel, text string) {
		p := filepath.Join(app, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("files/core/settings.json", `{"language":"ja","mode":"global","rules":[{"kind":"domain","value":"new.example","route":"proxy"}]}`)
	write("files/core/user-rules.json", `[{"kind":"domain","value":"old.example","route":"direct"}]`)
	write("files/core/providers/p1.json", `{"name":"mine"}`)
	write("files/core/rulesets/r1.json", `{}`)
	write("files/core/stats.json", `{"days":[]}`)
	write("files/core/locations.json", `{}`)
	write("files/core/cache.db", "chosen nodes")
	write("files/core/GeoSite.dat", "site")
	write("files/core/config.yaml", "the bridge's own")
	write("files/core/webdav.json", `{"url":"https://dav.example"}`)
	write("files/core/tailscale/tailscaled.state", "node")
	write("shared_prefs/bowel.xml", `<?xml version='1.0' encoding='utf-8' standalone='yes' ?>
<map>
    <string name="skin">xmas</string>
    <string name="accent">#DDFB4C</string>
    <string name="skinStill">1</string>
    <string name="vpnExcluded">com.bank.app, com.game.app</string>
    <string name="hideFromRecents">1</string>
    <string name="restoreOnBoot">0</string>
    <string name="setupDone">1</string>
</map>`)
	write("no_backup/vpn.wanted", "1")
	return app, old, data
}

func TestMoveFlutterData(t *testing.T) {
	app, old, data := flutterPhone(t)
	moved, err := moveFlutterData(old, data, app)
	if err != nil || !moved {
		t.Fatalf("moved %v, %v", moved, err)
	}
	for _, rel := range []string{"settings.json", "providers/p1.json", "rulesets/r1.json", "stats.json", "locations.json", "core/cache.db", "core/GeoSite.dat", "webdav.json", "core/tailscale/tailscaled.state"} {
		if !exists(filepath.Join(data, rel)) {
			t.Errorf("%s did not move", rel)
		}
	}
	if exists(filepath.Join(data, "config.yaml")) || exists(old) {
		t.Error("the bridge's own files should go, not move")
	}
	st, err := settings.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	s := st.Get()
	if s.Language != "ja" || s.Mode != "global" {
		t.Errorf("settings not kept: language %q, mode %q", s.Language, s.Mode)
	}
	if len(s.Rules) != 2 || s.Rules[0].Value != "old.example" || s.Rules[1].Value != "new.example" {
		t.Errorf("rules = %+v, want the old list's first", s.Rules)
	}
	if s.Skin != "xmas" || s.Accent != "#DDFB4C" || !s.SkinStill {
		t.Errorf("look not kept: skin %q, accent %q, still %v", s.Skin, s.Accent, s.SkinStill)
	}
	if len(s.VPNExcluded) != 2 || s.VPNExcluded[1] != "com.game.app" || !s.HideFromRecents || !s.NoBootStart {
		t.Errorf("Android choices not kept: %v, hide %v, no boot %v", s.VPNExcluded, s.HideFromRecents, s.NoBootStart)
	}
	if !s.Tun || s.Paused {
		t.Errorf("the VPN was on: tun %v, paused %v", s.Tun, s.Paused)
	}

	// Once moved, a second run leaves everything be.
	if moved, err := moveFlutterData(old, data, app); moved || err != nil {
		t.Errorf("second run: moved %v, %v", moved, err)
	}
}

// A phone where no setting was ever changed has no settings.json: its
// providers move all the same.
func TestMoveFlutterDataNoSettings(t *testing.T) {
	app, old, data := flutterPhone(t)
	if err := os.Remove(filepath.Join(old, "settings.json")); err != nil {
		t.Fatal(err)
	}
	moved, err := moveFlutterData(old, data, app)
	if err != nil || !moved {
		t.Fatalf("moved %v, %v", moved, err)
	}
	if !exists(filepath.Join(data, "providers", "p1.json")) || !exists(filepath.Join(data, "settings.json")) {
		t.Error("providers and settings should be there")
	}
	st, err := settings.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	if s := st.Get(); s.Skin != "xmas" || !s.Tun {
		t.Errorf("the app's choices: skin %q, tun %v", s.Skin, s.Tun)
	}
}

func TestMoveFlutterDataKeepsOwn(t *testing.T) {
	app, old, data := flutterPhone(t)
	// This app's own settings: it ran before, so nothing moves.
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "settings.json"), []byte(`{"language":"en"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if moved, err := moveFlutterData(old, data, app); moved || err != nil {
		t.Fatalf("moved %v, %v", moved, err)
	}
	if !exists(filepath.Join(old, "settings.json")) {
		t.Error("the Flutter app's data should stay")
	}
}

func TestMoveFlutterDataNothing(t *testing.T) {
	app := t.TempDir()
	data := filepath.Join(app, "files", "bowel")
	if moved, err := moveFlutterData(filepath.Join(app, "files", "core"), data, app); moved || err != nil {
		t.Fatalf("moved %v, %v", moved, err)
	}
	if exists(data) {
		t.Error("a fresh install should make nothing")
	}
}

// A run cut short after the providers moved, on a phone with no
// settings.json, leaves only the folder to tell by: the next run goes on,
// and the app's own choices still arrive.
func TestMoveFlutterDataGoesOn(t *testing.T) {
	app, old, data := flutterPhone(t)
	for _, name := range []string{"settings.json", "providers", "rulesets", "stats.json"} {
		_ = os.RemoveAll(filepath.Join(old, name)) // moved, or never there
	}
	moved, err := moveFlutterData(old, data, app)
	if err != nil || !moved {
		t.Fatalf("moved %v, %v", moved, err)
	}
	st, err := settings.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	if s := st.Get(); s.Skin != "xmas" || !s.Tun {
		t.Errorf("the app's choices: skin %q, tun %v", s.Skin, s.Tun)
	}
	if exists(old) {
		t.Error("the old folder should be gone")
	}
}

// What this app made first stands in the way of the Flutter app's: that
// stays in the old folder, which is then not deleted.
func TestMoveFlutterDataLeavesWhatStayed(t *testing.T) {
	app, old, data := flutterPhone(t)
	if err := os.MkdirAll(filepath.Join(data, "providers"), 0o700); err != nil {
		t.Fatal(err)
	}
	if moved, err := moveFlutterData(old, data, app); err != nil || !moved {
		t.Fatalf("moved %v, %v", moved, err)
	}
	if !exists(filepath.Join(old, "providers", "p1.json")) {
		t.Error("the providers that could not move were deleted")
	}
}

// The Flutter app kept no color with a skin whose own it drew; here the
// settings hold the color. A list of apps is not added twice.
func TestFlutterPrefsSkinColor(t *testing.T) {
	var other *skin
	for _, k := range allSkins() {
		if k.accent != settings.Defaults.Accent {
			other = k
			break
		}
	}
	if other == nil {
		t.Skip("every skin has the default color")
	}
	s := settings.Defaults.Clone()
	p := flutterPrefs{values: map[string]string{"skin": other.id, "accent": "", "vpnExcluded": "a.b,c.d"}}
	p.apply(&s)
	p.apply(&s)
	if s.Accent != other.accent {
		t.Errorf("accent %q, want the skin's %q", s.Accent, other.accent)
	}
	if len(s.VPNExcluded) != 2 {
		t.Errorf("apps added twice: %v", s.VPNExcluded)
	}
	// A color of the user's own stays.
	s = settings.Defaults.Clone()
	flutterPrefs{values: map[string]string{"skin": other.id, "accent": "#123456"}}.apply(&s)
	if s.Accent != "#123456" {
		t.Errorf("accent %q, want the user's", s.Accent)
	}
}

func TestMoveFlutterSkins(t *testing.T) {
	root := t.TempDir()
	old, dir := filepath.Join(root, "skins"), filepath.Join(root, "bowel", "skins")
	for _, f := range []string{"old/neon/skin.json", "old/both/skin.json", "new/both/skin.json"} {
		at := filepath.Join(map[string]string{"old": old, "new": dir}[filepath.Dir(filepath.Dir(f))], filepath.Base(filepath.Dir(f)), "skin.json")
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(filepath.Dir(filepath.Dir(f))), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := moveFlutterSkins(old, dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "neon", "skin.json")); string(b) != "old" {
		t.Errorf("the Flutter app's pack did not move: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "both", "skin.json")); string(b) != "new" {
		t.Errorf("this app's own pack was replaced: %q", b)
	}
	if !exists(filepath.Join(old, "both")) {
		t.Error("the pack that stayed behind was deleted")
	}
	// Nothing there: nothing made.
	if err := moveFlutterSkins(filepath.Join(root, "none"), filepath.Join(root, "made")); err != nil || exists(filepath.Join(root, "made")) {
		t.Errorf("no packs: err %v, folder made %v", err, exists(filepath.Join(root, "made")))
	}
}
