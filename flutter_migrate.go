package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/geodata"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// On Android this app replaces the Flutter one as an update: the same
// package, so the same private folder, where the Flutter app kept everything
// in files/core (its Go bridge's folder, mobile/bridge) and a few choices of
// its own in shared_prefs/bowel.xml and no_backup. This app keeps its data in
// files/bowel (mygo's PathUserData, with HOME at files), and its core's in
// files/bowel/core. The first run moves the one into the other.
//
// The bridge and this app keep their data with the same packages (settings,
// provider, ruleset, monitor, locate, asn), so the files move as they are.

// flutterData is, by where they go, what the Flutter app's files/core holds
// that this app reads.
var flutterData = map[string][]string{
	".": {"providers", "rulesets", "stats.json", "locations.json", "ASN.mmdb", webdavFile},
	// The core's: the nodes chosen, the rule data, the state of its own
	// Tailscale node (core.TsnetStateDir).
	"core": {"cache.db", geodata.SiteFile, geodata.IPFile, core.TsnetStateDir},
}

// flutterOldRules is the bridge's list of rules from before they were in the
// settings, which it moves into them when it starts (mobile/bridge/options.go).
const flutterOldRules = "user-rules.json"

// migrateFlutter brings the Flutter app's data to data, the first time this
// app runs on a phone that had it.
func migrateFlutter(data string) {
	if onIOS {
		migrateFlutterIOS(data)
		return
	}
	if !onAndroid {
		return
	}
	files := filepath.Dir(data) // HOME, which mygo sets to Context.filesDir
	moved, err := moveFlutterData(filepath.Join(files, "core"), data, filepath.Dir(files))
	switch {
	case err != nil:
		log.Println("android: moving the Flutter app's data:", err)
	case moved:
		log.Println("android: moved the Flutter app's data to", data)
	}
	if err := moveFlutterSkins(filepath.Join(files, "skins"), filepath.Join(data, "skins")); err != nil {
		log.Println("android: moving the Flutter app's skins:", err)
	}
}

// On iOS this app replaced the Flutter one as an update too, while its ID was
// com.oboo.bowel (com.willingforce.bowel is a new app to iOS, with nothing to
// bring over): the same bundle and App Group, whose folder was the Flutter
// app's bridge's and is this app's data folder (app_ios.go), so the settings,
// statistics and places are read where they are, and storeDir moves the
// providers and rule sets. Three things are not where this app looks:
//   - the core's own files. The Flutter app's tunnel had its core's home at
//     the group's root; this app's has it in core/, as everywhere.
//   - the choices the Flutter app kept in UserDefaults (bowel.prefs: the
//     look, 断线后自动接管), which are the settings' here.
//   - the gallery's skins, in the app's own Application Support, not the
//     group's.

// flutterIOS is what only iOS's own code knows of the Flutter app's
// (app_ios.go sets it): the app's own Application Support, and its
// UserDefaults' bowel.prefs, read and then forgotten.
var flutterIOS struct {
	appSupport string
	prefs      func() map[string]string
	forget     func()
}

// flutterStale is what the Flutter app's bridge and tunnel left at the
// group's root for a core that no longer runs there: its config, its
// controller's socket and the tunnel's descriptor.
var flutterStale = []string{"config.yaml", "c.sock", "tun.fd"}

// migrateFlutterIOS is migrateFlutter on iOS. The choices are forgotten
// only once the settings have them: a run cut short takes them again.
func migrateFlutterIOS(data string) {
	var prefs map[string]string
	if flutterIOS.prefs != nil {
		prefs = flutterIOS.prefs()
	}
	took, err := moveFlutterIOS(data, flutterIOS.appSupport, prefs)
	if err != nil {
		log.Println("ios: moving the Flutter app's data:", err)
	}
	if took {
		log.Println("ios: took the Flutter app's choices into the settings")
		if flutterIOS.forget != nil {
			flutterIOS.forget()
		}
	}
}

