package main

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/oboo/moho/internal/i18n"
)

// phoneFilterSheet is the phone's filter: a bottom sheet of accordion
// sections, one for each thing the list can be narrowed by (a dimension).
// A section's head says the dimension and what is chosen in it (「状态 ·
// 活跃」, 「出口 · 已选 2」); a tap opens it to its options, rows of 44pt
// with a checkbox (or a radio, for a dimension of one value), and closes
// the one open before. A dimension may offer 排除: its values chosen are
// then left out. The foot is always in sight: 重置, which puts every
// dimension back, and 确定 (n), n what the choice would keep, which hands
// it to Apply and closes. Dragging the sheet away, a tap outside it or
// back leave what was applied as it was.
//
// It is shared: the activity page's filter and the providers' 全部状态
// use it. spec is read as the sheet opens, untracked; the sheet keeps its
// own draft from then, out of Cur, and makes it anew each time it opens.
// Its height is set as it opens, to what it holds then: mobile.Sheet's
// detents hold while it is up, so a section opened later scrolls in it.
func phoneFilterSheet(p *pal, open *ui.Signal[bool], spec func() phoneFilterSpec) {
	c := ui.Current()
	at, was := float32(0), false
	detent := func() float32 {
		o := open.Get()
		if o && !was || at == 0 {
			at = ui.Untrack(func() float32 {
				sp := spec()
				return phoneFilterHeight(c.Size().Get().Height, c.SafeArea().Get(), sp, phoneFilterOpening(sp, sp.Cur))
			})
		}
		was = o
		return at
	}
	ui.DynamicOn(detent, func(d float32) {
		mobile.Sheet(open, mobile.SheetOptions{Detents: []float32{d}, Background: p.sheet, Label: ui.Untrack(spec).Title}, func() {
			sp := ui.Untrack(spec)
			draft := sp.Cur.clone()
			st := &phoneFilterState{
				spec:     sp,
				draft:    ui.NewSignalFunc(draft, nil),
				expanded: ui.NewSignal(phoneFilterOpening(sp, draft)),
				q:        ui.NewSignal(""),
			}
			// The count is the caller's to make, and may cost: made again
			// as the draft changes, or what it counts.
			n := func() int { return -1 }
			if sp.Count != nil {
				n = ui.NewMemo(func() int { return sp.Count(st.draft.Get().clone()) }).Get
			}
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.MinHeight(40), style.Padding(0, phoneX, 6, phoneX), style.NoShrink(true)).Children(func() {
					p.word(sp.Title).Style(style.FontSize(phoneTextHead), style.FontWeight(600), style.TextColor(p.ink), style.Grow(1), style.MinWidth(0), style.NoWrap(true), style.Ellipsis("…"))
				})
				ui.ScrollView().Key("pf-body").Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
					ui.Column().Key("pf-measure").Style(style.NoShrink(true), style.Padding(0, 0, phoneFilterBodyPad, 0)).Children(func() {
						for i, d := range sp.Dims { // fixed while it is open
							phoneFilterSection(p, st, d, i > 0)
						}
					})
				})
				phoneFilterFoot(p, open, st, n)
			})
		})
	})
}

// phoneFilterOpening is the section open as the sheet opens on draft: the
// one asked for, or the first with a choice, or the first.
func phoneFilterOpening(spec phoneFilterSpec, draft phoneFilterPicks) string {
	if spec.Expand != "" {
		return spec.Expand
	}
	for _, d := range spec.Dims {
		if !spec.isDefault(d, draft[d.ID]) {
			return d.ID
		}
	}
	if len(spec.Dims) > 0 {
		return spec.Dims[0].ID
	}
	return ""
}

// phoneFilterSpec is what phoneFilterSheet shows and does.
type phoneFilterSpec struct {
	Title string
	Dims  []phoneFilterDim
	// Cur is what is applied now, by dimension ID; a dimension missing
	// from it has nothing chosen (a Single one, its Default).
	Cur phoneFilterPicks
	// Expand, if set, is the section open when the sheet opens, as a chip
	// of one condition opening its own dimension.
	Expand string
	// Count, if set, is how many the picks would keep: 确定's number. It
	// is followed: the signals it reads make it count again. Unit follows
	// it (「个」, 「行」), "" for none.
	Count func(phoneFilterPicks) int
	Unit  string
	// Apply takes the picks on 确定; the sheet then closes.
	Apply func(phoneFilterPicks)
}

