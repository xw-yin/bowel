package main

// The skins in Settings → 外观 (docs/skin-format.md, "The gallery"), in two
// lists of the same cards. 皮肤库 has every skin of bowel.dev/skins: a press
// downloads one, and the next puts it on. 我的皮肤 has those on this device,
// to put on or delete, with no network. internal/skingallery does the work;
// app_skin_gallery.go makes its store.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skingallery"
)

// skinGalleryUI is the gallery's state, kept on the main thread: st is what
// the views follow.
type skinGalleryUI struct {
	st *ui.Store[skinGalleryState]
	// asked are the previews whose download started, by URL.
	asked map[string]bool
	// packs is the store's packs as of rev packsRev (installedPacks).
	packs    map[string]skingallery.Pack
	packsRev int
	// fetchAt is when the index was last asked for, and readAt when one
	// last came.
	fetchAt, readAt time.Time
	// shown is the skin a link opened the gallery on once its card has
	// come into view.
	shown string
	// landed is the list first shown, "" before: skinTabMine when there is
	// a skin to choose there, else the gallery, which has them.
	landed string
}

// The two lists of skins.
const (
	skinTabGallery = "gallery"
	skinTabMine    = "mine"
)

type skinGalleryState struct {
	// tab is the list chosen, "" for the one landed on.
	tab string
	// focus is the skin a bowel://skin/<id> link opened the gallery on
	// (ui_skin_link.go): its card is the first.
	focus   string
	loading bool
	idx     *skingallery.Index
	err     string
	busy    map[string]string // id → what is under way: "install", "remove"
	// previews are the images downloaded, by URL; absent while one loads,
	// when it failed or none was asked for.
	previews map[string]ui.ImageSource
	// devErr is what the last save of a folder loaded for development
	// failed with, by id.
	devErr map[string]string
	// confirm is the pack whose 删除 asks to be pressed again, for
	// skinConfirmFor; confSeq counts the asks, so that only the last one's
	// time ends it.
	confirm string
	confSeq int
	// loadGen counts the index's fetches, so that only the latest one's
	// answer is shown.
	loadGen int
	// rev counts the changes to the packs on this computer: downloaded,
	// removed, loaded from a folder or saved there.
	rev int
}

func newSkinGallery() skinGalleryUI {
	return skinGalleryUI{st: ui.NewStore(skinGalleryState{})}
}

var skinGal = newSkinGallery()

// skinFetchFor bounds a fetch of the index; past it (and a little more,
// should its answer be lost on the way) the page stops waiting. skinFresh
// is how long an index read is shown before it is read again.
const (
	skinFetchFor = 30 * time.Second
	skinFresh    = time.Hour
)

// skinConfirmFor is how long a pressed 删除 waits for the second press.
const skinConfirmFor = 6 * time.Second

// update changes the gallery's state, from a handler or galleryUpdate.
func (g *skinGalleryUI) update(fn func(s *skinGalleryState)) { g.st.Update(fn) }

// tab is the list shown, followed.
func (g *skinGalleryUI) tab() string {
	if g.landed == "" {
		g.landed = skinTabGallery
		if len(allSkins()) > 1 {
			g.landed = skinTabMine
		}
	}
	if t := g.st.Get().tab; t != "" {
		return t
	}
	return g.landed
}

// installedPacks is the store's packs by id, followed: read again as the
// packs change (rev).
func (g *skinGalleryUI) installedPacks(st *skingallery.Store) map[string]skingallery.Pack {
	rev := g.st.Get().rev
	if g.packs == nil || g.packsRev != rev {
		g.packs, g.packsRev = map[string]skingallery.Pack{}, rev
		for _, pk := range st.Installed() {
			g.packs[pk.ID] = pk
		}
	}
	return g.packs
}

// ask has id's removal wait for a second press, until skinConfirmFor.
func (g *skinGalleryUI) ask(id string) {
	c := ui.Current()
	var seq int
	g.update(func(s *skinGalleryState) { s.confirm = id; s.confSeq++; seq = s.confSeq })
	c.After(skinConfirmFor, func() {
		g.update(func(s *skinGalleryState) {
			if s.confSeq == seq {
				s.confirm = ""
			}
		})
	})
}

