package ui

import "math"

// Spatial focus: a TV's remote, or a game pad, has arrows and OK but no
// pointer and no Tab. With it on, the elements that click take the focus
// as buttons do, an arrow moves the focus to the nearest one that way, as
// Android's FocusFinder does, and OK, which Android hands on as Enter,
// clicks it.

// SetSpatialFocus sets whether the arrow keys move the keyboard focus by
// where the elements are, for a TV's remote or a game pad: to the nearest
// element that way that takes the focus or clicks (OnClick), in the
// dialog on top while one shows. An arrow an element takes itself, as a
// slider takes Left and Right, stays its own; one with nothing that way
// scrolls, and the focus goes on to what comes into view. The focus
// always shows, and stays on something: on the element at the top left
// as the window shows, and on the one nearest to where it was when the
// element with it goes away. An element holding others that take the
// focus, as a card holding its buttons, gives way to them. Moving into a
// FocusGroup lands where Tab would, as the tab shown of a tab list.
//
// A text input the focus moves onto is one more place the arrows go on
// from; OK opens it for typing, and the on-screen keyboard with it. Open,
// Left and Right move its caret, and leave it at its ends, Up and Down
// leave it, and Back (Escape) closes it. A menu button opens with OK
// alone, its Up and Down moving on, and a slider takes the arrows along
// it alone, those across it moving on.
//
//	if tv {
//		ui.Current().SetSpatialFocus(true)
//	}
func (c *Context) SetSpatialFocus(on bool) {
	e := c.e
	if s, _ := e.spatial.(*spatialNav); s != nil && !on {
		s.off = true
		e.spatial = nil
		e.updateTextInput()
	}
	if !on || e.spatial != nil {
		return
	}
	s := &spatialNav{e: e}
	e.spatial = s
	e.focusMoved = append(e.focusMoved, s.moved)
	s.keep()
}

// spatialKeys is a window's spatial focus (SetSpatialFocus). An interface,
// so that apps without it link none of it.
type spatialKeys interface {
	// takesBack reports whether Back goes up a level, to a region or the
	// window's navigation, rather than out of the app.
	takesBack() bool
	// key takes a key: first before the element with the focus and those
	// around it (OnKey) do, else after them, for the keys they left.
	key(k KeyEvent, first bool) bool
	// held reports whether the on-screen keyboard waits for OK.
	held() bool
	// released hears a key let go; back and home take Back, before the
	// window's shortcuts and after them (spatial_region.go).
	released(k Key) bool
	back() bool
	home() bool
	// What the focus looks like (spatial_plate.go).
	look() *SpatialLook
	plated(id nodeID) bool
	plate(p *Painter, id nodeID, box Rect, radii [4]float32)
	turnOver(p *Painter, start [3]int)
	regionUnder(p *Painter, id nodeID, box Rect, pr [4]float32)
	regionOver(p *Painter, id nodeID, box Rect, pr [4]float32)
}

// spatialBackdrop is the share of the window an element covers from which
// it is no place for the focus: a backdrop taking the presses outside a
// sheet or a dialog, a page's background.
const spatialBackdrop = 0.85

// spatialNav is the state of a window's spatial focus.
type spatialNav struct {
	e   *engine
	off bool
	// editing is the text input OK opened for typing.
	editing nodeID
	// last is where the focus last was, had whether it was anywhere: the
	// arrows and keep go on from there once its element went away.
	last Rect
	had  bool
	// pending is the arrow that found nothing and scrolled: the next
	// frame looks again among what came into view.
	pending Key
	// keeping says a keep waits for the next frame.
	keeping bool

	// regions are the window's (FocusRegion); lastLevel and lastTop are the
	// region the focus last was inside, and the page's it last was in.
	regions            []nodeRef
	lastLevel, lastTop nodeRef
	// pressed is the element OK went down on, until it goes up or is held
	// (unhold stops the wait); took says the press did its thing, clicking
	// that its letting go does it now. moving is the element being moved.
	pressed        nodeRef
	unhold         func()
	took, clicking bool
	moving         *FocusMove
	// fading says veils change; resting, that they went as the remote
	// rests, which rest waits for.
	fading, resting bool
	// out says this Back came out of a region that opens.
	out  bool
	rest func()
}

// spatialItem is an element the focus can move to, and the box it shows
// in in the window.
type spatialItem struct {
	id nodeID
	r  Rect
	// in is the row it is in that takes the focus too, inside a region.
	in nodeID
}