// phoneFilterDim is one dimension: its options, and how they are chosen.
type phoneFilterDim struct {
	ID, Title string
	Opts      []phoneFilterOpt
	// Single makes it one value at a time, chosen by a radio, with Default
	// what 重置 puts back (a status: 活跃 of 活跃 / 已关闭 / …/ 全部).
	// Otherwise any of its values, or none, which is all.
	Single  bool
	Default string
	// Exclude offers 排除: the values chosen are left out, not kept.
	Exclude bool
}

// phoneFilterOpt is an option: its value, its words, and how many have it
// (Count < 0: no number).
type phoneFilterOpt struct {
	ID, Label string
	Count     int
}

// phoneFilterPick is what is chosen in a dimension.
type phoneFilterPick struct {
	Values  []string
	Exclude bool
}

// phoneFilterPicks are the picks by dimension ID.
type phoneFilterPicks map[string]phoneFilterPick

func (m phoneFilterPicks) clone() phoneFilterPicks {
	out := phoneFilterPicks{}
	for k, v := range m {
		out[k] = phoneFilterPick{Values: slices.Clone(v.Values), Exclude: v.Exclude}
	}
	return out
}

func (m phoneFilterPicks) sig() string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		v := m[k]
		fmt.Fprintf(&b, "%s=%v%v;", k, v.Exclude, v.Values)
	}
	return b.String()
}

// One returns the value of a Single dimension, or def.
func (m phoneFilterPicks) One(id, def string) string {
	if v := m[id].Values; len(v) > 0 {
		return v[0]
	}
	return def
}

func (s phoneFilterSpec) isDefault(d phoneFilterDim, pk phoneFilterPick) bool {
	if d.Single {
		return len(pk.Values) == 0 || pk.Values[0] == d.Default
	}
	return len(pk.Values) == 0
}

// phoneFilterState is an open sheet's: the spec it opened with, the draft
// of picks, the section open and its search.
type phoneFilterState struct {
	spec     phoneFilterSpec
	draft    *ui.Signal[phoneFilterPicks]
	expanded *ui.Signal[string]
	q        *ui.Signal[string]
}

// pick is the draft's pick in dimension id, followed.
func (st *phoneFilterState) pick(id string) phoneFilterPick { return st.draft.Get()[id] }

// setPick changes the draft's pick in dimension id.
func (st *phoneFilterState) setPick(id string, fn func(pk phoneFilterPick) phoneFilterPick) {
	st.draft.Update(func(m phoneFilterPicks) phoneFilterPicks {
		m = m.clone()
		m[id] = fn(m[id])
		return m
	})
}

// The sheet's measures around its sections: the grabber, the title's row,
// the foot (10 + 48 + 6), and the space under the last section.
const (
	phoneFilterGrabH   = 17
	phoneFilterTitleH  = 46
	phoneFilterFootH   = 64
	phoneFilterBodyPad = 12
)

// phoneFilterHeight is the sheet's detent in a window h high with the
// insets safe: as tall as what it holds with section expanded open, the
// sections' heads and its rows, its foot and the safe area (the
// keyboard's too), and no taller than phoneSheetMax.
func phoneFilterHeight(h float32, safe ui.Insets, spec phoneFilterSpec, expanded string) float32 {
	if h <= 0 {
		return .6
	}
	body := float32(phoneFilterBodyPad)
	for i, d := range spec.Dims {
		body += 52
		if i > 0 {
			body++
		}
		if d.ID != expanded {
			continue
		}
		body += float32(len(d.Opts))*phoneTap + 10
		if d.Exclude {
			body += 44
		}
		if len(d.Opts) > phoneFilterSearchAt {
			body += 48
		}
	}
	want := (phoneFilterGrabH + phoneFilterTitleH + body + phoneFilterFootH + safe.Bottom) / h
	return min(phoneSheetMax(h, safe.Top), want)
}

// phoneFilterSearchAt is how many options a section has before it has a
// search of its own.
const phoneFilterSearchAt = 12

