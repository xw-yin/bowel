package ui

// Flight is an element of a Match (Transition.Match) on its way from where
// the other one showed.
type Flight struct {
	// Match is its Transition's.
	Match any
	// From is the box the other showed in as it started, Shown the one it
	// shows in now, in the window's DIPs.
	From, Shown Rect
	// ScaleX and ScaleY are what it shows scaled by, across and down.
	ScaleX, ScaleY float32
	// Text reports whether there is text in it.
	Text bool
}

// Flights returns the elements of a Match on their way, for a test to
// check each frame: that none stretches its text, say, with ScaleX and
// ScaleY apart.
func (t *Tester) Flights() []Flight {
	e := t.e
	tab, _ := e.matches.(*matchTable)
	if tab == nil {
		return nil
	}
	var out []Flight
	for _, r := range tab.nodes {
		if !e.alive(r.id, r.gen) || e.n(r.id).flags&flagMoving == 0 {
			continue
		}
		ms, _ := e.ext[r.id].motion.match.(*matchState)
		tr := transitionOf(e.style(r.id))
		if ms == nil || ms.lead != nil || ms.hold || ms.start || tr == nil || tr.Match == nil || e.leaves(r.id) {
			continue
		}
		f := Flight{Match: tr.Match, From: e.windowRect(ms.from.box), Shown: e.windowRect(e.shownBox(r.id)), ScaleX: 1, ScaleY: 1, Text: e.firstText(r.id) != 0}
		if a, ok := e.matrixOf(r.id, e.absRect(r.id)); ok {
			f.ScaleX, f.ScaleY = a.A, a.D
		}
		out = append(out, f)
	}
	return out
}