// moveFlutterIOS brings to data, the App Group's folder, what the Flutter
// app kept elsewhere on an iPhone: the core's files from data's root into
// data/core, the gallery's skins from appSupport, and prefs into the
// settings, which it reports having taken. What this app has already
// stays this app's. With nothing of the Flutter app's there, it does
// nothing, each time it runs.
func moveFlutterIOS(data, appSupport string, prefs map[string]string) (bool, error) {
	var errs []error
	coreDir := filepath.Join(data, "core")
	for _, name := range flutterData["core"] {
		from, dst := filepath.Join(data, name), filepath.Join(coreDir, name)
		if _, err := os.Lstat(from); err != nil {
			continue
		}
		if _, err := os.Lstat(dst); err == nil {
			continue // this app's own, made before
		}
		if err := os.MkdirAll(coreDir, 0o700); err != nil {
			return false, err
		}
		if err := os.Rename(from, dst); err != nil {
			errs = append(errs, err)
		}
	}
	for _, name := range flutterStale {
		_ = os.Remove(filepath.Join(data, name))
	}
	if appSupport != "" {
		if err := moveFlutterSkins(filepath.Join(appSupport, "skins"), filepath.Join(data, "skins")); err != nil {
			errs = append(errs, err)
		}
	}
	if len(prefs) == 0 {
		return false, errors.Join(errs...)
	}
	st, err := settings.Open(data)
	if err != nil {
		return false, errors.Join(append(errs, err)...)
	}
	if _, err := st.Update(func(s *settings.Settings) { flutterPrefs{values: prefs}.applyLook(s) }); err != nil {
		return false, errors.Join(append(errs, err)...)
	}
	return true, errors.Join(errs...)
}

// moveFlutterSkins moves the packs the Flutter app's gallery unpacked into
// old (files/skins, its MainActivity's skinsDir) to dir, this app's store
// (newSkinStore). Both keep them through internal/skingallery, a folder for
// each pack, so they move as they are. A pack this app has already stays
// this app's. It goes by old alone, whatever the settings say: a phone that
// moved its data with a build from before this still has its packs there.
func moveFlutterSkins(old, dir string) error {
	ents, err := os.ReadDir(old)
	if err != nil {
		return nil // no gallery packs
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	var errs []error
	for _, e := range ents {
		dst := filepath.Join(dir, e.Name())
		if _, err := os.Lstat(dst); err == nil || !e.IsDir() {
			continue
		}
		if err := os.Rename(filepath.Join(old, e.Name()), dst); err != nil {
			errs = append(errs, err)
		}
	}
	_ = os.Remove(old) // once it is empty
	return errors.Join(errs...)
}

// moveFlutterData moves what old, the Flutter app's files/core, holds into
// data, with the choices the Flutter app kept in appDir (the package's
// folder: shared_prefs, no_backup) put into the settings. It does nothing
// when data has settings already, or there is no old: this app never makes
// files/core, and a finished move removes it, so the folder alone says there
// is something to move. (Its settings.json does not: the bridge writes it
// only once a setting changes, and a run cut short after the providers moved
// leaves nothing else to tell by.) settings.json moves last: a run cut short
// goes on where it stopped the next time, and what was moved before stays.
func moveFlutterData(old, data, appDir string) (bool, error) {
	if exists(filepath.Join(data, "settings.json")) || !exists(old) {
		return false, nil
	}
	var errs []error
	kept := false // something of the Flutter app's stayed behind, in the way of this app's own
	for to, names := range flutterData {
		dir := filepath.Join(data, to)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return false, err
		}
		for _, name := range names {
			from, dst := filepath.Join(old, name), filepath.Join(dir, name)
			if _, err := os.Lstat(from); err != nil {
				continue
			}
			if _, err := os.Lstat(dst); err == nil {
				kept = true
				continue // this app's own, made before
			}
			if err := os.Rename(from, dst); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return false, err // settings.json stays, so the next run tries again
	}

	st, err := settings.Open(old) // the defaults when there is no file
	if err != nil {
		return false, err
	}
	rules := readFlutterRules(filepath.Join(old, flutterOldRules))
	prefs := readFlutterPrefs(appDir)
	if _, err := st.Update(func(s *settings.Settings) {
		s.Rules = append(rules, s.Rules...)
		prefs.apply(s)
	}); err != nil {
		return false, err
	}
	// The rules are in the settings now: a run cut short here must not add
	// them a second time.
	_ = os.Remove(filepath.Join(old, flutterOldRules))
	if err := os.Rename(filepath.Join(old, "settings.json"), filepath.Join(data, "settings.json")); err != nil {
		return false, err
	}
	// What is left is the bridge's own: the core's config it wrote, its
	// rule-set caches and logs. This app writes its own. What could not move
	// stays where it is, for a person to find, and is not deleted.
	if !kept {
		_ = os.RemoveAll(old)
	}
	return true, nil
}

// readFlutterRules is the rules of the bridge's old list, if it is still there.
func readFlutterRules(path string) []routes.UserRule {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var rules []routes.UserRule
	if json.Unmarshal(b, &rules) != nil {
		return nil
	}
	return rules
}