// galleryUpdate runs fn on the main thread, as what the gallery's
// downloads find comes back, and redraws the settings window. With no
// window to redraw, fn still runs, so the state never waits on a window.
// Tests, which have no window, run it themselves.
var galleryUpdate = func(u *UI, fn func()) {
	if u.set.win.Load() == nil && u.win == nil {
		mygo.RunOnMain(fn)
		return
	}
	u.settingsUpdate(fn)
}

// galleryToast says msg in the settings window; on the main thread.
func (u *UI) galleryToast(msg string) { u.setToast(msg) }

// pickSkinFolder asks for a pack's folder; "" when none was chosen. Tests
// replace it.
var pickSkinFolder = func() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title: i18n.T("选择皮肤所在的文件夹", "Choose a skin's folder"), Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// skinsSection is 皮肤 on the page of 外观: the two lists, and which of them
// shows.
func (u *UI) skinsSection(p *pal) {
	st := skinStoreFor(u.app)
	g := &skinGal
	optWide(p, i18n.T("皮肤", "Skin"), i18n.T("从皮肤库下载一款，点一下就换上，颜色、字体、质感和主题色一起变", "Download one from the gallery and press it to put it on: colors, type, texture and theme color change together"), func() {
		ui.Column().Key("skins").Style(style.Gap(14), style.Grow(1), style.MinWidth(0)).Children(func() {
			made := optNow()
			if st == nil {
				u.mySkins(p, nil)
				return
			}
			ui.Row().Children(func() { u.skinTabs(p) })
			ui.DynamicOn(g.tab, func(tab string) {
				made.in(func() {
					if tab == skinTabMine {
						u.mySkins(p, st)
					} else {
						u.gallerySkins(p, st)
					}
				})
			})
		})
	})
}

// skinTabs chooses between 皮肤库 and 我的皮肤.
func (u *UI) skinTabs(p *pal) {
	g := &skinGal
	labels := []string{i18n.T("皮肤库", "Skin gallery"), i18n.T("我的皮肤", "Your skins")}
	tabs := []string{skinTabGallery, skinTabMine}
	sel := func() int { return slices.Index(tabs, g.tab()) }
	set := func(i int) { g.update(func(s *skinGalleryState) { s.tab = tabs[i] }) }
	if optTV {
		optTVUI.tvChoiceBtn(p, "skin-tabs", i18n.T("皮肤", "Skin"), labels, sel, set)
		return
	}
	seg := ui.SegmentedBase(mirror(sel, set))
	segTrack(seg.Group, p, ctlM).Key("skin-tabs").Label(i18n.T("皮肤", "Skin")).Children(func() {
		for i, l := range labels {
			s := seg.Segment()
			word := segItem(s, p, func() bool { return sel() == i })
			s.Label(l).Children(func() { ctlWord(p, l, p.ink2, 500).Style(word) })
		}
	})
}

// skinGrid lays the cards body makes out in as many columns as fit, which
// share its width: two at least. narrow says a card has no room for its name
// and what it does in one row.
func skinGrid(key string, body func(narrow func() bool)) {
	least, gap := float32(200), float32(14)
	if optTV {
		least = 260
	}
	grid := ui.Box().Key(key)
	gw := grid.Size()
	cols := func() int { return max(2, int((gw.Get().Width+gap)/(least+gap))) }
	small := ui.Untrack(onPhone)
	narrow := func() bool {
		w := gw.Get().Width
		if w <= 0 { // not laid out yet
			return small
		}
		return (w-gap*float32(cols()-1))/float32(cols()) < 190
	}
	// The cards' pictures, not the edge drawn around the one worn, are in
	// line with the words above.
	edge := float32(-skinTilePad)
	if optTV {
		edge = 0
	}
	grid.Style(style.Gap(gap), style.Align(style.Start), style.MinWidth(0), style.Margin(0, edge), style.Columns(func() style.TrackList { return style.Repeat(cols(), style.Fr(1)) }))
	grid.Children(func() { body(narrow) })
}

// skinTilePad is the room between a card's picture and its edge.
const skinTilePad = 6

// skinAct is what a press on a skin's card does.
type skinAct int

const (
	skinStill   skinAct = iota // nothing: it says why
	skinGet                    // downloads it
	skinWear                   // puts it on
	skinWearing                // nothing: it is on
)

// skinTile is a skin's card: one press for its picture, its name and, on
// the right, what the press does.
type skinTile struct {
	key, name, tip string
	dark           bool // it has no light look
	picture        func()
	act            func() skinAct
	say            func() string // for skinStill
	press          func()
	narrow         func() bool // skinGrid's
	// fresh marks 使用 as the next step, on the card just downloaded; where
	// every card says 使用, none stands out.
	fresh bool
}

