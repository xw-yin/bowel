package ui

import (
	"time"

	"github.com/egoist/mygo/style"
)

// Regions: a page too full for one flat walk by a remote's arrows is in
// levels. The arrows go between its regions (FocusRegion), OK goes into
// one, the arrows then stay inside it, and Back comes out again. The level
// follows from where the focus is, and nothing else keeps it.

// FocusRegion says how a remote goes into and out of a region
// (Element.FocusRegion).
type FocusRegion struct {
	// Direct goes into the region as the focus comes to it, with no stop
	// on the region itself: a list that is all a page's side has.
	Direct bool
	// Flow lets an arrow that finds nothing more inside go on into the
	// next Flow region that way, as from a list into what it chose; Back
	// then returns to the one the focus came from.
	Flow bool
	// Open, set, reports that OK clicks the region rather than goes into
	// it, as a card that opens: the focus goes in once it has.
	Open func() bool
	// Back, if set, hears Back inside the region first, and reports whether
	// it took it, as one that folds up what OK opened there.
	Back func() bool
}

// FocusMove is an element being moved by a remote (Element.OnFocusMove).
type FocusMove struct {
	// Step moves it one place back (-1) or on (1), with Up and Down, and
	// reports whether there was one.
	Step func(by int) bool
	// End puts it down: where it is, or, not kept, back where it was.
	End func(keep bool)
}

// SpatialLook is how the focus shows with spatial focus
// (Context.SetSpatialFocus): turned over, the element with it on a plate
// of the theme's ink with its words in the theme's paper, and the regions
// the remote is not in under a veil. With no Plate the focus rings show.
type SpatialLook struct {
	Plate, PlateText style.Color
	// Page and Ink are what the page is drawn in, which the plate turns
	// over; Lift is the background of the region the focus is on.
	Page, Ink, Lift style.Color
	Radius          float32
	LiftRadius      float32 // the least corners of that background
	LiftInset       float32 // how far inside the region it stays
	// Around is how much of the page's color veils the other regions with
	// the focus on a region, Inside with it inside one.
	Around, Inside float32
}

// remoteOpts is what an element does by a remote.
type remoteOpts struct {
	region *FocusRegion
	move   func() *FocusMove
	home   bool
	start  func() bool
	asIs   bool // keeps its colors on the plate
	// plated says it last painted on the focus's plate.
	plated bool
	// came is the region the focus flowed from; last, the element inside
	// that last had it.
	came, last nodeRef
	veil       veil
}

type nodeRef struct {
	id  nodeID
	gen uint32
}

type veil struct {
	from, to float32
	at       time.Time
}

const (
	holdFor  = 450 * time.Millisecond
	veilFor  = 180 * time.Millisecond
	veilRest = 5 * time.Second
	// unitHigh is how high an element holding others may be to take the
	// focus itself inside a region: a row, whose buttons Right reaches.
	unitHigh = 96
)

func (e *engine) ref(id nodeID) nodeRef {
	if id == 0 {
		return nodeRef{}
	}
	return nodeRef{id, e.n(id).gen}
}

func (e *engine) there(r nodeRef) bool { return e.alive(r.id, r.gen) }

func (e *engine) remote(id nodeID) *remoteOpts {
	if id == 0 || e.ext[id] == nil {
		return nil
	}
	return e.ext[id].remote
}

func (el Element) remoteOpts() *remoteOpts {
	x := el.c.e.x(el.node())
	if x.remote == nil {
		x.remote = &remoteOpts{}
	}
	return x.remote
}

// FocusRegion makes the element a region of spatial focus
// (Context.SetSpatialFocus): one place the arrows go to, which OK goes
// into and Back out of. Without spatial focus it does nothing.
func (el Element) FocusRegion(r FocusRegion) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	el.remoteOpts().region = &r
	if s, _ := e.spatial.(*spatialNav); s != nil {
		e.n(id).flags |= flagFocusable
		s.regions = append(s.regions, e.ref(id))
	}
	return el
}

// OnFocusMove lets a remote move the element among its neighbors: OK held
// on it calls begin, and Up and Down then step it until OK puts it down or
// Back returns it. A nil FocusMove leaves it where it is.
func (el Element) OnFocusMove(begin func() *FocusMove) Element {
	if el.node() != 0 {
		el.remoteOpts().move = begin
	}
	return el
}

// FocusHome marks the group (FocusGroup) Back goes to once nothing else
// takes it, as a window's navigation; from there Back leaves the app.
func (el Element) FocusHome() Element {
	if el.node() != 0 {
		el.remoteOpts().home = true
		e := el.c.e
		e.navHome = e.ref(el.node())
	}
	return el
}

// FocusAsIs keeps the colors of what the element shows where the focus
// turns the element around it over: a picture or a color to choose.
func (el Element) FocusAsIs() Element {
	if el.node() != 0 {
		el.remoteOpts().asIs = true
	}
	return el
}