// phoneFilterSection is a dimension's section: its head, and when open its
// 包含 / 排除, its search and its rows.
func phoneFilterSection(p *pal, st *phoneFilterState, d phoneFilterDim, rule bool) {
	pk := func() phoneFilterPick { return st.pick(d.ID) }
	open := func() bool { return st.expanded.Get() == d.ID }
	summary := func() string { return phoneFilterSummary(d, pk()) }
	chosen := func() bool { return !st.spec.isDefault(d, pk()) }
	top := float32(0)
	if rule {
		top = 1
	}
	ui.Column().Key(d.ID).Style(style.BorderColor(p.hair2), style.BorderWidth(top, 0, 0, 0)).Children(func() {
		// The head: the dimension, what is chosen, the chevron.
		ui.ButtonBase().Key("head").Style(style.Direction(style.Horizontal), style.Gap(8), style.Align(style.Center), style.MinHeight(52), style.Padding(0, phoneX),
			style.Pressed(style.Background(p.hair2))).
			Label(func() string { return d.Title + " · " + summary() }).Expanded(open).
			OnClick(func() {
				if ui.Untrack(open) {
					st.expanded.Set("")
				} else {
					st.expanded.Set(d.ID)
					st.q.Set("")
				}
			}).
			Children(func() {
				p.word(d.Title).Style(style.FontSize(phoneTextBody), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true), style.NoShrink(true))
				p.wordOf(summary).Style(style.FontSize(phoneTextNote), style.FontWeight(400), style.TextColor(p.faint), style.NoWrap(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0), style.TextAlign(style.End),
					style.When(chosen, style.FontWeight(600), style.TextColor(p.ink2)))
				chevron(p.mute, open)
			})
		ui.Show(open, func() {
			ui.Column().Key("body").Style(style.Padding(0, 0, 10, 0), style.Overflow(style.Clip),
				style.Enter(style.Collapse(true), style.Opacity(0)),
				ui.Animate(&ui.Transition{Animation: motionShort, Height: true, Opacity: true})).
				Children(func() { phoneFilterBody(p, st, d, pk) })
		})
	})
}

// phoneFilterBody is an open section's: 包含 / 排除, its search, its rows
// and 清除这一项.
func phoneFilterBody(p *pal, st *phoneFilterState, d phoneFilterDim, pk func() phoneFilterPick) {
	if d.Exclude {
		phoneFilterMode(p, st, d)
	}
	search := len(d.Opts) > phoneFilterSearchAt
	if search {
		ui.Row().Style(style.Padding(2, phoneX, 6, phoneX)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.MinHeight(40), style.Padding(0, 12), style.Radius(p.r(radiusCard)), style.Background(p.paper2), style.Grow(1)).Children(func() {
				ui.Icon(actSearchIcon).Style(style.Width(17), style.Height(17), style.NoShrink(true), style.TextColor(p.mute)).AccessHidden(true)
				ui.TextInput(st.q).
					Placeholder(fmt.Sprintf(i18n.T("在 %d 个里找", "Find among %d"), len(d.Opts))).Key("q").Style(style.Grow(1), style.FontSize(phoneTextBody), style.TextColor(p.ink)).
					Label(i18n.T("搜索", "Search") + " " + d.Title)
			})
		})
	}
	// The options the search finds, and those chosen whatever it says.
	shown := func() []phoneFilterOpt {
		q := strings.ToLower(strings.TrimSpace(st.q.Get()))
		if !search || q == "" {
			return d.Opts
		}
		vals := pk().Values
		var kept []phoneFilterOpt
		for _, o := range d.Opts {
			if strings.Contains(strings.ToLower(o.Label), q) || slices.Contains(vals, o.ID) {
				kept = append(kept, o)
			}
		}
		return kept
	}
	ui.Show(func() bool { return len(shown()) == 0 }, func() {
		ui.Text(i18n.T("没有可选的", "Nothing to choose")).Style(style.FontSize(phoneTextNote), style.TextColor(p.faint), style.Padding(8, phoneX))
	})
	ui.For(shown, func(o phoneFilterOpt) string { return o.ID }, func(o phoneFilterOpt) {
		phoneFilterRow(p, st, d, o)
	})
	if !d.Single {
		ui.Show(func() bool { return len(pk().Values) > 0 }, func() {
			ui.Row().Style(style.Padding(4, phoneX, 0, phoneX)).Children(func() {
				ui.ButtonBase().Key("clear").Style(style.MinHeight(ctlTouch), style.Padding(0, 2), style.Align(style.Center)).
					Label(i18n.T("清除", "Clear") + " " + d.Title).
					OnClick(func() { st.setPick(d.ID, func(phoneFilterPick) phoneFilterPick { return phoneFilterPick{} }) }).
					Children(func() {
						p.word(i18n.T("清除这一项", "Clear this")).Style(style.FontSize(phoneTextNote), style.FontWeight(600), style.TextColor(p.mute), style.Underline(true))
					})
			})
		})
	}
}