// downloadWord is what a button that downloads says. The word alone is the
// traffic's direction in the tables: 下り in Japanese.
func downloadWord() string {
	if i18n.Lang() == "ja" {
		return "ダウンロード"
	}
	return i18n.T("下载", "Download")
}

func (t skinTile) word(a skinAct) string {
	switch a {
	case skinGet:
		return downloadWord()
	case skinWear:
		return i18n.T("使用", "Use")
	case skinWearing:
		return i18n.T("使用中", "In use")
	}
	return t.say()
}

func (t skinTile) make(p *pal) ui.Element {
	on := func() bool { return t.act() == skinWearing }
	b := ui.ButtonBase().Key(t.key).Label(func() string { return t.name + i18n.T("，", ", ") + t.word(t.act()) }).
		Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.MinWidth(0), style.Gap(8), style.Padding(skinTilePad-1.5),
			style.Radius(p.r(radiusPanel)), style.BorderWidth(1.5), style.BorderColor(style.Transparent))
	if p.brackets() {
		picked(b, p, on)
	} else {
		b.Style(style.When(on, style.BorderColor(p.ink)))
	}
	if optTV {
		tvFocusRoom(b, p)
		optTVUI.tvRefocus(b, "tv-"+t.key)
	} else {
		b.Tooltip(t.tip)
	}
	made := optNow()
	return b.OnClick(func() {
		if a := t.act(); a == skinGet || a == skinWear {
			t.press()
		}
	}).Children(func() {
		t.picture()
		name := func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				ui.Text(t.name).Style(style.FontSize(optSc().value), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
				if t.dark {
					ui.Text(i18n.T("深色", "Dark")).Style(style.FontSize(textLabel), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
				}
			})
		}
		does := func() {
			ui.DynamicOn(t.act, func(a skinAct) { made.in(func() { t.does(p, a) }) })
		}
		row := func() ui.Element {
			return ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(0, 2, 2, 4), style.MinHeight(ctlH(ctlS)+2))
		}
		ui.DynamicOn(t.narrow, func(narrow bool) {
			made.in(func() {
				if narrow {
					ui.Row().Style(style.Padding(0, 4)).Children(name)
					row().Style(style.PaddingTop(0)).Children(does)
				} else {
					row().Children(func() { name(); does() })
				}
			})
		})
	})
}

// does is what a press of the card does, a, drawn as a button: the card is
// the one that takes the press.
func (t skinTile) does(p *pal, a skinAct) {
	if a == skinStill || a == skinWearing {
		col, weight := p.mute, 500
		if a == skinWearing {
			col, weight = p.ink2, 600
		}
		ui.Text(func() string { return t.word(a) }).Style(style.FontSize(textMeta), style.FontWeight(style.Weight(weight)), style.TextColor(col), style.NoWrap(true), style.NoShrink(true))
		return
	}
	k := ctlPlain
	if a == skinWear && t.fresh {
		k = ctlPrimary
	}
	b := ui.Row().IgnoreInput(true)
	col := ctlFrame(b, p, k, ctlS)
	b.Children(func() { ctlLabel(p, t.word(a), col, k) })
}

// skinOn says whether the settings have the skin id on.
func (u *UI) skinOn(id string) bool { return skinByID(u.shownSettings().Skin).id == id }

// wearing puts the skin id on, from a press.
func (u *UI) wearing(id string) { u.setOpt(func(s *settings.Settings) { skinPick(s, id) }) }

// galleryView is what 皮肤库 shows, as a whole: made anew as it changes.
type galleryView struct {
	err, focus string
	idx        *skingallery.Index
}