// FocusStart says, while on reports true, that a remote goes to the
// element as it first goes into its region, rather than to the first.
func (el Element) FocusStart(on func() bool) Element {
	if el.node() != 0 {
		el.remoteOpts().start = on
	}
	return el
}

// EnterFocusRegion takes a remote's focus into region el, to the element
// inside that last had it, as it is next laid out.
func (c *Context) EnterFocusRegion(el Element) {
	if s, _ := c.e.spatial.(*spatialNav); s != nil && el.node() != 0 {
		r := c.e.ref(el.node())
		c.e.beforeLayout = append(c.e.beforeLayout, func() {
			if s.off || !c.e.there(r) {
				return
			}
			from := s.level()
			if to := c.e.remote(r.id); s.enter(r.id) && from != r.id && to.region != nil && to.region.Flow {
				to.came = c.e.ref(from)
			}
		})
		c.e.wake()
	}
}

// regionAt is the innermost region holding id, id itself one or not.
func (e *engine) regionAt(id nodeID) nodeID {
	for ; id != 0; id = e.n(id).parent {
		if r := e.remote(id); r != nil && r.region != nil {
			return id
		}
	}
	return 0
}

func (e *engine) regionAround(id nodeID) nodeID {
	if id == 0 {
		return 0
	}
	return e.regionAt(e.n(id).parent)
}

// level is the region whose elements the arrows go among, 0 for the page.
func (s *spatialNav) level() nodeID { return s.e.regionAround(s.e.focused) }

// follow notes, as the focus moves to id, the way to it through the
// regions, and veils the others.
func (s *spatialNav) follow(id nodeID) {
	e := s.e
	if id != 0 {
		s.lastLevel = e.ref(e.regionAround(id))
		child := id
		for p := e.n(id).parent; p != 0; p = e.n(p).parent {
			if r := e.remote(p); r != nil && r.region != nil {
				r.last, child = e.ref(child), p
			}
		}
		if r := e.remote(child); r != nil && r.region != nil {
			s.lastTop = e.ref(child)
		}
	}
	s.veils()
}

// inside is the items of region id, without those of the layers.
func (s *spatialNav) inside(id nodeID) []spatialItem {
	var in []spatialItem
	for _, it := range s.itemsIn(id) {
		if s.e.within(it.id, id) {
			in = append(in, it)
		}
	}
	return in
}

// enter moves the focus into region id: to where it last was there, the
// element chosen (Checked), or the first. It reports whether one took it.
func (s *spatialNav) enter(id nodeID) bool {
	e := s.e
	r := e.remote(id)
	items := s.inside(id)
	if len(items) == 0 || r == nil {
		return false
	}
	to := nodeID(0)
	best := float32(0)
	for _, it := range items {
		if e.there(r.last) && it.id == r.last.id {
			to = it.id
			break
		}
		d := it.r.Y*8 + it.r.X
		// What a list or a tab bar has chosen; not a switch, which being on
		// makes no better a start.
		x := e.ext[it.id]
		toggle := x != nil && (x.role == RoleSwitch || x.role == RoleCheckBox)
		if o := e.remote(it.id); e.n(it.id).state&stateChecked != 0 && !toggle || o != nil && o.start != nil && Untrack(o.start) {
			d -= 1e7
		}
		if to == 0 || d < best {
			to, best = it.id, d
		}
	}
	s.arrive(to)
	return true
}

// arrive moves the focus to id, and on into it if it is a Direct region.
func (s *spatialNav) arrive(id nodeID) {
	if r := s.e.remote(id); r != nil && r.region != nil && r.region.Direct && s.enter(id) {
		return
	}
	s.focus(id)
}

// press is OK on region id.
func (s *spatialNav) press(id nodeID) {
	e := s.e
	r := e.remote(id)
	if r.region.Open == nil || !r.region.Open() {
		if s.enter(id) {
			return
		}
	}
	r.last = nodeRef{}
	e.activate(id)
	// In once what the click opened is there to go to.
	ref, until := e.ref(id), e.clock().Add(time.Second)
	var look func()
	look = func() {
		if s.off || !e.there(ref) || e.focused != id || e.clock().After(until) {
			return
		}
		if (r.region.Open == nil || !r.region.Open()) && s.enter(id) {
			return
		}
		e.beforeLayout = append(e.beforeLayout, look)
		e.wake()
	}
	e.beforeLayout = append(e.beforeLayout, look)
	e.wake()
}

