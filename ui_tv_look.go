package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skingallery"
)

// 外观 on a TV: the skin, light or dark, the text's size and the theme
// color, each by remote, in the TV's own settings rather than only in the
// desktop's page (全部设置). The same settings as the desktop's general section keeps.

// tvLook is the settings' 外观 section. A skin or theme color picked
// makes the window anew (UI.view), so what they show is read once; light
// or dark may leave the window as it is, and is followed.
func (u *UI) tvLook(p *pal) {
	s := ui.Untrack(u.shownSettings)
	cur := skinByID(s.Skin)
	tvSection(p, i18n.T("外观", "Appearance"))
	u.tvSkins(p, cur)
	u.tvAppearance(p, cur)
	u.tvWords(p, "tv-text", i18n.T("字号", "Text size"), []string{"tv-text:standard", "tv-text:large"}, textSizes(), u.textSize, u.setTextSize)
	u.tvAccents(p, s, cur)
}

// tvSkins is a row of the skins, each a card of its colors, sideways: OK
// wears it, with its own theme color (skinPick). Down into the row lands
// on the skin worn (the radio group's checked one). After those on the TV
// come the gallery's, which OK downloads and then wears; 全部设置 > 外观
// deletes them.
func (u *UI) tvSkins(p *pal, cur *skin) {
	sc := ui.ScrollView().Key("tv-skins").Role(ui.RoleRadioGroup).Label(i18n.T("皮肤", "Skin")).FocusGroup(ui.Horizontal).
		Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Gap(14), style.Width(style.Fill), style.NoShrink(true), style.Margin(-16, -40, -36, -40), style.Padding(24, 40, 48, 40)) // room for the focus's shadow (tvFocusRoom)
	sc.Children(func() {
		for _, k := range allSkins() {
			on := k.id == cur.id
			key := "tv-skin:" + k.id
			b := ui.ButtonBase().Key(key).Style(style.Direction(style.Vertical), style.Width(148), style.Gap(8), style.Padding(6), style.Radius(p.r(tvCardR))).
				Role(ui.RoleRadio).Checked(on).Label(k.name())
			if !on {
				b.OnClick(func() { u.setOpt(func(s *settings.Settings) { skinPick(s, k.id) }) })
			}
			u.tvRefocus(b, key)
			tvFocusRoom(b, p)
			b.Children(func() {
				tvSkinSwatch(p, k).Style(style.Height(80), style.Width(style.Fill))
				ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Padding(0, 4)).Children(func() {
					if on {
						tvDot(p.accentLine, 8)
					}
					ui.Text(k.name()).Style(style.FontSize(tvSmall), style.FontWeight(600), tvInk(p, p.ink), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
				})
			})
		}
		if st := skinStoreFor(u.app); st != nil {
			u.tvGallery(p, st)
		}
	})
}

// tvGallery are the gallery's skins that aren't on the TV yet, in the row
// of those that are.
func (u *UI) tvGallery(p *pal, st *skingallery.Store) {
	g := &skinGal
	c := ui.Current()
	c.After(0, func() { u.readSkinGallery(c, st) })
	type at struct {
		idx *skingallery.Index
		rev int
	}
	ui.DynamicOn(func() at { s := g.st.Get(); return at{s.idx, s.rev} }, func(v at) {
		if v.idx == nil {
			return
		}
		for _, e := range v.idx.Packs {
			if skinOffered(e.ID) && !skinUsable(e.ID) && st.Installable(e) == nil {
				u.tvGalleryCard(p, st, e)
			}
		}
	})
}

