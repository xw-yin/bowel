package main

// The skin gallery's side of the app (internal/skingallery): where the
// installed packs live, the key and index it trusts, and the skin engine
// it hands packs to. ui_skin_gallery.go draws it.

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skingallery"
	"github.com/oboo/moho/internal/skinpack"
	skinfiles "github.com/oboo/moho/skins"
)

// skinEngine is the engine the gallery hands packs to (internal/skinpack),
// and skinGalleryCheck the engine's own check, which the gallery runs on a
// pack before it installs it: every finding that isn't a warning refuses it.
var (
	skinEngine       skingallery.Registry = skinpackRegistry{}
	skinGalleryCheck skingallery.Checker  = func(dir string) (out []string) {
		p, err := skinpack.LoadDir(dir)
		if err != nil {
			return []string{err.Error()}
		}
		for _, f := range p.Check() {
			if !f.Warn {
				out = append(out, f.String())
			}
		}
		return out
	}
)

// skinpackRegistry hands installed packs to the engine, which draws them
// from then on and lists them in skinpack.All.
type skinpackRegistry struct{}

func (skinpackRegistry) Register(dir string) error { _, err := skinpack.Register(dir); return err }
func (skinpackRegistry) Unregister(id string)      { skinpack.Unregister(id) }

var (
	skinStoreOnce sync.Once
	skinStoreP    *skingallery.Store
)

// skinStoreFor is the app's store of packs, made the first time it is
// wanted; nil with no app (a test's UI sets skinStoreP itself).
func skinStoreFor(a *App) *skingallery.Store {
	if skinStoreP != nil || a == nil {
		return skinStoreP
	}
	skinStoreOnce.Do(func() {
		s := newSkinStore(a.dataDir, mygo.App.Version(), mygo.IsDev())
		if a.http != nil {
			// By the system's proxy, as the app's other downloads go.
			s.Client = &http.Client{Transport: a.http.Transport, Timeout: time.Minute}
		}
		skinStoreP = s
	})
	return skinStoreP
}

// newSkinStore is the store of packs under data, for an app of version.
// A development build (dev: mygo.IsDev, true for go build and mygo dev,
// whose bundle carries a version too) may be pointed at another gallery
// and key, to try a local one: BOWEL_SKIN_INDEX and BOWEL_SKIN_KEY. A
// build made with mygo build only trusts bowel.dev's, signed with the
// release key.
func newSkinStore(data, version string, dev bool) *skingallery.Store {
	s := &skingallery.Store{
		Dir:        filepath.Join(data, "skins"),
		Mine:       filepath.Join(data, mySkinsDir),
		AppVersion: version,
		Builtin:    builtinSkins,
		SchemaJSON: skinfiles.Schema,
		Engine:     skinGalleryCheck,
		Registry:   skinEngine,
		// A built-in pack updates from the gallery only to a newer version.
		BuiltinVersion: func(id string) string {
			if p := skinpack.Get(id); p != nil {
				return p.Version
			}
			return ""
		},
	}
	if dev {
		s.IndexURL = os.Getenv("BOWEL_SKIN_INDEX")
		if k, err := skingallery.ParseKey(os.Getenv("BOWEL_SKIN_KEY")); err == nil && len(k) == 32 {
			s.PublicKey = k
		}
	}
	// What was installed before this start is the engine's to draw.
	for _, p := range s.Installed() {
		if s.Registry != nil {
			s.Registry.Register(p.Dir)
		}
	}
	return s
}

// loadSkins makes the store as the app starts, which registers the packs on
// this computer: before that a skin in the settings that isn't built in is
// unknown, drawn as paper, and no other setting can be saved with it. One
// that was built in once is put among them (haveSkin), and so is the one it
// can be changed back to. One that is still unknown is gone (a folder that
// was only loaded, a pack deleted by hand), and paper is put on in its
// place.
func (a *App) loadSkins() {
	skinStoreFor(a)
	id := a.settings.Get().Skin
	if b, ok := a.readSkinBefore(); ok && b.To == id {
		a.haveSkin(b.Skin)
	}
	if id == "" || a.haveSkin(id) || os.Getenv("BOWEL_SKIN_DEV") != "" {
		return
	}
	log.Printf("skins: %s is not on this computer any more", id)
	if _, err := a.settings.Update(func(s *settings.Settings) { skinPick(s, skingallery.Fallback) }); err != nil {
		log.Println("skins:", err)
	}
}

// skinsNotOnIOS are packs named after others' works and brands. The App
// Store takes no app that offers them, so the gallery leaves them out there.
var skinsNotOnIOS = []string{"mrrobot", "machine", "samaritan", "gundam", "iron-man", "amap"}

// skinOffered says whether the gallery offers the pack id on this system.
func skinOffered(id string) bool { return !onIOS || !slices.Contains(skinsNotOnIOS, id) }

// fetchSkin downloads the pack id from the gallery and puts it on with the
// theme color accent: the skin of a configuration that was imported here
// before the pack was. It does nothing when another skin has been picked
// since.
func (a *App) fetchSkin(ctx context.Context, id, accent string) error {
	st, was := skinStoreFor(a), a.settings.Get().Skin
	if st == nil || !skinOffered(id) {
		return nil
	}
	idx, err := st.Fetch(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(idx.Packs, func(e skingallery.Entry) bool { return e.ID == id })
	if i < 0 {
		return fmt.Errorf("%s is not in the gallery", id)
	}
	if err := st.Install(ctx, idx.Packs[i]); err != nil {
		return err
	}
	a.skinsRedrawn()
	settings.SetSkins(skinIDs())
	if a.settings.Get().Skin != was {
		return nil
	}
	return a.updateSettings(func(s *settings.Settings) { s.Skin, s.Accent = id, accent })
}

// skinUsable says whether the app can draw the pack id now: built in, or
// installed and taken by the engine (skins.go knows it).
func skinUsable(id string) bool { return skinByID(id).id == id }