// back takes Back out of the region the focus is in, and reports whether
// it did; what a region opened still hears it, to fold up.
func (s *spatialNav) back() bool {
	e := s.e
	if e.focused == 0 {
		return false
	}
	for id := s.level(); id != 0; id = e.regionAround(id) {
		r := e.remote(id)
		if r.region.Back != nil {
			took := false
			e.handle(func() { took = r.region.Back() })
			if took {
				return true
			}
		}
		if from := r.came; e.there(from) {
			r.came = nodeRef{}
			if s.enter(from.id) {
				return true
			}
		}
		if r.region.Direct {
			continue
		}
		s.focus(id)
		s.out = r.region.Open != nil
		return !s.out
	}
	return false
}

func (s *spatialNav) takesBack() bool {
	e := s.e
	if s.off {
		return false
	}
	if e.there(e.navHome) && !e.inside(e.focused, e.navHome.id) {
		return true
	}
	for id := s.level(); id != 0; id = e.regionAround(id) {
		if r := e.remote(id); !r.region.Direct || r.region.Back != nil || e.there(r.came) {
			return true
		}
	}
	return false
}

// home takes Back to the window's navigation, and reports whether the
// focus was elsewhere.
func (s *spatialNav) home() bool {
	e := s.e
	if s.out {
		return true // out of a region that had nothing to fold up
	}
	for p := e.focused; p != 0; p = e.n(p).parent {
		if r := e.remote(p); r != nil && r.home {
			return false
		}
	}
	for _, it := range s.itemsIn(0) {
		for p := e.n(it.id).parent; p != 0; p = e.n(p).parent {
			if r := e.remote(p); r != nil && r.home {
				if to := e.groupEntry(p); to != 0 {
					s.focus(to)
					return true
				}
			}
		}
	}
	return false
}

// flow goes on from region lv into the next Flow region key points to.
func (s *spatialNav) flow(lv nodeID, key Key) bool {
	e := s.e
	if key != KeyLeft && key != KeyRight {
		return false
	}
	r := e.remote(lv)
	if r == nil || !r.region.Flow {
		return false
	}
	src := e.shownBox(lv)
	best, bestD := nodeID(0), float32(0)
	for _, it := range s.itemsIn(e.regionAround(lv)) {
		o := e.remote(it.id)
		if it.id == lv || o == nil || o.region == nil || !o.region.Flow ||
			!spatialPast(key, src, it.r) || !spatialInBeam(key, src, it.r) {
			continue
		}
		if d := spatialNearEdge(key, src, it.r); best == 0 || d < bestD {
			best, bestD = it.id, d
		}
	}
	if best == 0 || !s.enter(best) {
		return false
	}
	if from := r.came; from.id == best {
		r.came = nodeRef{}
	} else {
		e.remote(best).came = e.ref(lv)
	}
	return true
}

// holds reports whether OK held on id does something: moves it, or opens
// its context menu.
func (s *spatialNav) holds(id nodeID) bool {
	e := s.e
	lv := e.regionAround(id)
	if lv == 0 && e.remote(id) == nil {
		return false
	}
	for p := id; p != 0 && p != lv; p = e.n(p).parent {
		if x := e.ext[p]; x != nil && (x.onMenu != nil || x.remote != nil && x.remote.move != nil) {
			return true
		}
	}
	return false
}

// hold is OK held down on the element it pressed.
func (s *spatialNav) hold() {
	e := s.e
	id := s.pressed
	s.unpress()
	if e.focused == 0 || id.id != e.focused && e.there(id) {
		return
	}
	id = e.ref(e.focused) // what it went down on may be made again since
	lv := e.regionAround(id.id)
	for p := id.id; p != 0 && p != lv; p = e.n(p).parent {
		r := e.remote(p)
		if r == nil || r.move == nil {
			continue
		}
		e.handle(func() { s.moving = r.move() })
		if s.moving != nil {
			s.focus(p)
			e.mark(p, dirtyPaint)
			return
		}
	}
	e.key(KeyEvent{Key: KeyContextMenu})
}

func (s *spatialNav) unpress() {
	if s.unhold != nil {
		s.unhold()
	}
	s.pressed, s.unhold = nodeRef{}, nil
}

// okKey takes OK going down, again while it is held, and up, where the
// element with the focus does something held or is a region.
func (s *spatialNav) okKey(k KeyEvent) bool {
	e := s.e
	if k.Repeat {
		if s.pressed.id != 0 {
			s.hold()
			return true
		}
		return s.took // what the press did, it does once
	}
	s.unpress()
	s.took = false
	id := e.focused
	if r := e.remote(id); r != nil && r.region != nil {
		s.took = true
		s.press(id)
		return true
	}
	if g := e.focusGroupOf(id); g != 0 && e.n(id).state&stateChecked != 0 {
		if r := e.remote(g); r != nil && r.home {
			// The page shown: into it.
			s.took = true
			return s.move(KeyRight, false)
		}
	}
	if !s.holds(id) {
		return false
	}
	s.took = true
	s.pressed = e.ref(id)
	s.unhold = e.schedule(holdFor, s.hold)
	return true
}

