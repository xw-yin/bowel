package main

// The window by a TV's remote, where a TV shows the pages a tablet has
// (remoteUI). The focus shows turned over, on a plate of the skin's ink
// (remoteLook), and a page is in levels: the arrows go between its parts,
// OK goes into one, Back comes out of it, to the navigation and then out
// of the app. OK held picks up a row whose place can change; Up and Down
// move it, OK puts it down, and Back returns it.

import (
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// remoteUI reports whether a remote drives the window's own pages, rather
// than the TV's (tvNative).
func remoteUI() bool { return (tvRemote.Load() || tvMode()) && !tvNative() }

// remoteLook is how the focus shows in p.
func remoteLook(p *pal) ui.SpatialLook {
	ground, lift, inset := float32(.09), float32(0), float32(0)
	// As flat, but the theme is made before the window has a size.
	if !p.console && !p.brackets() { // around cards, with corners as theirs
		lift, inset = p.r(radiusPad), 5
		if p.dark { // and not the cards' own tone, which is lighter than the page
			ground = .18
		}
	}
	return ui.SpatialLook{
		LiftRadius: lift, LiftInset: inset,
		Plate: p.ink, PlateText: p.paper, Page: p.paper, Ink: p.ink,
		Lift: p.paper.Mix(p.ink, ground), Radius: p.r(9), Around: .38, Inside: .5,
	}
}

// remoteRegion makes el a part of its page for a remote.
func remoteRegion(el ui.Element, r ui.FocusRegion) ui.Element {
	if remoteUI() {
		el.FocusRegion(r)
	}
	return el
}

// remoteBlock makes what body adds to a page's column one part of it, with
// the room the column has left; back folds up what is open in it, if
// anything is.
func remoteBlock(back func() bool, body func()) {
	if !remoteUI() {
		body()
		return
	}
	remoteRegion(ui.Column(), ui.FocusRegion{Back: back}).Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(body)
}

// remoteCell makes el cell id of the board a part of the page: OK opens
// it, or goes into the hero, whose buttons are there on the board.
func (u *UI) remoteCell(el ui.Element, id string) {
	h := &u.home
	remoteRegion(el, ui.FocusRegion{Open: func() bool {
		x := h.x.Peek()
		return x != id && (x != "" || id != "hero")
	}})
}

// remoteRest is how long the focus stays on an item of a list before what
// it names shows beside it: passing over one builds nothing.
const remoteRest = 220 * time.Millisecond

// remoteFollows has show run as the remote's focus rests on el.
func remoteFollows(el ui.Element, show func()) ui.Element {
	if !remoteUI() {
		return el
	}
	c := ui.Current()
	ui.Watch(el.Focused, func(on, _ bool) {
		if on {
			c.After(remoteRest, func() {
				if el.Valid() && ui.Untrack(el.Focused) {
					show()
				}
			})
		}
	})
	return el
}

// remoteOrder is a list as it shows while a row of it is moved: kind names
// the list, name the row, ids the order.
type remoteOrder struct {
	kind, name string
	ids        []string
}

// remoteMoves lets a remote move el, row id of list kind, called name:
// ids are the rows it goes among, and place gives id the place of to once
// it is put down. Until then only the list shows it (remoteSorted).
func (u *UI) remoteMoves(el ui.Element, kind, id, name string, ids func() []string, place func(to string)) {
	if !remoteUI() {
		return
	}
	el.OnFocusMove(func() *ui.FocusMove {
		was := slices.Clone(ui.Untrack(ids))
		from := slices.Index(was, id)
		if from < 0 || len(was) < 2 {
			return nil
		}
		at := from
		show := func() {
			o := slices.Delete(slices.Clone(was), from, from+1)
			u.remoteOrder.Set(&remoteOrder{kind, name, slices.Insert(o, at, id)})
		}
		show()
		return &ui.FocusMove{
			Step: func(by int) bool {
				if at+by < 0 || at+by >= len(was) {
					return false
				}
				at += by
				show()
				return true
			},
			End: func(keep bool) {
				if keep && at != from {
					place(was[at])
				}
				u.remoteOrder.Set(nil)
			},
		}
	})
}

// remoteSorted is list in the order it shows: while a row of list kind is
// moved, the rows it goes among are in their order, in the places they
// had.
func remoteSorted[T any](u *UI, kind string, list []T, id func(T) string) []T {
	o := u.remoteOrder.Get()
	if o == nil || o.kind != kind {
		return list
	}
	by := map[string]T{}
	for _, v := range list {
		by[id(v)] = v
	}
	var ids []string
	for _, i := range o.ids {
		if _, ok := by[i]; ok {
			ids = append(ids, i)
		}
	}
	out := slices.Clone(list)
	n := 0
	for i, v := range out {
		if n < len(ids) && slices.Contains(ids, id(v)) {
			out[i] = by[ids[n]]
			n++
		}
	}
	return out
}

// remoteSkips hides el, a way to close what Back closes.
func remoteSkips(el ui.Element) ui.Element {
	if remoteUI() {
		el.Disabled(true).Style(style.Opacity(0))
	}
	return el
}

// remoteHint says, while a row is moved, what the remote's keys do.
func (u *UI) remoteHint(p *pal) {
	ui.Show(func() bool { return u.remoteOrder.Get() != nil }, func() {
		ui.Row().Key("remote-hint").Style(style.Position(style.Absolute), style.Right(24), style.Bottom(18), style.ZIndex(5), style.Gap(16),
			style.Padding(9, 16), style.Radius(p.r(radiusCard)), style.Background(p.paper.Mix(p.ink, .16))).IgnoreInput(true).Role(ui.RoleStatus).Children(func() {
			for _, w := range [][2]string{{"↑↓", i18n.T("移动", "Move")}, {"OK", i18n.T("放下", "Put down")}, {i18n.T("返回", "Back"), i18n.T("取消", "Cancel")}} {
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Text(w[0]).Style(style.FontSize(textBody), style.FontWeight(700), style.TextColor(p.ink))
					ui.Text(w[1]).Style(style.FontSize(textBody), style.TextColor(p.ink2))
				})
			}
		})
	})
}