// phoneFilterSummary is a section head's right side: the choice of a
// Single dimension, 已选 n or 排除 n, or 全部.
func phoneFilterSummary(d phoneFilterDim, pk phoneFilterPick) string {
	label := func(id string) string {
		for _, o := range d.Opts {
			if o.ID == id {
				return o.Label
			}
		}
		return id
	}
	if d.Single {
		v := d.Default
		if len(pk.Values) > 0 {
			v = pk.Values[0]
		}
		return label(v)
	}
	switch n := len(pk.Values); {
	case n == 0:
		return i18n.T("全部", "All")
	case n == 1 && !pk.Exclude:
		return label(pk.Values[0])
	case pk.Exclude:
		return fmt.Sprintf(i18n.T("排除 %d", "Leaving out %d"), n)
	default:
		return fmt.Sprintf(i18n.T("已选 %d", "%d chosen"), n)
	}
}

// phoneFilterMode is 包含 / 排除, a dimension's choice turned about.
func phoneFilterMode(p *pal, st *phoneFilterState, d phoneFilterDim) {
	// The track's face is as tall as before, its segments' 3 in from it;
	// it and they take a finger's height (touchFace), the room around it
	// taken in by as much.
	ui.Row().Style(style.Gap(4), style.Padding(0, phoneX, 6, phoneX)).Children(func() {
		track := ui.Row().Style(style.Gap(2), style.Padding(0, 3))
		touchFace(track, ctlTouchFace+6, p.paper2, style.Transparent, 0, p.r(10))
		track.Children(func() {
			for _, ex := range []bool{false, true} {
				word := i18n.T("只看选中的", "Only these")
				if ex {
					word = i18n.T("排除选中的", "All but these")
				}
				on := func() bool { return st.pick(d.ID).Exclude == ex }
				b := ui.ButtonBase().Key(fmt.Sprint("mode:", ex)).Style(style.Padding(0, 12), style.Align(style.Center), style.Justify(style.Center), style.Height(ctlTouch)).
					Checked(on).Label(word).
					OnClick(func() {
						st.setPick(d.ID, func(pk phoneFilterPick) phoneFilterPick { pk.Exclude = ex; return pk })
					})
				// touchFace's face, filled while on: drawn, so followed by hand.
				rad := p.r(8)
				b.Draw(func(pt *ui.Painter, r ui.Rect) {
					if !ui.Untrack(on) {
						return
					}
					h := float32(ctlTouchFace)
					pt.Fill(ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}, p.paper, min(rad, h/2))
				})
				repaintOn(b, on)
				b.Children(func() {
					p.word(word).Style(style.FontSize(phoneTextMeta), style.FontWeight(600), style.TextColor(p.mute), style.NoWrap(true), style.When(on, style.TextColor(p.ink)))
				})
			}
		})
	})
}

// phoneFilterRow is an option: its box (or radio), its words, its count.
func phoneFilterRow(p *pal, st *phoneFilterState, d phoneFilterDim, o phoneFilterOpt) {
	on := func() bool {
		pk := st.pick(d.ID)
		if d.Single && len(pk.Values) == 0 {
			return o.ID == d.Default
		}
		return slices.Contains(pk.Values, o.ID)
	}
	mark := func() style.Color {
		if !d.Single && st.pick(d.ID).Exclude {
			return p.signal // what is left out is marked as such
		}
		return p.ink
	}
	ui.ButtonBase().Style(style.Direction(style.Horizontal), style.Gap(12), style.Align(style.Center), style.MinHeight(phoneTap), style.Padding(0, phoneX),
		style.Pressed(style.Background(p.hair2))).Checked(on).Label(o.Label).
		OnClick(func() {
			st.setPick(d.ID, func(pk phoneFilterPick) phoneFilterPick {
				switch {
				case d.Single:
					pk.Values = []string{o.ID}
				case slices.Contains(pk.Values, o.ID):
					pk.Values = slices.DeleteFunc(slices.Clone(pk.Values), func(v string) bool { return v == o.ID })
				default:
					pk.Values = append(slices.Clone(pk.Values), o.ID)
				}
				return pk
			})
		}).
		Children(func() {
			phoneFilterMark(p, on, d.Single, mark)
			p.lab(ui.Text(o.Label)).Style(style.FontSize(phoneTextBody), style.FontWeight(400), style.TextColor(p.ink2), style.Grow(1), style.MinWidth(0), style.NoWrap(true), style.Ellipsis("…"),
				style.When(on, style.FontWeight(600), style.TextColor(p.ink)))
			if o.Count >= 0 {
				ui.Text(strconv.Itoa(o.Count)).Style(style.FontSize(phoneTextMeta), style.FontFeatures("tnum"), style.TextColor(p.faint), style.NoShrink(true))
			}
		})
}