// gallerySkins is 皮肤库: every skin of the index.
func (u *UI) gallerySkins(p *pal, st *skingallery.Store) {
	g := &skinGal
	c := ui.Current()
	if f := optFind; f != nil { // a search reads nothing from the network
		jump := f.jump
		btn(p, i18n.T("打开皮肤库", "Open the gallery")).Key("gallery-open").OnClick(func() { jump(i18n.T("皮肤", "Skin")) })
		return
	}
	c.After(0, func() { u.readSkinGallery(c, st) })
	made := optNow()
	ui.DynamicOn(func() galleryView {
		s := g.st.Get()
		v := galleryView{focus: s.focus, idx: s.idx}
		if s.idx == nil && !s.loading {
			v.err = s.err
		}
		return v
	}, func(v galleryView) {
		made.in(func() {
			switch {
			case v.idx != nil:
				u.galleryList(p, st, v.idx, v.focus)
			case v.err != "":
				ui.Column().Style(style.Gap(10), style.Align(style.Start)).Children(func() {
					ui.Textf(i18n.T("读不到皮肤库：%s", "Couldn't read the gallery: %s"), v.err).Style(style.FontSize(optSc().desc), style.TextColor(p.signal))
					btn(p, i18n.T("重试", "Retry")).Key("gallery-retry").OnClick(func() { u.fetchSkinIndex(c, st) })
				})
			default:
				shimmer(ui.Text(i18n.T("正在读取皮肤库…", "Reading the gallery…")).Style(style.FontSize(optSc().desc), style.TextColor(p.mute)), true, p)
			}
		})
	})
}

// galleryList is the index's skins that are offered here, the one a link
// opened the gallery on, focus, first.
func (u *UI) galleryList(p *pal, st *skingallery.Store, idx *skingallery.Index, focus string) {
	list := slices.DeleteFunc(slices.Clone(idx.Packs), func(e skingallery.Entry) bool { return !skinOffered(e.ID) })
	say := func(text string) { ui.Text(text).Style(style.FontSize(optSc().desc), style.TextColor(p.ink2)) }
	if focus != "" {
		if i := slices.IndexFunc(list, func(e skingallery.Entry) bool { return e.ID == focus }); i >= 0 {
			e := list[i]
			list = slices.Insert(slices.Delete(list, i, i+1), 0, e)
			say(fmt.Sprintf(i18n.T("一个链接要打开「%s」，它排在最前面。", "A link opened “%s”; it is the first one here."), e.Name(i18n.Lang())))
		} else {
			say(fmt.Sprintf(i18n.T("皮肤库里没有「%s」这款皮肤。", "The gallery has no skin “%s”."), focus))
		}
	}
	if len(list) == 0 {
		say(i18n.T("皮肤库里还没有皮肤。", "The gallery has no skins yet."))
		return
	}
	skinGrid("skin-gallery", func(narrow func() bool) {
		for _, e := range list {
			card := u.galleryCard(p, st, e, narrow)
			if g := &skinGal; e.ID == focus && g.shown != focus {
				g.shown = focus
				ui.Current().After(0, func() { card.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center}) })
			}
		}
	})
}

// galleryCard is the skin e of the index: its picture, and one press that
// downloads it, or puts it on when it is here.
func (u *UI) galleryCard(p *pal, st *skingallery.Store, e skingallery.Entry, narrow func() bool) ui.Element {
	g := &skinGal
	lang := i18n.Lang()
	tip := e.Note(lang)
	if e.Author != "" {
		tip = strings.TrimPrefix(tip+"\n"+fmt.Sprintf(i18n.T("作者：%s", "By %s"), e.Author), "\n")
	}
	here := func() bool { _, ok := g.installedPacks(st)[e.ID]; return ok || st.IsBuiltin(e.ID) }
	return ui.Column().Style(style.MinWidth(0), style.Align(style.Stretch)).Children(func() {
		skinTile{key: "gallery-" + e.ID, name: e.Name(lang), tip: tip, dark: e.Dark && !e.Light, narrow: narrow, fresh: true,
			picture: func() { skinCover(p, u.previewOf(st, e, p.dark), e) },
			act: func() skinAct {
				switch {
				case g.st.Get().busy[e.ID] != "":
					return skinStill
				case here() && u.skinOn(e.ID):
					return skinWearing
				case here() && skinUsable(e.ID):
					return skinWear
				case here() || st.Installable(e) != nil:
					return skinStill
				}
				return skinGet
			},
			say: func() string {
				switch g.st.Get().busy[e.ID] {
				case "install":
					return i18n.T("正在下载…", "Downloading…")
				case "remove":
					return i18n.T("正在删除…", "Removing…")
				}
				if here() {
					return i18n.T("已下载", "Downloaded")
				}
				return fmt.Sprintf(i18n.T("需要 Bowel %s", "Needs Bowel %s"), e.MinApp)
			},
			press: func() {
				if here() {
					u.wearing(e.ID)
				} else {
					u.installSkin(st, e, false)
				}
			}}.make(p)
	})
}

