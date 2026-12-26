package main

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/oboo/moho/internal/settings"
)

// flutterPrefs is what the Flutter app kept outside files/core: its
// SharedPreferences "bowel" (shared_prefs/bowel.xml, every value a string,
// set from Dart over the shell channel or by its Kotlin), and whether the
// user wanted the VPN on (no_backup/vpn.wanted, kept through kills and
// updates so the VPN came back).
type flutterPrefs struct {
	values map[string]string
	wanted bool
}

// applyLook puts into s the choices the Flutter app kept on both systems:
// the look, and iOS's 断线后自动接管. It is all of apply on iOS, whose
// UserDefaults held no more that this app has a setting for.
func (p flutterPrefs) applyLook(s *settings.Settings) {
	str := func(key string, to *string) {
		if v := p.values[key]; v != "" {
			*to = v
		}
	}
	str("skin", &s.Skin)
	str("appearance", &s.Appearance)
	str("accent", &s.Accent)
	// No color of the user's own there meant the skin's (the Flutter app's
	// setSkin stored ""); here the settings hold the color itself (skinPick).
	if sk := skinByID(s.Skin); p.values["accent"] == "" && p.values["skin"] != "" && sk.id == s.Skin {
		s.Accent = sk.accent
	} else if c := formerAccent(p.values["skin"]); p.values["accent"] == "" && c != "" {
		s.Accent = c // loadSkins brings the skin itself
	}
	str("borders", &s.Borders)
	if v, ok := p.values["skinStill"]; ok {
		s.SkinStill = v == "1"
	}
	if v, ok := p.values["vpnOnDemand"]; ok {
		s.VPNOnDemand = v == "1"
	}
}

func readFlutterPrefs(appDir string) flutterPrefs {
	p := flutterPrefs{values: map[string]string{}}
	if b, err := os.ReadFile(filepath.Join(appDir, "shared_prefs", "bowel.xml")); err == nil {
		var m struct {
			Strings []struct {
				Name  string `xml:"name,attr"`
				Value string `xml:",chardata"`
			} `xml:"string"`
		}
		if xml.Unmarshal(b, &m) == nil {
			for _, s := range m.Strings {
				p.values[s.Name] = s.Value
			}
		}
	}
	p.wanted = exists(filepath.Join(appDir, "no_backup", "vpn.wanted"))
	return p
}

// apply puts the Flutter app's choices into s. The look was the app's own
// there and is the settings' here; the setup's being done is not kept, as
// this app shows it while there is no provider.
func (p flutterPrefs) apply(s *settings.Settings) {
	p.applyLook(s)
	if v := p.values["vpnExcluded"]; v != "" {
		for _, pkg := range strings.Split(v, ",") {
			// Not twice, when a run cut short after the settings were written starts over.
			if pkg = strings.TrimSpace(pkg); pkg != "" && !slices.Contains(s.VPNExcluded, pkg) {
				s.VPNExcluded = append(s.VPNExcluded, pkg)
			}
		}
	}
	s.HideFromRecents = p.values["hideFromRecents"] == "1"
	s.NoBootStart = p.values["restoreOnBoot"] == "0"
	if p.wanted {
		// The VPN was on when the update stopped it: on here is TUN.
		s.Tun, s.Paused = true, false
	}
}
