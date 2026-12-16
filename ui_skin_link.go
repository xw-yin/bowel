package main

// bowel://skin/<id>: the website's 在 Bowel 中打开 (site/skins/gallery.js).
// It opens the skin gallery on that one skin; nothing downloads until the
// user presses 下载并使用, since any web page can open such a link.

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skingallery"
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

// openSkinLink shows 设置 > 外观 with the gallery open on skin id (or on
// every skin, for a link with none), reading the gallery if it hasn't been
// read. On the main thread.
func (u *UI) openSkinLink(id string) {
	g := &skinGal
	g.update(func(s *skinGalleryState) { s.focus = id })
	g.open.Set(true)
	u.set.query.Set("")
	u.set.lit = nil
	u.set.section.Set("look")
	if st := skinStoreFor(u.app); st != nil {
		if s := g.st.Peek(); !s.loading && (s.idx == nil || s.err != "") {
			u.fetchSkinIndex(st)
		}
	}
	u.openSettings()
}

// linkState is what skinLinkFocus's buttons show.
type linkState struct {
	busy, version string
	has, on       bool
}

// skinLinkFocus is the gallery as a link opened it on skin focus of idx:
// the one skin, with what can be done with it, and a way to the rest. The
// dialog's own loading and error lines come before it.
func (u *UI) skinLinkFocus(p *pal, st *skingallery.Store, idx *skingallery.Index, focus string) {
	g := &skinGal
	showAll := func() {
		btn(p, i18n.T("显示全部皮肤", "Show all skins")).Key("gallery-all").OnClick(func() {
			g.update(func(s *skinGalleryState) { s.focus = "" })
			if s := g.st.Peek(); s.idx == nil && !s.loading {
				u.fetchSkinIndex(st)
			}
		})
	}
	var e *skingallery.Entry
	if idx != nil && skingallery.ValidID(focus) {
		for i := range idx.Packs {
			if idx.Packs[i].ID == focus {
				e = &idx.Packs[i]
			}
		}
	}
	if e == nil {
		ui.Textf(i18n.T("皮肤库里没有「%s」这款皮肤。", "The gallery has no skin “%s”."), focus).Style(style.FontSize(textBody), style.TextColor(p.ink2), style.Padding(16, 0, 8, 0))
		ui.Row().Children(showAll)
		return
	}
	entry := *e
	ui.Text(i18n.T("一个链接要打开这款皮肤：", "A link opened this skin:")).Style(style.FontSize(textBody), style.TextColor(p.ink2), style.Margin(6, 0, 0, 0))
	ui.Row().Style(style.Gap(16), style.Align(style.Start)).Children(func() {
		u.galleryCard(p, st, entry, focus)
		ui.Column().Style(style.Gap(10), style.Grow(1), style.Padding(8, 0, 0, 0)).Children(func() {
			ui.DynamicOn(func() linkState {
				pk, has := g.installedPacks(st)[entry.ID]
				return linkState{busy: g.st.Get().busy[entry.ID], version: pk.Version, has: has, on: u.shownSettings().Skin == entry.ID}
			}, func(k linkState) {
				current := (st.IsBuiltin(entry.ID) && !k.has && !st.BuiltinUpdate(entry)) || (k.has && skingallery.Compare(entry.Version, k.version) <= 0)
				switch {
				case k.busy == "install":
					ui.Text(i18n.T("正在下载…", "Downloading…")).Style(style.FontSize(textBody), style.TextColor(p.mute))
				case k.on && current:
					ui.Text(i18n.T("你正在用这款皮肤。", "You're using this skin.")).Style(style.FontSize(textBody), style.TextColor(p.ink2))
				case current && skinUsable(entry.ID):
					pill(p, i18n.T("使用这款皮肤", "Use this skin"), true).Key("link-use").OnClick(func() {
						u.setOpt(func(s *settings.Settings) { skinPick(s, entry.ID) })
					})
				case st.Installable(entry) != nil:
					ui.Textf(i18n.T("这款皮肤需要 Bowel %s 或更新。", "This skin needs Bowel %s or later."), entry.MinApp).Style(style.FontSize(textBody), style.TextColor(p.ink2))
				default:
					label := i18n.T("下载并使用", "Download and use")
					if k.has || st.IsBuiltin(entry.ID) {
						label = fmt.Sprintf(i18n.T("更新到 %s 并使用", "Update to %s and use"), entry.Version)
					}
					pill(p, label, true).Key("link-get").OnClick(func() { u.installSkin(st, entry, true) })
					ui.Text(i18n.T("下载前会核对皮肤库的签名和每个文件的哈希。", "The gallery's signature and each file's hash are checked first.")).Style(style.FontSize(textMeta), style.TextColor(p.mute))
				}
			})
			ui.Row().Children(showAll)
		})
	})
}