// skinCover is the picture of a skin of the gallery: Bowel's window in it,
// and until that is here the skin's own color.
func skinCover(p *pal, img func() ui.ImageSource, e skingallery.Entry) {
	skinPicture(p, p.r(radiusBox)).Style(style.Background(p.card.Mix(packAccent(p, e.Accent), .2))).Children(func() {
		ui.Show(func() bool { return img() != nil }, func() {
			ui.Image(img).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
		})
	})
}

// skinPicture is the frame of a skin's picture, as wide as its card.
func skinPicture(p *pal, r float32) ui.Element {
	return ui.Box().FocusAsIs().AccessHidden(true).Style(style.AlignSelf(style.Stretch), style.AspectRatio(1.6), style.Radius(max(r, radiusMark)),
		style.Overflow(style.Clip), style.BorderWidth(1), style.BorderColor(p.hair))
}

// mySkins is 我的皮肤: the skins on this device, drawn by the app itself,
// each to put on, and to delete unless it is built in.
func (u *UI) mySkins(p *pal, st *skingallery.Store) {
	g := &skinGal
	made := optNow()
	ui.DynamicOn(func() int { return g.st.Get().rev }, func(int) {
		made.in(func() {
			skinGrid("my-skins", func(narrow func() bool) {
				for _, k := range allSkins() {
					u.mySkinCard(p, st, k, narrow)
				}
			})
		})
	})
	if st != nil && !optTV {
		u.ownSkins(p, st)
	}
}

func (u *UI) mySkinCard(p *pal, st *skingallery.Store, k *skin, narrow func() bool) {
	ui.Column().Style(style.MinWidth(0), style.Align(style.Stretch), style.Gap(4)).Children(func() {
		skinTile{key: "skin-" + k.id, name: k.name(), tip: k.note(), dark: k.fixed() == "dark", narrow: narrow,
			picture: func() { skinBoard(p, k) },
			act: func() skinAct {
				if u.skinOn(k.id) {
					return skinWearing
				}
				return skinWear
			},
			press: func() { u.wearing(k.id) }}.make(p)
		if st != nil {
			u.skinKeeping(p, st, k.id)
		}
	})
}

// skinKeep is what can be done to a skin besides putting it on.
type skinKeep struct {
	busy, devErr, update string
	confirm, again       bool
}

// skinKeeping are the ways to update and to delete the skin id, under its
// card: none for a built-in one.
func (u *UI) skinKeeping(p *pal, st *skingallery.Store, id string) {
	g := &skinGal
	pk, ok := ui.Untrack(func() map[string]skingallery.Pack { return g.installedPacks(st) })[id]
	if !ok {
		return
	}
	remove := func() {
		if tvMode() { // the remote's focus is on what goes
			u.tvFocusBack("tv-choice:skin-tabs")
		}
		u.removeSkin(st, id)
	}
	made := optNow()
	ui.DynamicOn(func() skinKeep {
		s := g.st.Get()
		k := skinKeep{busy: s.busy[id], devErr: s.devErr[id], confirm: s.confirm == id, again: !pk.Mine}
		if e, ok := galleryUpdateOf(st, s.idx, id); ok && st.Installable(e) == nil {
			k.update = e.Version
		}
		if s.idx != nil && !slices.ContainsFunc(s.idx.Packs, func(e skingallery.Entry) bool { return e.ID == id }) {
			k.again = false // the gallery has it no more
		}
		return k
	}, func(k skinKeep) {
		made.in(func() {
			ui.Row().Style(style.Wrap(true), style.Gap(6), style.Align(style.Center), style.Padding(0, 6)).Children(func() {
				if k.busy != "" {
					word := i18n.T("正在删除…", "Removing…")
					if k.busy == "install" {
						word = i18n.T("正在更新…", "Updating…")
					}
					ui.Text(word).Style(style.FontSize(textMeta), style.TextColor(p.mute))
					return
				}
				if k.devErr != "" {
					ui.Text(k.devErr).Style(style.FontSize(textLabel), style.TextColor(p.signal), style.MaxLines(2), style.Ellipsis("…"), style.Width(style.Percent(100))).Tooltip(k.devErr)
				}
				if k.update != "" {
					btn(p, fmt.Sprintf(i18n.T("更新到 %s", "Update to %s"), k.update)).Key("update-" + id).OnClick(func() {
						if e, ok := galleryUpdateOf(st, g.st.Peek().idx, id); ok {
							u.installSkin(st, e, false)
						}
					})
				}
				switch {
				case pk.Dev: // the folder stays where it is
					btn(p, i18n.T("停止载入", "Unload")).Key("unload-" + id).OnClick(remove)
				case st.IsBuiltin(id):
					btn(p, i18n.T("还原内置", "Revert to built-in")).Key("remove-" + id).OnClick(remove)
				case k.confirm:
					ui.Text(i18n.T("删除后找不回来", "This can't be undone")).Style(style.FontSize(textMeta), style.TextColor(p.ink2))
					button(p, i18n.T("再按一次删除", "Press again to remove"), ctlDangerArmed, ctlS).Key("remove-" + id).OnClick(func() {
						g.update(func(s *skinGalleryState) { s.confirm = "" })
						remove()
					})
				default:
					btn(p, i18n.T("删除", "Remove")).Key("remove-" + id).OnClick(func() {
						if k.again { // a press in the gallery brings it back
							remove()
						} else {
							g.ask(id)
						}
					})
				}
			})
		})
	})
}

