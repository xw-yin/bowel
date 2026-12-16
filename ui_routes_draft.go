package main

// A route group's nodes, changed as a draft (#460). Which nodes a group
// may use is in the core's config: its regions, sources and picked nodes
// in 自动最快, and the list of 顺序选择. Each change of one reloaded the
// config, and a reload closes every connection through a subscription's
// node, in every group: building a list of five nodes dropped everyone's
// connections five times. So these changes are kept here, on the page,
// until 应用 puts them in the settings in one change, with one reload;
// 放弃 forgets them.
//
// Only these are drafted. What reloads nothing stays at once (a node
// chosen, 自动最快 and 选定节点, the name, choosing by download), and so
// does every other change that does reload (直接连接, the exit lock, the
// rules, the groups themselves).
//
// A draft is the group's policy as it was when the draft began and as the
// page now shows it. Only what differs between the two is the draft's, so
// a change made meanwhile, here at once or from the CLI or MCP, stays:
// 应用 puts the draft's fields on the policy there is then. A draft that
// no longer differs from the settings is gone, and so is one whose group
// is. Drafts last as long as the window's UI: leaving a group keeps its
// draft, which the list of groups marks, and quitting forgets it, as
// nothing was applied.

import (
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// policyDraft is the unapplied changes to one group's nodes: its policy
// when they began, and with them.
type policyDraft struct {
	base, cur routes.Policy
}

func clonePolicy(q routes.Policy) routes.Policy {
	q.Regions, q.Providers = slices.Clone(q.Regions), slices.Clone(q.Providers)
	q.Nodes, q.Order = slices.Clone(q.Nodes), slices.Clone(q.Order)
	return q
}

// sameSet says whether a and b hold the same names, in any order: a node
// unticked and ticked again is the range it was.
func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, v := range a {
		if !slices.Contains(b, v) {
			return false
		}
	}
	return true
}

// draftsMode says whether the draft from base to cur switches the group to
// 顺序选择 for the first time, the one change of strategy that is the
// config's (coreView).
func draftsMode(base, cur routes.Policy) bool {
	return cur.Mode == routes.ModeOrder && base.Mode != routes.ModeOrder
}

// draftOnto is policy saved with the changes from base to cur: the fields
// a draft is of, each only if the draft changed it. All else is saved's.
func draftOnto(saved, base, cur routes.Policy) routes.Policy {
	q := clonePolicy(saved)
	if !sameSet(base.Regions, cur.Regions) {
		q.Regions = slices.Clone(cur.Regions)
	}
	if !sameSet(base.Providers, cur.Providers) || base.ExceptProviders != cur.ExceptProviders {
		q.Providers, q.ExceptProviders = slices.Clone(cur.Providers), cur.ExceptProviders
	}
	if !sameSet(base.Nodes, cur.Nodes) || base.ExceptNodes != cur.ExceptNodes {
		q.Nodes, q.ExceptNodes = slices.Clone(cur.Nodes), cur.ExceptNodes
	}
	if !slices.Equal(base.Order, cur.Order) {
		q.Order = slices.Clone(cur.Order)
	}
	if draftsMode(base, cur) {
		q.Mode = routes.ModeOrder
	}
	return q
}

// draftSame says whether a and b are alike in all a draft can change.
func draftSame(a, b routes.Policy) bool {
	mode := func(q routes.Policy) string {
		if q.Mode == "" {
			return routes.ModeAuto
		}
		return q.Mode
	}
	return mode(a) == mode(b) && slices.Equal(a.Order, b.Order) &&
		sameSet(a.Regions, b.Regions) &&
		sameSet(a.Providers, b.Providers) && a.ExceptProviders == b.ExceptProviders &&
		sameSet(a.Nodes, b.Nodes) && a.ExceptNodes == b.ExceptNodes
}

// savedPolicy is route rid's policy as the settings have it, a draft
// aside: what is in effect. Read in a binding, it follows them.
func (u *UI) savedPolicy(rid string) routes.Policy {
	q := u.shownSettings().Routing.Policy(rid)
	if q.Mode == "" {
		q.Mode = routes.ModeAuto
	}
	return q
}