// held reports whether the on-screen keyboard waits for OK: the focus is
// on a text input not opened for typing.
func (s *spatialNav) held() bool {
	return !s.off && s.editing != s.e.focused
}

// moved follows the focus: a press on a text input opens it, as a finger
// does; the focus leaving one closes it; the focus gone, keep finds it
// another place.
func (s *spatialNav) moved(_, to nodeID) {
	if s.off {
		return
	}
	e := s.e
	switch {
	case to == 0:
		s.keep()
	case e.n(to).flags&flagTextInput != 0 && !e.focusVisible:
		s.editing = to
	case to != s.editing:
		s.editing = 0
	}
	if to != 0 && e.n(to).flags&flagTextInput == 0 {
		e.focusVisible = true // given by the app too: it is all a remote goes by
	}
	if to != 0 {
		s.last, s.had = e.shownBox(to), true
	}
	if to != s.pressed.id && e.there(s.pressed) {
		s.unpress()
	}
	s.follow(to)
}

// keep puts the focus, on none, on the element nearest to where it last
// was, or at the top left, as the next frame lays out.
func (s *spatialNav) keep() {
	if s.keeping {
		return
	}
	s.keeping = true
	s.e.beforeLayout = append(s.e.beforeLayout, s.settle)
	s.e.wake()
}

// settle is keep's own, as the next frame lays out or as a key comes
// before it: the key is for what the focus goes to.
func (s *spatialNav) settle() {
	e := s.e
	if !s.keeping {
		return
	}
	if e.handBack != nil {
		e.handBack()
	}
	s.keeping = false
	if s.off || e.focused != 0 {
		return
	}
	// In the region it was in; that gone or empty, on the region, or
	// on the page's, before what is around them, as its navigation.
	var items []spatialItem
	if lv := s.lastLevel; e.topModal() < 0 && e.there(lv) && e.shown(lv.id) {
		if items = s.inside(lv.id); len(items) == 0 {
			if up := e.remote(lv.id); up != nil && !up.region.Direct {
				s.focus(lv.id)
				return
			}
		}
	}
	if len(items) == 0 {
		items = s.itemsIn(0)
		var regions []spatialItem
		for _, it := range items {
			if r := e.remote(it.id); r != nil && r.region != nil {
				regions = append(regions, it)
			}
		}
		if len(regions) > 0 {
			items = regions
		}
	}
	best, bestD := -1, float32(0)
	for i, it := range items {
		d := spatialDist(s.from(), it.r)
		if best < 0 || spatialNearer(d, bestD) {
			best, bestD = i, d
		}
	}
	if best >= 0 {
		s.arrive(items[best].id)
	}
}

// from is where the focus goes on from with none on an element: where it
// last was, else the window's top left corner, as a page reads.
func (s *spatialNav) from() Rect {
	if s.had {
		return s.last
	}
	return Rect{}
}

// spatialDist is how far apart the middles of a and b are, squared; from
// an empty a at the origin, how far b's top left corner is.
func spatialDist(a, b Rect) float32 {
	if a.W == 0 && a.H == 0 {
		return b.X*b.X + b.Y*b.Y
	}
	dx := b.X + b.W/2 - (a.X + a.W/2)
	dy := b.Y + b.H/2 - (a.Y + a.H/2)
	return dx*dx + dy*dy
}

// spatialNearer reports whether distance squared a is nearer than b by
// more than a sixteenth of a pixel. Nearer by less, as the two buttons
// over and under the middle of the one beside them, both are as near,
// and the first in the page wins, as Tab goes to it first: where layout
// put them is rounded, and would choose either.
func spatialNearer(a, b float32) bool {
	return math.Sqrt(float64(a))+1.0/16 < math.Sqrt(float64(b))
}

// focus moves the focus to id from the keyboard, and scrolls it into view.
func (s *spatialNav) focus(id nodeID) {
	s.e.setFocus(id, true)
	s.e.reveal(id)
}