// ownSkins are the ways to a skin of the user's own: an agent makes one on
// a computer, and a folder is read anywhere.
func (u *UI) ownSkins(p *pal, st *skingallery.Store) {
	c := ui.Current()
	desc := i18n.T("自己做的皮肤放在一个文件夹里，可以载入进来", "A skin you made is a folder; load it here")
	if desktopServices() {
		desc = i18n.T("让 Claude Code 等 agent 按你说的样子做一款：复制提示词，写上想要的风格发给它", "Have an agent such as Claude Code make one to your taste: copy the prompt, say what you want and send it")
	}
	ui.Column().Key("own-skins").Style(style.Gap(8), style.PaddingTop(4)).Children(func() {
		optLabel(p, i18n.T("自己做一款", "Make your own"), desc)
		ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
			if desktopServices() {
				btn(p, i18n.T("复制提示词", "Copy prompt")).Key("skin-prompt").Tooltip(skinPrompt(mcpCommand())).OnClick(func() {
					c.WriteClipboard(skinPrompt(mcpCommand()))
					u.settingsToast(i18n.T("已复制提示词，发给你的 agent 即可", "Copied; send it to your agent"))
				})
			}
			btn(p, i18n.T("从文件夹载入…", "Load from folder…")).Key("gallery-load").
				Tooltip(i18n.T("开发皮肤时用：载入一个文件夹，每次保存都重新检查并重画", "For making skins: loads a folder, and checks and redraws it on every save")).
				OnClick(func() { u.loadSkinFolder(st) })
		})
	})
}

// skinPrompt is what the user gives an agent to have a skin made: the
// agent finds the rest in `bowel skin guide`.
func skinPrompt(exe string) string {
	return fmt.Sprintf(i18n.T("帮我给 Bowel 做一款皮肤，风格是：（写下你想要的样子）。\n先运行 %s skin guide 了解写法，不需要下载源代码。做好后用 skin render 画出浅色和深色的效果图给我看，我满意了再用 skin use 换上。",
		"Make me a skin for Bowel that looks like: (say what you want).\nRun %s skin guide first to see how; you don't need the source code. When it is ready, draw it light and dark with skin render and show me, and put it on with skin use once I'm happy with it."), shellQuote(exe))
}

// galleryUpdateOf is the gallery's newer version of pack id, if any.
func galleryUpdateOf(st *skingallery.Store, idx *skingallery.Index, id string) (skingallery.Entry, bool) {
	if idx == nil {
		return skingallery.Entry{}, false
	}
	for _, up := range st.Updates(idx) {
		if up.Entry.ID == id {
			return up.Entry, true
		}
	}
	return skingallery.Entry{}, false
}

// packAccent is the theme color a, of a pack, as a color on p's paper: p's
// ink where a is missing or not a color, as in a skin.json put in the
// folder by hand, which nothing has checked.
func packAccent(p *pal, a string) style.Color {
	if a == "ink" || !settings.ValidAccent(a) {
		return p.ink
	}
	return style.Hex(accentHex(a, p.dark))
}