func (u *UI) tvGalleryCard(p *pal, st *skingallery.Store, e skingallery.Entry) {
	name, key := e.Name(i18n.Lang()), "tv-skin:"+e.ID
	busy := func() bool { return skinGal.st.Get().busy[e.ID] != "" }
	does := func() string {
		if busy() {
			return i18n.T("正在下载…", "Downloading…")
		}
		return downloadWord()
	}
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Vertical), style.Width(148), style.Gap(8), style.Padding(6), style.Radius(p.r(tvCardR))).
		Role(ui.RoleRadio).Checked(false).Label(func() string { return name + i18n.T("，", ", ") + does() })
	b.OnClick(func() {
		if !ui.Untrack(busy) {
			u.installSkin(st, e, true)
		}
	})
	u.tvRefocus(b, key)
	tvFocusRoom(b, p)
	img := u.previewOf(st, e, p.dark)
	b.Children(func() {
		ui.Box().AccessHidden(true).Style(style.Height(80), style.Width(style.Fill), style.NoShrink(true), style.Radius(p.r(radiusCard)), style.Overflow(style.Clip),
			style.Background(p.card.Mix(packAccent(p, e.Accent), .2))).Children(func() {
			ui.Show(func() bool { return img() != nil }, func() {
				ui.Image(img).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			})
		})
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Padding(0, 4)).Children(func() {
			ui.Text(name).Style(style.FontSize(tvSmall), style.FontWeight(600), tvInk(p, p.ink), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.Basis(0), style.MinWidth(0))
			ui.Text(func() string {
				if busy() {
					return "…"
				}
				return "↓"
			}).Style(style.FontSize(tvSmall), style.FontWeight(600), tvInk(p, p.mute), style.NoShrink(true))
		})
	})
}

// tvSkinSwatch draws skin k as a window of it in small: its paper, a card
// with a title and a line of text in its ink, its theme color as a switch,
// and its route colors as a little traffic. Painted, not boxes, so a focus
// laid under the card leaves it as it is.
func tvSkinSwatch(p *pal, k *skin) ui.Element {
	sp := *k.pal(p.dark)
	sp.setAccent(k.accent)
	// The skin worn is told by its dot (tvSkins), not by an edge here: an
	// ink one reads as the focus's rim.
	edge := p.hair2
	round := p.r(10)
	return ui.Box().Style(style.NoShrink(true)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Fill(r, edge, round)
		in := ui.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}
		pt.Fill(in, sp.paper, max(0, round-2))
		card := ui.Rect{X: in.X + 8, Y: in.Y + 9, W: in.W*0.62 - 8, H: in.H - 18}
		pt.Fill(card, sp.card, sp.r(5))
		pt.Fill(ui.Rect{X: card.X + 7, Y: card.Y + 8, W: card.W * 0.7, H: 6}, sp.ink, 2)
		pt.Fill(ui.Rect{X: card.X + 7, Y: card.Y + 20, W: card.W * 0.45, H: 4}, sp.mute, 2)
		// The theme color, as the takeover's switch.
		sw := ui.Rect{X: card.X + 7, Y: card.Y + card.H - 17, W: 22, H: 11}
		pt.Fill(sw, sp.accent, 5.5)
		pt.Fill(ui.Rect{X: sw.X + sw.W - 10, Y: sw.Y + 1.5, W: 8, H: 8}, sp.onAccent, 4)
		// The traffic, in the route colors.
		ids := []string{"ai", "media", "dev", "default"}
		bx := card.X + card.W + 8
		bw := (in.X + in.W - 8 - bx - 3*3) / 4
		for i, id := range ids {
			h := card.H * []float32{.55, .9, .4, .7}[i]
			pt.Fill(ui.Rect{X: bx + float32(i)*(bw+3), Y: card.Y + card.H - h, W: bw, H: h}, sp.routeColor(id), 1.5)
		}
	})
}

// tvAppearance is light, dark, or as the system is set, as words the
// remote moves along; a skin with only one says so instead.
func (u *UI) tvAppearance(p *pal, cur *skin) {
	if f := cur.fixed(); f != "" {
		word := i18n.T("这款皮肤只有深色", "This skin is dark only")
		if f == "light" {
			word = i18n.T("这款皮肤只有浅色", "This skin is light only")
		}
		tvLine(p).Children(func() {
			ui.Text(i18n.T("深浅色", "Light and dark")).Style(style.FontSize(tvBody), tvInk(p, p.ink2), style.Grow(1))
			ui.Text(word).Style(style.FontSize(tvSmall), tvInk(p, p.mute), style.NoWrap(true))
		})
		return
	}
	names := []string{i18n.T("跟随系统", "System"), i18n.T("浅色", "Light"), i18n.T("深色", "Dark")}
	sel := func() int { return max(0, slices.Index(settings.Appearances, u.shownSettings().Appearance)) }
	keys := make([]string, len(names))
	for i, a := range settings.Appearances {
		keys[i] = "tv-look:" + a
	}
	u.tvWords(p, "tv-looks", i18n.T("深浅色", "Light and dark"), keys, names, sel, func(i int) {
		u.setOpt(func(s *settings.Settings) { s.Appearance = settings.Appearances[i] })
	})
}