// draft is group rid's unapplied changes, nil if it has none: one that the
// settings have caught up with, or whose group is gone, is none, and is
// dropped by the next change of the drafts (setDraft). Read in a binding,
// it follows the drafts and the settings.
func (u *UI) draft(rid string) *policyDraft {
	d := u.routes.drafts.Get()[rid]
	if d == nil || u.staleDraft(rid, d) {
		return nil
	}
	return d
}

// draftNow is draft, read once.
func (u *UI) draftNow(rid string) *policyDraft {
	return ui.Untrack(func() *policyDraft { return u.draft(rid) })
}

// staleDraft says whether d, group rid's draft, is no draft: the settings
// have what it changes, or the group is gone.
func (u *UI) staleDraft(rid string, d *policyDraft) bool {
	saved := u.savedPolicy(rid)
	return !slices.Contains(u.shownSettings().Routing.GroupOrder(), rid) || draftSame(draftOnto(saved, d.base, d.cur), saved)
}

// setDraft makes d group rid's draft, or, nil, forgets the group's. The
// map is made anew, without the drafts that are none any more.
func (u *UI) setDraft(rid string, d *policyDraft) {
	next := map[string]*policyDraft{}
	for id, o := range u.routes.drafts.Peek() {
		if id != rid && !ui.Untrack(func() bool { return u.staleDraft(id, o) }) {
			next[id] = o
		}
	}
	if d != nil && !ui.Untrack(func() bool { return u.staleDraft(rid, d) }) {
		next[rid] = d
	}
	u.routes.drafts.Set(next)
}

// drafted says whether group rid has changes that are not applied. Read in
// a binding, it follows them.
func (u *UI) drafted(rid string) bool { return u.draft(rid) != nil }

// draftPolicy changes group rid's nodes in its draft, which begins here if
// there is none. Nothing reaches the settings or the core until applyDraft.
func (u *UI) draftPolicy(rid string, fn func(*routes.Policy)) {
	saved := ui.Untrack(func() routes.Policy { return u.savedPolicy(rid) })
	var d *policyDraft
	if old := u.draftNow(rid); old == nil {
		d = &policyDraft{base: clonePolicy(saved), cur: clonePolicy(saved)}
	} else {
		// From the policy there is now: what changed under the draft is
		// no longer the draft's to put back.
		d = &policyDraft{base: clonePolicy(saved), cur: draftOnto(saved, old.base, old.cur)}
	}
	fn(&d.cur)
	u.setDraft(rid, d) // none if this took the last change back
}

// undraft takes back part of group rid's draft: fn is given the policy the
// draft began from and the draft's, to make the second as the first where
// it should no longer differ.
func (u *UI) undraft(rid string, fn func(base routes.Policy, cur *routes.Policy)) {
	if old := u.draftNow(rid); old != nil {
		d := &policyDraft{base: clonePolicy(old.base), cur: clonePolicy(old.cur)}
		fn(d.base, &d.cur)
		u.setDraft(rid, d)
	}
}

// undraftMode takes the first switch to 顺序选择 out of group rid's draft:
// another strategy was chosen. The list it began with goes too while it is
// only the node it was seeded with; a longer one stays, unapplied.
func (u *UI) undraftMode(rid string) {
	u.undraft(rid, func(base routes.Policy, cur *routes.Policy) {
		cur.Mode = base.Mode
		if len(base.Order) == 0 && len(cur.Order) <= 1 {
			cur.Order = nil
		}
	})
}

// undraftScope takes 自动最快's range out of group rid's draft: something
// set the range at once (改用全部节点自动).
func (u *UI) undraftScope(rid string) {
	u.undraft(rid, func(base routes.Policy, cur *routes.Policy) {
		cur.Mode = base.Mode
		cur.Regions = slices.Clone(base.Regions)
		cur.Providers, cur.ExceptProviders = slices.Clone(base.Providers), base.ExceptProviders
		cur.Nodes, cur.ExceptNodes = slices.Clone(base.Nodes), base.ExceptNodes
	})
}

// discardDraft forgets group rid's unapplied changes.
func (u *UI) discardDraft(rid string) { u.setDraft(rid, nil) }