// readSkinGallery reads the gallery's index for the page that shows it, in
// c, when there is none yet, it is old, or the last try failed or never came
// back (a window closed on the way loses its answer).
func (u *UI) readSkinGallery(c *ui.Context, st *skingallery.Store) {
	g := &skinGal
	s := g.st.Peek()
	switch {
	case s.loading && time.Since(g.fetchAt) < skinFetchFor+5*time.Second:
	case s.idx == nil || s.err != "" || time.Since(g.readAt) > skinFresh:
		u.fetchSkinIndex(c, st)
	}
}

// fetchSkinIndex reads the gallery's index. The one read before is shown
// until the new one is here, and stays when that doesn't come.
func (u *UI) fetchSkinIndex(c *ui.Context, st *skingallery.Store) {
	g := &skinGal
	var gen int
	g.fetchAt = time.Now()
	g.update(func(s *skinGalleryState) {
		s.loading, s.err = true, ""
		s.loadGen++
		gen = s.loadGen
	})
	c.After(skinFetchFor+5*time.Second, func() {
		g.update(func(s *skinGalleryState) {
			if s.loading && s.loadGen == gen {
				s.loading, s.err = false, i18n.T("皮肤库没有回应", "The gallery didn't answer")
				s.loadGen++ // a late answer is not shown over it
			}
		})
	})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), skinFetchFor)
		defer cancel()
		idx, err := st.Fetch(ctx)
		galleryUpdate(u, func() {
			g.update(func(s *skinGalleryState) {
				if gen != s.loadGen {
					return // a newer fetch answers
				}
				s.loading = false
				if err != nil {
					s.err = skinErrText(err)
					return
				}
				s.idx, g.readAt = idx, time.Now()
			})
		})
	}()
}

// installSkin downloads e, as its card then says; use puts it on once it is
// here.
func (u *UI) installSkin(st *skingallery.Store, e skingallery.Entry, use bool) {
	g := &skinGal
	if g.st.Peek().busy[e.ID] != "" {
		return
	}
	g.update(func(s *skinGalleryState) {
		if s.busy == nil {
			s.busy = map[string]string{}
		}
		s.busy[e.ID] = "install"
	})
	go func() {
		err := st.Install(context.Background(), e)
		galleryUpdate(u, func() {
			done := func() {}
			if key := "tv-skin:" + e.ID; tvMode() && u.tvOn(key) {
				// The remote is on the card, which moves among those on the
				// TV, and goes along.
				done = func() { u.tvFocusBack(key) }
			}
			g.update(func(s *skinGalleryState) {
				delete(s.busy, e.ID)
				s.rev++
			})
			if err != nil {
				u.galleryToast(fmt.Sprintf(i18n.T("没能下载「%s」：%s", "Couldn't download “%s”: %s"), e.Name(i18n.Lang()), skinErrText(err)))
				return
			}
			if use && skinUsable(e.ID) {
				u.wearing(e.ID)
			}
			done()
		})
	}()
}

// removeSkin takes the skin id off this device.
func (u *UI) removeSkin(st *skingallery.Store, id string) {
	g := &skinGal
	if g.st.Peek().busy[id] != "" {
		return
	}
	g.update(func(s *skinGalleryState) {
		if s.busy == nil {
			s.busy = map[string]string{}
		}
		s.busy[id] = "remove"
	})
	name := id
	for _, pk := range st.Installed() {
		if pk.ID == id {
			name = pk.Name(i18n.Lang())
		}
	}
	go func() {
		err := st.Remove(id)
		galleryUpdate(u, func() {
			g.update(func(s *skinGalleryState) {
				delete(s.busy, id)
				delete(s.devErr, id)
				s.rev++
			})
			if err != nil {
				u.galleryToast(skinErrText(err))
				return
			}
			u.galleryToast(fmt.Sprintf(i18n.T("已删除「%s」", "Removed “%s”"), name))
			// The skin in use is gone: back to paper, as when it fails to load.
			if ui.Untrack(u.shownSettings).Skin == id && !st.Has(id) {
				u.wearing(skingallery.Fallback)
			}
			if u.app != nil {
				u.app.forgetSkin(id)
			}
		})
	}()
}