// tvAccents are the theme colors as swatches: the presets the desktop
// offers, and the skin's own when it is none of them. OK picks one.
func (u *UI) tvAccents(p *pal, s settings.Settings, cur *skin) {
	type swatch struct{ hex, name string }
	var list []swatch
	own := true
	for _, a := range accentPresets {
		list = append(list, swatch{a.hex, i18n.T(a.zh, a.en)})
		if strings.EqualFold(a.hex, cur.accent) {
			own = false
		}
	}
	if own && settings.ValidAccent(cur.accent) {
		list = append([]swatch{{cur.accent, i18n.T("皮肤自带", "The skin's own")}}, list...)
	}
	sel := -1
	for i, w := range list {
		if strings.EqualFold(w.hex, s.Accent) {
			sel = i
		}
	}
	// focus is each swatch's focus, for the name beside them: the one OK
	// would pick, else the one picked.
	focus := make([]func() bool, len(list))
	name := func() string {
		for i, f := range focus {
			if f != nil && f() {
				return list[i].name
			}
		}
		if sel >= 0 {
			return list[sel].name
		}
		return i18n.T("自定", "Custom")
	}
	ui.Row().Key("tv-accents").Style(style.Gap(4), style.Margin(6, 0, 6, 0), style.Align(style.Center)).Children(func() {
		ui.Text(i18n.T("主题色", "Theme color")).Style(style.FontSize(tvBody), tvInk(p, p.ink2), style.Width(110), style.NoShrink(true), style.Padding(0, 0, 0, 2))
		// Down into the row lands on the color picked (the radio group's
		// checked one).
		ui.Row().Role(ui.RoleRadioGroup).Label(i18n.T("主题色", "Theme color")).FocusGroup(ui.Horizontal).Style(style.Gap(4), style.Align(style.Center)).Children(func() {
			for i, w := range list {
				on := i == sel
				key := "tv-accent:" + strings.ToLower(w.hex)
				q := *p
				q.setAccent(w.hex)
				fill, mark := q.accent, q.onAccent
				if w.hex == "ink" {
					fill, mark = p.ink, p.paper
				}
				// Past a small control's size: the focus lays its capsule
				// under the swatch, as under a card, rather than a thin ring.
				b := ui.ButtonBase().Key(key).Style(style.Width(54), style.Height(54), style.Radius(radiusPill)).Role(ui.RoleRadio).Checked(on).Label(w.name)
				if !on {
					b.OnClick(func() { u.setOpt(func(s *settings.Settings) { s.Accent = w.hex }) })
				}
				u.tvRefocus(b, key)
				tvFocusRoom(b, p)
				focus[i] = b.Focused
				ui.Effect(func() {
					b.Focused()
					b.Repaint()
				})
				b.Draw(func(pt *ui.Painter, r ui.Rect) {
					if ui.Untrack(b.Focused) {
						// A ring of paper between the capsule and the
						// color, so a color as dark as the capsule, 墨色
						// on a light skin, still shows as itself.
						g := ui.Rect{X: r.X + 5, Y: r.Y + 5, W: r.W - 10, H: r.H - 10}
						pt.Fill(g, p.paper, g.W/2)
					}
					r = ui.Rect{X: r.X + 8, Y: r.Y + 8, W: r.W - 16, H: r.H - 16}
					pt.Fill(r, fill, r.W/2)
					if on {
						d := r.W * 0.3
						pt.Fill(ui.Rect{X: r.X + (r.W-d)/2, Y: r.Y + (r.H-d)/2, W: d, H: d}, mark, d/2)
					}
				})
			}
		})
		ui.Text(name).Style(style.FontSize(tvSmall), tvInk(p, p.mute), style.Margin(0, 0, 0, 6), style.NoWrap(true))
	})
}

// tvDot is a small round mark of col.
func tvDot(col style.Color, d float32) ui.Element {
	return ui.Box().Style(style.Width(d), style.Height(d), style.NoShrink(true)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) { pt.Fill(r, col, r.W/2) })
}