// applyDraft puts group rid's draft in the settings, in one change: the
// one reload of the core's config. The draft's fields go on the policy
// the settings have when the change is made, which may be newer than the
// one the page shows. If the change fails, the draft is back. It is
// changeRouting, but for that.
func (u *UI) applyDraft(rid string) {
	d := u.draftNow(rid)
	if d == nil {
		if u.routes.drafts.Peek()[rid] != nil { // one that is none any more: forgotten
			u.setDraft(rid, nil)
		}
		return
	}
	base, cur := clonePolicy(d.base), clonePolicy(d.cur)
	u.setDraft(rid, nil)
	fn := func(s *settings.Settings) {
		s.Routing.ChangePolicy(rid, func(q *routes.Policy) { *q = draftOnto(*q, base, cur) })
	}
	next := u.settingsNow().Clone()
	fn(&next)
	u.over.Set(&next)
	u.overSeq++
	if u.app == nil {
		return
	}
	seq := u.overSeq
	go func() {
		err := u.app.updateSettings(fn)
		saved := u.app.settings.Get()
		u.win.Update(func() {
			u.snap.Update(func(s *Snapshot) { s.Settings = saved })
			if u.overSeq == seq {
				u.over.Set(nil)
			}
			if err != nil {
				u.toasts.Update(func(m []string) []string { return append(m, err.Error()) })
				if u.routes.drafts.Peek()[rid] == nil { // not over a draft begun since
					u.setDraft(rid, &policyDraft{base: base, cur: cur})
				}
			}
		})
	}()
}

// draftCost is what applying a draft does, said before it is pressed.
func draftCost() string {
	return i18n.T("应用时会重新加载一次内核配置，所有经过代理节点的连接会断开一次，其他路由组的也一样。",
		"Applying reloads the core's config once, which drops every connection through a proxy node once, in the other route groups too.")
}

// draftButtons are 放弃 and 应用, h high.
func (u *UI) draftButtons(p *pal, rid string, h float32) {
	button(p, i18n.T("放弃更改", "Discard"), ctlPlain, h).Key("discard").Style(style.NoShrink(true)).
		Tooltip(i18n.T("放弃这些更改，回到正在生效的设置", "Drop these changes and go back to what is in effect")).
		OnClick(func() { u.discardDraft(rid) })
	button(p, i18n.T("应用更改", "Apply"), ctlPrimary, h).Key("apply").Style(style.NoShrink(true)).
		Tooltip(i18n.T("应用这些更改：经过代理节点的连接会断开一次", "Apply these changes: connections through proxy nodes are dropped once")).
		OnClick(func() { u.applyDraft(rid) })
}

// draftActions is at the end of a group's tabs on a desktop while its
// nodes have changes that are not applied. The tabs' row is as high
// without it, so the nodes don't move from under the pointer as the first
// change is made.
func (u *UI) draftActions(p *pal, rid string) {
	ui.Show(u.drafting(rid), func() {
		ui.Row().Key("draft:"+rid).Style(style.Gap(space2), style.Align(style.Center), style.AlignSelf(style.Start), style.Shrink(1), style.MinWidth(0)).Children(func() {
			ui.Text(i18n.T("应用后，连接会断开一次", "Applying drops connections once")).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.SingleLine(true), style.Shrink(1), style.MinWidth(0)).Tooltip(draftCost())
			u.draftButtons(p, rid, ctlS)
		})
	})
}

// draftBar is the same on a phone, under the group's nodes: what applying
// costs, and 放弃 and 应用. Both are buttons, reached and pressed from the
// keyboard or a remote as any other.
func (u *UI) draftBar(p *pal, rid string) {
	ui.Show(u.drafting(rid), func() {
		ui.Row().Key("draft:"+rid).Style(style.NoShrink(true), style.Gap(space3), style.Padding(space3, paneX), style.Align(style.Center), style.Background(p.sheet), style.BorderColor(p.hair), ruleT(p)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(i18n.T("节点的更改还没有应用", "Node changes not applied yet")).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.ink))
				ui.Text(draftCost()).
					Style(style.FontSize(textMeta), style.TextColor(p.mute))
			})
			u.draftButtons(p, rid, ctlM)
		})
	})
}