func (u *UI) loadSkinFolder(st *skingallery.Store) {
	g := &skinGal
	go func() {
		dir, err := pickSkinFolder()
		if err != nil || dir == "" {
			if err != nil {
				galleryUpdate(u, func() { u.galleryToast(err.Error()) })
			}
			return
		}
		if !desktopServices() {
			// A phone hands over a copy of the folder, which no save
			// reaches: the skin is kept, or it would be gone at the next
			// start.
			pk, err := st.Save(dir)
			galleryUpdate(u, func() {
				if err != nil {
					u.galleryToast(fmt.Sprintf(i18n.T("这个文件夹里的皮肤没通过检查：%s", "The skin in this folder doesn't pass the checks: %s"), skinErrText(err)))
					return
				}
				g.update(func(s *skinGalleryState) { s.rev++ })
				u.galleryToast(fmt.Sprintf(i18n.T("已添加「%s」", "Added “%s”"), pk.Name(i18n.Lang())))
			})
			return
		}
		id, err := st.LoadDir(dir, func(id string, err error) {
			galleryUpdate(u, func() {
				g.update(func(s *skinGalleryState) {
					if s.devErr == nil {
						s.devErr = map[string]string{}
					}
					if err != nil {
						s.devErr[id] = firstLine(err.Error())
					} else {
						delete(s.devErr, id)
					}
					s.rev++
				})
			})
		})
		galleryUpdate(u, func() {
			if err != nil {
				u.galleryToast(fmt.Sprintf(i18n.T("这个文件夹里的皮肤没通过检查：%s", "The skin in this folder doesn't pass the checks: %s"), skinErrText(err)))
				return
			}
			g.update(func(s *skinGalleryState) { s.rev++ })
			u.galleryToast(fmt.Sprintf(i18n.T("已载入「%s」，保存后会自动重画", "Loaded “%s”; it redraws whenever you save"), id))
		})
	}()
}

// skinErrText says err to people: the first finding of a pack that failed
// its checks, or what went wrong.
func skinErrText(err error) string {
	var fs skingallery.Findings
	switch {
	case errors.Is(err, skingallery.ErrSignature):
		return i18n.T("皮肤库的签名不对，可能被篡改，没有使用", "The gallery's signature doesn't match; it may have been tampered with, and was not used")
	case errors.Is(err, skingallery.ErrHash):
		return i18n.T("下载的文件和皮肤库登记的不一致", "The download doesn't match what the gallery lists")
	case errors.Is(err, skingallery.ErrBuiltin):
		return i18n.T("内置的皮肤不能删除", "A built-in skin can't be removed")
	case errors.Is(err, skingallery.ErrTaken):
		return i18n.T("已经有一款 id 相同的内置或下载的皮肤，换一个 id", "A built-in or downloaded skin has the same id; pick another")
	case errors.Is(err, skingallery.ErrMine):
		return i18n.T("你自己的皮肤里有一款 id 相同，先删除它再下载", "One of your own skins has the same id; remove it first")
	case errors.As(err, &fs) && len(fs) > 0:
		if len(fs) == 1 {
			return fs[0].String()
		}
		return fmt.Sprintf(i18n.T("%s（还有 %d 处）", "%s (and %d more)"), fs[0].String(), len(fs)-1)
	}
	return firstLine(err.Error())
}

// skinCoverPx is the longest side a cover is kept at: a card's on a 3x
// screen. An index without thumbnails has covers of 2560.
const skinCoverPx = 1024

// previewOf is the preview to show of e, by the appearance in use, loading
// it the first time: followed, nil until it is here, or when there is none.
func (u *UI) previewOf(st *skingallery.Store, e skingallery.Entry, dark bool) func() ui.ImageSource {
	g := &skinGal
	url, other := st.Preview(e, e.Thumb(i18n.Lang(), dark)), st.Preview(e, e.Thumb(i18n.Lang(), !dark))
	if url == "" {
		return func() ui.ImageSource { return nil }
	}
	if g.asked == nil {
		g.asked = map[string]bool{}
	}
	if !g.asked[url] {
		g.asked[url] = true
		go func() {
			b, err := st.PreviewBytes(context.Background(), url)
			var img ui.ImageSource
			if err == nil {
				img, err = ui.DecodeBitmapScaled(b, skinCoverPx)
			}
			galleryUpdate(u, func() {
				if err != nil { // the card keeps its color, and asks again as it is made again
					delete(g.asked, url)
					return
				}
				g.update(func(s *skinGalleryState) {
					if s.previews == nil {
						s.previews = map[string]ui.ImageSource{}
					}
					s.previews[url] = img
				})
			})
		}()
	}
	return func() ui.ImageSource {
		s := g.st.Get()
		if img := s.previews[url]; img != nil {
			return img
		}
		return s.previews[other] // while a change of the appearance reads the new one
	}
}