// phoneFilterMark is a checkbox, or a radio for a Single dimension, in col
// while on; both followed.
func phoneFilterMark(p *pal, on func() bool, radio bool, col func() style.Color) {
	edge := func() style.Color {
		if on() {
			return col()
		}
		return p.hair
	}
	tr := colorsFade()
	if radio {
		ui.Box().Style(style.Width(22), style.Height(22), style.Radius(radiusPill), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center), style.BorderWidth(1.6), style.BorderColor(edge), tr).AccessHidden(true).Children(func() {
			ui.Show(on, func() {
				ui.Box().Style(style.Width(11), style.Height(11), style.Radius(radiusPill), style.Background(col))
			})
		})
		return
	}
	ui.Box().Style(style.Width(22), style.Height(22), style.Radius(p.r(radiusInner)), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center), style.BorderWidth(1.6), style.BorderColor(edge), tr,
		style.Background(func() style.Color {
			if on() {
				return col()
			}
			return style.Transparent
		})).AccessHidden(true).Children(func() {
		ui.Show(on, func() {
			ui.Text("✓").Style(style.FontSize(phoneTextNote), style.FontWeight(600), style.TextColor(p.paper))
		})
	})
}

// phoneFilterFoot is 重置 and 确定 (n), in sight whatever is open; n is
// what the draft would keep, -1 for no number.
func phoneFilterFoot(p *pal, open *ui.Signal[bool], st *phoneFilterState, n func() int) {
	sp := st.spec
	chosen := func() bool {
		draft := st.draft.Get()
		for _, d := range sp.Dims {
			if !sp.isDefault(d, draft[d.ID]) {
				return true
			}
		}
		return false
	}
	ui.Row().Key("pf-foot").Style(style.Gap(10), style.Padding(10, phoneX, 6, phoneX), style.BorderColor(p.hair2), style.NoShrink(true), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.ButtonBase().Key("pf-reset").Style(style.Grow(1), style.Basis(0), style.Height(48), style.Radius(p.r(radiusPanel)), style.Background(p.paper2), style.Align(style.Center), style.Justify(style.Center),
			style.When(func() bool { return !chosen() }, style.Opacity(.5))).
			Label(i18n.T("重置", "Reset")).Disabled(func() bool { return !chosen() }).
			OnClick(func() {
				st.draft.Set(phoneFilterPicks{})
				st.q.Set("")
			}).
			Children(func() {
				p.word(i18n.T("重置", "Reset")).Style(style.FontSize(phoneTextBody), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
			})
		word := func() string {
			if k := n(); k >= 0 {
				return fmt.Sprintf(i18n.T("确定（%d%s）", "Apply (%d%s)"), k, sp.Unit)
			}
			return i18n.T("确定", "Apply")
		}
		ui.ButtonBase().Key("pf-done").Style(style.Grow(2), style.Basis(0), style.Height(48), style.Radius(p.r(radiusPanel)), style.Background(p.accent), style.Align(style.Center), style.Justify(style.Center),
			style.Pressed(style.Opacity(.85))).
			Label(i18n.T("确定", "Apply")).OnClick(func() {
			if sp.Apply != nil {
				sp.Apply(st.draft.Peek().clone())
			}
			open.Set(false)
		}).
			Children(func() {
				p.wordOf(word).Style(style.FontSize(phoneTextBody), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(p.onAccent), style.NoWrap(true))
			})
	})
}