// key takes a key of the remote: first, those of a text input and a menu
// button; after, the arrows the focus left.
func (s *spatialNav) key(k KeyEvent, first bool) bool {
	e := s.e
	if k.Mods != 0 {
		return false
	}
	if first {
		if s.clicking {
			return false
		}
		s.settle()
		s.stir()
		if s.moving != nil {
			s.movingKey(k)
			return true
		}
		if e.focused == 0 {
			return false
		}
		if k.Key == KeyEnter && e.n(e.focused).flags&flagTextInput == 0 && s.okKey(k) {
			return true
		}
		if e.n(e.focused).flags&flagTextInput != 0 {
			return s.inputKey(k)
		}
		x := e.ext[e.focused]
		if x == nil {
			return false
		}
		upDown := k.Key == KeyUp || k.Key == KeyDown
		leftRight := k.Key == KeyLeft || k.Key == KeyRight
		switch {
		case x.role == RoleRadio && (upDown || leftRight) && s.level() != 0:
			// In a region OK is what chooses: the arrows pass over the
			// choices, and over the control, with nothing changed.
			s.move(k.Key, true)
			return true
		case x.role == RoleMenuButton && upDown:
			return s.move(k.Key, true)
		case x.role == RoleSlider && (upDown && !e.toldVertical(x) || leftRight && e.toldVertical(x)):
			// A slider takes the arrows along it alone, as Android's
			// SeekBar does: those across it move on, or it would keep
			// the focus.
			return s.move(k.Key, true)
		}
		return false
	}
	switch k.Key {
	case KeyUp, KeyDown, KeyLeft, KeyRight:
		s.pending = 0
		return s.move(k.Key, true)
	}
	return false
}

// inputKey takes the keys of a remote on the text input with the focus,
// before the input does, and reports whether it took one.
func (s *spatialNav) inputKey(k KeyEvent) bool {
	e := s.e
	id := e.focused
	open := s.editing == id
	switch k.Key {
	case KeyEnter:
		if open || e.disabledIn(id, 0) {
			return false // typing: a new line, or the form's submit
		}
		s.editing = id
		e.updateTextInput()
		return true
	case KeyEscape:
		// Back: it closes the input opened; on one not opened, it takes
		// the focus out of it, to the nearest element any way.
		if open {
			s.editing = 0
			e.updateTextInput()
			return true
		}
		if s.level() != 0 {
			return false // out of the region (back)
		}
		for _, key := range []Key{KeyUp, KeyDown, KeyLeft, KeyRight} {
			if s.move(key, false) {
				return true
			}
		}
		return false
	case KeyLeft, KeyRight:
		if ed, ok := e.ext[id].widget.(*textEdit); ok && open {
			a, b := ed.sel()
			if k.Key == KeyLeft && b > 0 || k.Key == KeyRight && a < ed.count() {
				return false // the caret's
			}
		}
	case KeyUp, KeyDown:
	default:
		return false
	}
	// Kept from the input all the same while it is not open, which would
	// take the arrow and keep the focus.
	return s.move(k.Key, true) || !open
}

// items returns the elements the arrows move the focus among, with where
// they show: those of the view, or of the topmost modal layer, and of the
// layers above, that take the focus or click, and are shown, enabled and
// take input, less those holding others.
func (s *spatialNav) items() []spatialItem { return s.itemsIn(s.level()) }

