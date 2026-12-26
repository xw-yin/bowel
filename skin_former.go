package main

// The skins that were built in up to 0.5.11 and are in the gallery now. An
// update must not take off the one a user wears, with or without a network,
// so the app still carries them, offered nowhere: the one that is wanted,
// by the settings, an imported configuration or `bowel skin use`, goes
// among the downloaded skins as if it had come from the gallery, and is
// used, updated and deleted as those are.

import (
	"encoding/json"
	"io/fs"
	"log"
	"slices"

	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skingallery"
	"github.com/oboo/moho/internal/skinpack"
)

// formerSkin is the files of the pack id, one that was built in once; nil
// for any other.
func formerSkin(id string) fs.FS {
	if !slices.Contains(formerSkins, id) {
		return nil
	}
	sub, err := fs.Sub(formerFS, "skins/"+id)
	if err != nil {
		return nil
	}
	return sub
}

// formerAccent is the theme color of the pack id that was built in once, ""
// for any other.
func formerAccent(id string) string {
	files := formerSkin(id)
	if files == nil {
		return ""
	}
	b, err := fs.ReadFile(files, "skin.json")
	var m skingallery.Meta
	if err != nil || json.Unmarshal(b, &m) != nil {
		return ""
	}
	return m.Accent
}

// haveSkin says whether the skin id can be worn, having put it among the
// downloaded ones first when it was built in once.
func (a *App) haveSkin(id string) bool {
	if slices.Contains(skinpack.IDs(), id) {
		return true
	}
	files, st := formerSkin(id), skinStoreFor(a)
	if files == nil || st == nil {
		return false
	}
	if err := st.Adopt(files, id); err != nil {
		log.Printf("skins: %s: %v", id, err)
		return false
	}
	// The settings are asked about it now, and the interface makes its list
	// of skins again a moment later (skinsChanged).
	settings.SetSkins(skinIDs())
	return true
}
