package main

// bowel://skin/<id>: the website's 在 Bowel 中打开 (site/skins/gallery.js).
// It opens the skin gallery on that skin; nothing downloads until the user
// presses 下载, since any web page can open such a link.

import (
	"net/url"
	"strings"

	"github.com/oboo/moho/internal/provider"
)

// skinLinkID reads a bowel://skin/<id> link (or bowel:skin/<id>). ok says
// whether it is a skin link at all; id may still be one the gallery can't
// have, which the gallery then says.
func skinLinkID(raw string) (id string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, provider.LinkScheme) {
		return "", false
	}
	path := u.Host + u.Path
	if u.Host == "" {
		path = strings.TrimPrefix(u.Opaque, "//") + u.Path
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if !strings.EqualFold(parts[0], "skin") {
		return "", false
	}
	if len(parts) == 2 {
		id = strings.ToLower(parts[1])
	}
	return id, true
}

// openSkinLink shows 设置 > 外观 with the gallery on skin id, its card the
// first and in view (or on every skin, for a link with none). On the main
// thread.
func (u *UI) openSkinLink(id string) {
	g := &skinGal
	g.shown = ""
	g.update(func(s *skinGalleryState) { s.focus, s.tab = id, skinTabGallery })
	u.set.query.Set("")
	u.set.lit = nil
	u.set.section.Set("look")
	u.openSettings()
}