// draftMark is beside a group's name in the list while it has changes
// that are not applied.
func (u *UI) draftMark(p *pal, rid string) {
	ui.Show(u.drafting(rid), func() {
		ui.Text(i18n.T("未应用", "Unapplied")).Key("draft-mark").Style(style.FontSize(textLabel), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true), style.NoShrink(true), style.Padding(1, 5), style.Radius(p.r(radiusTag)), style.Background(p.warn.Alpha(.22))).
			Tooltip(i18n.T("这个路由组的节点有更改还没有应用，打开它来应用或放弃", "This group's nodes have changes not applied yet: open it to apply or discard them"))
	})
}

// orderDrag is a node of a group's order being dragged to another's place.
type orderDrag struct{ rid, node string }

// sortsOrder makes row b, node name of group rid's order, the place of a
// node of that order dragged to it. mark, called among the row's children,
// draws the edge the dragged node would come in at. order is the order as
// the row is made.
func (u *UI) sortsOrder(p *pal, b ui.Element, rid, name string, order []string) (mark func()) {
	sortsByKey(b, func(by int) { u.shiftOrder(rid, name, by) })
	return sortsRow(p, b, func(d orderDrag) bool { return d.rid == rid && d.node != name },
		func(d orderDrag) bool { return slices.Index(order, d.node) < slices.Index(order, name) },
		func(d orderDrag) { u.draftPolicy(rid, func(q *routes.Policy) { q.MoveOrder(d.node, name) }) })
}

// orderGrip is the handle row b of group rid's order is dragged by: the
// row's left edge, as a group's (groupGrip). While it drags, the row fades
// where it was.
func (u *UI) orderGrip(p *pal, b ui.Element, rid, name string) ui.Element {
	return dragGrip(p, b, orderDrag{rid, name}, orderGripW(), 5)
}

// orderGripW is how wide a row's handle is: the row's inset and its place.
func orderGripW() float32 { return nodeX() + 14 }

// orderKey names a button of a row of an order: "up", "down" or, on a phone
// with no room for them, "grip" of node in group rid.
func orderKey(rid, node, what string) string { return rid + "\x00" + node + "\x00" + what }

// focusOrder gives the keyboard focus to button what of node's row in
// group rid's order, once that button is there to take it: a row that
// moved may be made anew where it now is (takesOrderFocus).
func (u *UI) focusOrder(rid, node, what string) {
	u.routes.orderFocus.Set(orderKey(rid, node, what))
}

// takesOrderFocus gives button b, what of node's row in group rid's order,
// the focus focusOrder asked for it: after the change that moved it is
// laid out, as it is made or as it is asked.
func (u *UI) takesOrderFocus(b ui.Element, rid, node, what string) {
	c := ui.Current()
	r := &u.routes
	key := orderKey(rid, node, what)
	ui.Watch(func() bool { return r.orderFocus.Get() == key }, func(asked, _ bool) {
		if !asked {
			return
		}
		// The list makes the row moved anew as it lays it out, after the
		// button asked first took the focus: the ask stays a moment, for
		// the new one to take it too.
		c.Post(func() {
			if b.Valid() && r.orderFocus.Peek() == key {
				b.Focus()
			}
		})
		c.After(orderFocusFor, func() {
			if r.orderFocus.Peek() == key {
				r.orderFocus.Set("")
			}
		})
	})
}

// orderFocusFor is how long focusOrder's ask lasts.
const orderFocusFor = 200 * time.Millisecond

// shiftOrder moves node by places in group rid's order, in its draft, and
// keeps the focus on the row: on the button pressed, or on the other one
// where the row came to an end of the list and that button is gone.
func (u *UI) shiftOrder(rid, node string, by int) {
	u.draftPolicy(rid, func(q *routes.Policy) { q.ShiftOrder(node, by) })
	order := u.policyNow(rid).Order
	what := "up"
	if by > 0 {
		what = "down"
	}
	switch at := slices.Index(order, node); {
	case at == 0 && len(order) > 1:
		what = "down"
	case at == len(order)-1 && len(order) > 1:
		what = "up"
	}
	u.focusOrder(rid, node, what)
}