// itemsIn is items for the arrows inside region lv, 0 for the page: what is
// in other regions gives way to each region as one.
func (s *spatialNav) itemsIn(lv nodeID) []spatialItem {
	e := s.e
	from, start := e.root, 0
	if m := e.topModal(); m >= 0 {
		from, start = e.layers[m].root, m+1
	}
	if lv != 0 && e.within(lv, from) {
		from = lv
	} else if e.focused != 0 && len(s.regions) > 0 {
		// In a popover, its own; Back closes it.
		for i, l := range e.layers {
			if i >= start && l.root == e.topOf(e.focused) && l.flags&layerNoInput == 0 {
				from, start = l.root, i+1
				break
			}
		}
	}
	var items []spatialItem
	at := map[nodeID]int{}
	area := e.width * e.height
	var walk func(nodeID)
	walk = func(id nodeID) {
		n := e.n(id)
		if n.flags&(flagHidden|flagExiting|flagDisabled) != 0 || e.inert(id) || e.style(id).Invisible {
			return
		}
		x := e.ext[id]
		if x != nil && x.ignore {
			return
		}
		if x != nil && x.remote != nil && x.remote.region != nil && id != from {
			if r := e.shownBox(id).Intersect(e.clipOf(id)); r.W > 1 && r.H > 1 {
				items = append(items, spatialItem{id: id, r: r})
			}
			return
		}
		takes := n.flags&(flagFocusable|flagTextInput) != 0 && (x == nil || !x.noTab) ||
			n.flags&flagClickable != 0 && x != nil && x.onClick != nil && !x.pointerOnly
		if id == from {
			takes = false
		}
		if takes {
			r := e.shownBox(id).Intersect(e.clipOf(id))
			if r.W > 0 && r.H > 0 && r.W*r.H < spatialBackdrop*area {
				at[id] = len(items)
				items = append(items, spatialItem{id: id, r: r})
			}
		}
		for c := n.first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(from)
	for _, l := range e.layers[start:] {
		if l.flags&layerNoInput == 0 {
			walk(l.root)
		}
	}
	// An element holding others gives way to them, as Android's focus
	// goes to a container's children before it (FOCUS_AFTER_DESCENDANTS).
	drop, units := map[int]bool{}, map[nodeID]nodeID{}
	for _, it := range items {
		for p := e.n(it.id).parent; p != 0; p = e.n(p).parent {
			if i, ok := at[p]; ok {
				if lv != 0 && from == lv && items[i].r.H <= unitHigh {
					units[it.id] = p // a row of a region: both
					break
				}
				drop[i] = true
			}
		}
	}
	for i := range items {
		items[i].in = units[items[i].id]
	}
	if len(drop) == 0 {
		return items
	}
	kept := items[:0]
	for i, it := range items {
		if !drop[i] {
			kept = append(kept, it)
		}
	}
	return kept
}

// move moves the focus to the nearest element the arrow points to, or,
// with the focus on none, the one nearest to where it was. It reports
// whether it moved it, or, with scroll, scrolled toward one: a container
// around the focus that can still go that way scrolls before the focus
// leaves it, so the rows scrolled out of view come before the tabs over
// the list; nothing that way, the container around the focus scrolls, and
// the next frame looks again among what came in.
func (s *spatialNav) move(key Key, scroll bool) bool {
	e := s.e
	lv := s.level()
	items := s.itemsIn(lv)
	from := -1
	for i, it := range items {
		if it.id == e.focused {
			from = i
		}
	}
	if from < 0 && !s.had {
		// The first: the nearest to the top left corner.
		best, bestD := -1, float32(0)
		for i, it := range items {
			if d := spatialDist(Rect{}, it.r); best < 0 || spatialNearer(d, bestD) {
				best, bestD = i, d
			}
		}
		if best < 0 {
			return false
		}
		s.focus(items[best].id)
		return true
	}
	src, anc := s.last, map[nodeID]int(nil)
	if from >= 0 {
		src, anc = items[from].r, e.spatialAncestors(items[from].id)
		if to, ok := s.inRow(items, from, key); ok {
			s.focus(to)
			return true
		}
		if row := items[from].in; row != 0 {
			// Out of a row it goes from the row.
			for i, it := range items {
				if it.id == row {
					from, src = i, it.r
				}
			}
		}
	}
	best, bestBeam, bestLCA := -1, false, 0
	var bestScore float32
	for i, it := range items {
		if i == from || it.in != 0 || !spatialAhead(key, src, it.r) {
			continue
		}
		beam := spatialInBeam(key, src, it.r)
		if !beam && !spatialPast(key, src, it.r) {
			// Off to the side, one goes there only wholly past this one:
			// down from a tab is not to the rail beside it.
			continue
		}
		score := spatialScore(key, src, it.r)
		lca := e.spatialShared(anc, it.id)
		switch {
		case best < 0:
		case beam && !bestBeam:
			// One in the beam wins, but over one wholly nearer in the same
			// part of the page.
			if bestLCA >= lca && spatialBefore(spatialFarEdge(key, src, items[best].r), spatialNearEdge(key, src, it.r)) {
				continue
			}
		case !beam && bestBeam:
			if lca < bestLCA || !spatialBefore(spatialFarEdge(key, src, it.r), spatialNearEdge(key, src, items[best].r)) {
				continue
			}
		case !beam && lca != bestLCA:
			// Off to the side both, the one in the nearer part of the page.
			if lca < bestLCA {
				continue
			}
		case spatialBefore(spatialFarEdge(key, src, it.r), spatialNearEdge(key, src, items[best].r)):
			// Both in the beam or both off to the side, one wholly nearer
			// the arrow's way: down goes to the next row, however far along
			// it its elements are, and up from a wide button to the slider
			// right over it rather than to a card over that.
		case spatialBefore(spatialFarEdge(key, src, items[best].r), spatialNearEdge(key, src, it.r)):
			continue
		case !spatialNearer(score, bestScore):
			continue
		}
		best, bestBeam, bestScore, bestLCA = i, beam, score, lca
	}
	if scroll && e.focused != 0 {
		for p := e.n(e.focused).parent; p != 0; p = e.n(p).parent {
			if best >= 0 && e.within(items[best].id, p) {
				break
			}
			if s.scroll(p, key) {
				return true
			}
			if p == lv {
				break
			}
		}
	}
	if best < 0 && lv != 0 {
		// The region ends here: the arrow stays in it, and shows more of
		// what there is to read beside the focus.
		if !s.read(lv, key) {
			s.flow(lv, key)
		}
		return true
	}
	if best < 0 {
		return scroll && s.scroll(0, key)
	}
	to := items[best].id
	if g := e.focusGroupOf(to); g != 0 && (e.focused == 0 || !e.within(e.focused, g)) {
		// Into a focus group, where Tab would go: the tab shown.
		if entry := e.groupEntry(g); entry != 0 {
			to = entry
		}
	}
	if r := e.remote(to); r != nil && r.region != nil && lv == 0 && e.focused != 0 {
		// From the navigation into the page, where it was.
		if f := e.remote(e.focused); (f == nil || f.region == nil) && e.there(s.lastTop) {
			for _, it := range items {
				if it.id == s.lastTop.id && spatialAhead(key, src, it.r) {
					to = it.id
				}
			}
		}
	}
	if key == KeyUp || key == KeyDown {
		to = s.leader(items, to)
	}
	s.arrive(to)
	return true
}

// read scrolls what region lv scrolls, by less than half of it, with
// nothing to go to there: words under a head with a button. It reports
// whether something moved.
func (s *spatialNav) read(lv nodeID, key Key) bool {
	e := s.e
	page := float32(.4)
	switch key {
	case KeyUp:
		page = -page
	case KeyDown:
	default:
		return false
	}
	moved := false
	e.eachShown(lv, func(id nodeID) {
		if !moved && e.keyScroller(id) {
			moved = e.scrollKeyIn(id, 0, 0, page, 0)
		}
	})
	return moved
}

// leader is, coming from above or below to one of the Flow regions side by
// side, the first of them, as a list before what it chose; else to.
func (s *spatialNav) leader(items []spatialItem, to nodeID) nodeID {
	e := s.e
	flows := func(id nodeID) bool { r := e.remote(id); return r != nil && r.region != nil && r.region.Flow }
	if !flows(to) || flows(e.focused) {
		return to
	}
	at := e.shownBox(to)
	for _, it := range items {
		if flows(it.id) && it.r.X < at.X && it.r.Y < at.Y+at.H && it.r.Y+it.r.H > at.Y {
			to, at.X = it.id, it.r.X
		}
	}
	return to
}

// inRow moves between a row and what is inside it: Right goes into it and
// along it, Left back and out to the row.
func (s *spatialNav) inRow(items []spatialItem, from int, key Key) (nodeID, bool) {
	at := items[from]
	row := at.in
	if row == 0 {
		row = at.id
	}
	best, bestX := nodeID(0), float32(0)
	for i, it := range items {
		if it.in != row || i == from {
			continue
		}
		switch key {
		case KeyRight:
			if (at.in == 0 || it.r.X >= at.r.X+at.r.W-1) && (best == 0 || it.r.X < bestX) {
				best, bestX = it.id, it.r.X
			}
		case KeyLeft:
			if at.in != 0 && it.r.X+it.r.W <= at.r.X+1 && (best == 0 || it.r.X > bestX) {
				best, bestX = it.id, it.r.X
			}
		}
	}
	if best == 0 && key == KeyLeft && at.in != 0 {
		best = at.in
	}
	return best, best != 0
}

// scroll scrolls container id a line the arrow's way, or, for 0, the one
// around the focus or under the pointer, and has the next frame look
// again for an element that way. It reports whether one moved.
func (s *spatialNav) scroll(id nodeID, key Key) bool {
	e := s.e
	k := KeyEvent{Key: key}
	if id == 0 {
		if !e.scrollKey(k) {
			return false
		}
	} else if dx, dy, _, _, _ := scrollKeyDelta(k); !e.scrollKeyIn(id, dx, dy, 0, 0) {
		return false
	}
	if s.pending == 0 {
		e.beforeLayout = append(e.beforeLayout, s.again)
	}
	s.pending = key
	e.wake()
	return true
}

// again looks again, as a frame lays out, for an element the way of the
// arrow that scrolled for want of one: on, a line a frame, until one
// comes into view or the container ends.
func (s *spatialNav) again() {
	key := s.pending
	s.pending = 0
	if key != 0 && !s.off {
		s.move(key, true)
	}
}

// spatialAncestors maps the elements holding id, and id, to how deep each
// is, the root 0.
func (e *engine) spatialAncestors(id nodeID) map[nodeID]int {
	var chain []nodeID
	for p := id; p != 0; p = e.n(p).parent {
		chain = append(chain, p)
	}
	m := make(map[nodeID]int, len(chain))
	for i, a := range chain {
		m[a] = len(chain) - 1 - i
	}
	return m
}

// spatialShared is how deep the innermost element holding both id and the
// one anc was made for is, -1 for none: the deeper, the nearer they are
// in the page's parts.
func (e *engine) spatialShared(anc map[nodeID]int, id nodeID) int {
	for p := id; p != 0; p = e.n(p).parent {
		if d, ok := anc[p]; ok {
			return d
		}
	}
	return -1
}

// spatialAhead reports whether dst lies the way key points from src, as
// FocusFinder.isCandidate does.
func spatialAhead(key Key, src, dst Rect) bool {
	switch key {
	case KeyLeft:
		return (src.X+src.W > dst.X+dst.W || src.X >= dst.X+dst.W) && src.X > dst.X
	case KeyRight:
		return (src.X < dst.X || src.X+src.W <= dst.X) && src.X+src.W < dst.X+dst.W
	case KeyUp:
		return (src.Y+src.H > dst.Y+dst.H || src.Y >= dst.Y+dst.H) && src.Y > dst.Y
	case KeyDown:
		return (src.Y < dst.Y || src.Y+src.H <= dst.Y) && src.Y+src.H < dst.Y+dst.H
	}
	return false
}

// spatialPast reports whether dst starts where src ends, or further, the
// way key points.
func spatialPast(key Key, src, dst Rect) bool {
	const slack = 1
	switch key {
	case KeyLeft:
		return dst.X+dst.W <= src.X+slack
	case KeyRight:
		return dst.X >= src.X+src.W-slack
	case KeyUp:
		return dst.Y+dst.H <= src.Y+slack
	}
	return dst.Y >= src.Y+src.H-slack
}

// spatialInBeam reports whether dst overlaps src across the way key
// points: in the same row for Left and Right, the same column for Up and
// Down.
func spatialInBeam(key Key, src, dst Rect) bool {
	if key == KeyLeft || key == KeyRight {
		return dst.Y < src.Y+src.H && dst.Y+dst.H > src.Y
	}
	return dst.X < src.X+src.W && dst.X+dst.W > src.X
}

// spatialNearEdge is how far, the way key points, dst starts past src's
// edge; spatialFarEdge, how far it ends.
func spatialNearEdge(key Key, src, dst Rect) float32 {
	switch key {
	case KeyLeft:
		return max(0, src.X-(dst.X+dst.W))
	case KeyRight:
		return max(0, dst.X-(src.X+src.W))
	case KeyUp:
		return max(0, src.Y-(dst.Y+dst.H))
	}
	return max(0, dst.Y-(src.Y+src.H))
}

func spatialFarEdge(key Key, src, dst Rect) float32 {
	switch key {
	case KeyLeft:
		return max(1, src.X-dst.X)
	case KeyRight:
		return max(1, dst.X+dst.W-(src.X+src.W))
	case KeyUp:
		return max(1, src.Y-dst.Y)
	}
	return max(1, dst.Y+dst.H-(src.Y+src.H))
}

// spatialBefore reports whether far edge a comes before near edge b by
// more than a sixteenth of a pixel, as spatialNearer does distances: one
// element ending where another starts is not wholly nearer, however layout
// rounded the two.
func spatialBefore(a, b float32) bool {
	return a+1.0/16 < b
}

// spatialScore weighs the distance the way key points against the offset
// across it, as FocusFinder does (13 major² + minor²): lower is nearer.
func spatialScore(key Key, src, dst Rect) float32 {
	major := spatialNearEdge(key, src, dst)
	var minor float32
	if key == KeyLeft || key == KeyRight {
		minor = (src.Y + src.H/2) - (dst.Y + dst.H/2)
	} else {
		minor = (src.X + src.W/2) - (dst.X + dst.W/2)
	}
	return 13*major*major + minor*minor
}