// released hears OK let go: a press not held clicks then.
func (s *spatialNav) released(k Key) bool {
	if k == KeyEnter {
		s.settle()
	}
	if k != KeyEnter || s.pressed.id == 0 {
		return false
	}
	id := s.pressed
	s.unpress()
	if s.e.focused != 0 && (id.id == s.e.focused || !s.e.there(id)) {
		// What it went down on, or that made again since, as a row whose
		// numbers changed is, which has the focus now.
		s.clicking = true
		s.e.key(KeyEvent{Key: KeyEnter})
		s.clicking = false
	}
	return true
}

// movingKey has the element being moved take every key.
func (s *spatialNav) movingKey(k KeyEvent) {
	e, m := s.e, s.moving
	end := func(keep bool) {
		s.moving, s.took = nil, true
		e.handle(func() { m.End(keep) })
		e.mark(e.focused, dirtyPaint)
	}
	switch k.Key {
	case KeyUp, KeyDown:
		by := 1
		if k.Key == KeyUp {
			by = -1
		}
		moved := false
		e.handle(func() { moved = m.Step(by) })
		if moved {
			e.beforeLayout = append(e.beforeLayout, func() {
				e.afterLayoutReveal(e.focused)
			})
			e.wake()
		}
	case KeyEnter:
		if !k.Repeat {
			end(true)
		}
	case KeyEscape:
		end(false)
	}
}

// afterLayoutReveal brings id into view once the frame that moves it is
// laid out.
func (e *engine) afterLayoutReveal(id nodeID) {
	r := e.ref(id)
	e.schedule(0, func() {
		if e.there(r) && e.focused == id {
			e.reveal(id)
		}
	})
}

// veils starts the veil of each region towards what the focus has it at.
func (s *spatialNav) veils() {
	e := s.e
	look := &e.theme.Spatial
	at := e.focused
	in := e.regionAround(at)
	on := in
	amount := look.Inside
	if r := e.remote(at); r != nil && r.region != nil {
		on, amount = at, look.Around
	}
	if on == 0 || s.resting || look.Plate.A == 0 {
		amount = 0
	}
	now := e.clock()
	kept := s.regions[:0]
	for _, ref := range s.regions {
		if !e.there(ref) {
			continue
		}
		kept = append(kept, ref)
		v := &e.remote(ref.id).veil
		to := amount
		if on == 0 || e.within(on, ref.id) || e.within(ref.id, on) {
			to = 0
		} else if up := e.regionAround(ref.id); up != 0 && !e.within(on, up) {
			to = 0 // under the veil of the one around it
		}
		if v.to != to {
			v.from, v.to, v.at = v.now(now), to, now
			e.mark(ref.id, dirtyPaint)
		}
	}
	s.regions = kept
	s.fade()
}

func (v *veil) now(t time.Time) float32 {
	d := float32(t.Sub(v.at)) / float32(veilFor)
	if d >= 1 {
		return v.to
	}
	d = max(d, 0)
	return v.from + (v.to-v.from)*(1-(1-d)*(1-d))
}

// fade paints the regions whose veil changes each frame until it has.
func (s *spatialNav) fade() {
	if s.fading {
		return
	}
	s.fading = true
	e := s.e
	var step func()
	step = func() {
		now, on := e.clock(), false
		for _, ref := range s.regions {
			if !e.there(ref) {
				continue
			}
			if v := &e.remote(ref.id).veil; !v.at.IsZero() {
				e.mark(ref.id, dirtyPaint)
				if now.Sub(v.at) >= veilFor {
					v.at = time.Time{}
				} else {
					on = true
				}
			}
		}
		if on && !s.off {
			e.beforeLayout = append(e.beforeLayout, step)
			e.wake()
		} else {
			s.fading = false
		}
	}
	e.beforeLayout = append(e.beforeLayout, step)
	e.wake()
}

// stir hears of a key: the veils come back, and go once the remote rests.
func (s *spatialNav) stir() {
	s.out = false
	if s.rest != nil {
		s.rest()
	}
	if s.resting {
		s.resting = false
		s.veils()
	}
	s.rest = s.e.schedule(veilRest, func() {
		s.rest = nil
		if s.moving == nil {
			s.resting = true
			s.veils()
		}
	})
}

// look returns what the focus looks like in the theme, nil for its rings.
func (s *spatialNav) look() *SpatialLook {
	if l := &s.e.theme.Spatial; l.Plate.A != 0 {
		return l
	}
	return nil
}

// plated reports whether id paints on the focus's plate: it has the focus,
// and is neither a region nor an input open for typing.
func (s *spatialNav) plated(id nodeID) bool {
	e := s.e
	if s.off || e.focused != id || !e.focusVisible || s.editing == id {
		return false
	}
	r := e.remote(id)
	return r == nil || r.region == nil
}
