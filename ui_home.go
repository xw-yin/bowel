package main

// 今日: one board of cells. Clicking a cell grows it in place while the
// others are squeezed into summaries that fit their new size (never
// truncated). Every view of a cell is laid out at the size the cell will
// have when the morph ends, so nothing reflows on the way; the cell's
// clip reveals it, and views come and go like drawers. Shared pieces
// (labels, the exit's name, the mode's underline) fly between views.

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

type homeUI struct {
	x      string // the expanded cell, "" for none
	sub    string // the group the routes cell shows, "" for the first
	dtab   string // the group's tab: "" its strategy, "rules" its rules
	region string // node picker filter: "", a country, or "?"
	query  string
	nodes  ui.ListState
	// heroNodes is 主控's node list, a List of its own: on the way from
	// it to its group's page, both show at once.
	heroNodes ui.ListState
	inHero    bool // the node list being built is 主控's
	// The open group's header folds its title away while its body is
	// scrolled down, and back as it is scrolled up (headFolds): dsc is
	// the body's scroll, as it last built, dscWas the one read the frame
	// before, dscY where it was at the last move read, and titleH the
	// title's height, unfolded, as last laid out, which it folds from.
	dsc, dscWas *ui.ScrollState
	dscY        float32
	dfold       bool
	titleH      float32
	// sortBy is the column the node picker's nodes are ordered by: "" the
	// route's main target (fastest first), "name", "ping", "down" or
	// "source" (the providers' order, then each provider's own node order).
	sortBy string
	// nodeHold is whether the pointer or a finger is on the node picker's
	// list, and nodeHeld its nodes as last shown, by name: held, the nodes
	// keep their order as delays come in (holdOrder), and sort again once
	// it leaves. heldFor is the route and order they were sorted for.
	nodeHold bool
	nodeHeld []string
	heldFor  string
	// picking is the route whose 自动最快 range is being picked by hand:
	// its node list then has every node the regions and sources allow,
	// and a click ticks one instead of fixing on it.
	picking string
	// pickOrder is the picking list's order of nodes, kept from when the
	// picking began: ticking a node, and the results that come back while
	// it is ticked, change the numbers and not where a row is (#376).
	// pickFor is the route it belongs to, and pickSortBy is the order it
	// was frozen with.
	pickOrder  []string
	pickFor    string
	pickSortBy string
	// The 地区 row: the common regions being chosen.
	regionsEdit bool
	// 测速's menu in the node list: delay or downloads.
	testOpen bool
	// The test sites dialog of the route being looked at.
	targetsOpen bool
	targetsNew  string
	targetsErr  string
	// The download test's dialog: open while it asks, with what it would
	// test.
	bwOpen bool
	bwPlan bandwidthPlan
	// The developer tools in the 模式 cell: the list shown, and the change
	// waiting for its second click.
	toolsList bool
	// goSec is the section of the open 接管 cell to bring into view:
	// "lan", "tools", "dev" or "sources"; "" for its top.
	goSec      string
	toolArmed  string
	toolsArmed bool
	toolsAt    time.Time
	tools      toolsUI // the preview before a write, and the tests' results
	// The download sources under them: the list shown, and the source
	// whose other ways are listed.
	srcList bool
	srcOpen string
	srcAt   time.Time
	// paused holds 刚刚's events as they were when it was paused; nil while
	// they run.
	paused []Event
	// legendW is how wide the map's legend was last laid out: the places
	// are fitted left of it.
	legendW float32
	// winW and winH are the window's size the board was last built for.
	winW, winH float32
	// short: the board is a short one (shortBoard), whose route groups
	// scroll rather than fold into a row of how many more.
	short bool
	// column: the board is one column that scrolls (columnBoard), as a
	// tablet held upright has it. colScroll is its scroll; colY where it
	// was as a cell opened, which the open board is laid at, so the cells
	// fly from where they showed and back.
	column    bool
	colScroll ui.ScrollState
	colY      float32
	// listFrom is the board's width of 分组策略 as it opens, which its
	// list narrows from; 0 once it has.
	listFrom float32
	// listIn is how far what 分组策略's list has that the board's lacks
	// has come in, 0 to 1 (slideIn).
	listIn float32
	// heroBarExitW is the exit's width at the bar's size, as last drawn.
	heroBarExitW float32
	hist         []Tick   // the last 90 seconds
	ana          anaState // the expanded 分析's range (ui_ana.go)

	// What each cell showed in the last frame, and a view folding away.
	shown   map[string]shownView
	leaving map[string]leavingView
	// How much of each view of a cell shows, by cell and view, as of the
	// last frame: a view turned back on its way folds or opens again from
	// there, not from all or nothing.
	showing  map[string]map[string]float32
	viewSize map[string]ui.Rect // each cell's arriving view, the frame before
	// The expanded map's cards: the view they came in for, till they have
	// faded after it.
	cardsAt time.Time
	// When the board last took another layout, and whether that turned
	// its cells back on their way; boxAnim is how its boxes move now.
	boardX    string
	boardAt   time.Time
	boardTurn bool
	boxAnim   *ui.Animation

	// Where each shared piece's copy was, by cell and key (share), as of
	// the frame it was built: frame counts the board's frames.
	copies map[string]shareRec
	frame  int
	// The shared pieces in place, in the order a frame builds them: an
	// Element is not kept beyond the call that built it.
	pieces []*ui.Handle
	placed int

	// devNetsShown's answer, and what it was for.
	dev, devKnown bool
	devAt         devNetsKey

	mapView mapView               // the expanded map's pan and zoom
	eases   map[string]*paintEase // the map's values eased as it paints (ui_map.go)
	pinch   homePinch             // the touchpad pinch going on (ui_pinch.go)
	walls   map[string]*wallPaths // twisted borders' paths, by cell
	lines   map[string]*linePaths
}

type shownView struct {
	view  string
	size  ui.Rect
	since time.Time
}

type leavingView struct {
	shownView
	start time.Time
}

func newHomeUI() homeUI {
	return homeUI{shown: map[string]shownView{}, leaving: map[string]leavingView{}, copies: map[string]shareRec{}}
}

func (h *homeUI) pushTick(t Tick) {
	h.hist = append(h.hist, t)
	if len(h.hist) > 90 {
		h.hist = h.hist[len(h.hist)-90:]
	}
}

// moved says whether any second of the history carried traffic.
func (h *homeUI) moved() bool {
	for _, t := range h.hist {
		if t.Down > 0 || t.Up > 0 {
			return true
		}
	}
	return false
}

// Matches: identities shared between a cell's views.
type exitMatch struct{ route string }
type modeMatch struct{}
type entryMatch struct{ id string }
type modeWordMatch struct{ mode string }
type routeNameMatch struct{ route string }
type swatchMatch struct{ route string }
type speedMatch struct{}
type appMatch struct{ app string }
type heroStateMatch struct{}
type heroSwitchMatch struct{}
type logoMatch struct{}
type delayMatch struct{ route string }
type rateMatch struct{ app string }
type eventMatch struct{ key string }

// A cell's title (its kicker) is one element for all its views, drawn by
// the cell above them: it moves with the cell's box as part of it, and
// eases to where each view puts it with a transition relative to the cell.
// Flying it between views instead chases a target the moving cell keeps
// moving, and lags. Views keep an invisible stand-in for their layout and
// say here where the title goes: kickAt is the offset of the next one,
// which pad, compact and detailHead set; cellKicker fills kickNow.
type kickSpot struct {
	text string
	x, y float32
}

var (
	kickAt  ui.Point
	kickNow *kickSpot
)

// noFly is set while a leaving view builds: its pieces must not claim the
// identities the arriving view flies with (one element per Match).
var noFly bool

// arriving is set while a view that just appeared builds. Only arriving
// pieces fly: a piece that flies from one that also flies would carry a
// fading copy of it along, a cross-fade, so pieces at rest do not fly.
var arriving bool

func fly(m any) ui.ElementTransition {
	if noFly {
		return ui.ElementTransition{Duration: -1}
	}
	t := ui.ElementTransition{Animation: &motion, Match: m, Fly: arriving}
	if _, speed := m.(speedMatch); speed && onAndroid {
		// The speed's width changes with its digits every second: eased,
		// each tick would build the window again for half a second, for a
		// line that draws the same at either width. It still flies and
		// moves as the others do.
		t.Position, t.Colors, t.Shadows = true, true, true
	}
	return t
}

const foldOut = 200 * time.Millisecond

// leaveFade is how a leaving view fades: done before the shared pieces
// leaving it have gone a third of their way.
var leaveFade = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}

// flyAlpha hides shared pieces in a leaving view: their arriving twins
// are already flying, and each must show once.
func flyAlpha() float32 {
	if noFly {
		return 0
	}
	return 1
}

var morphText = ui.ContentTransition{Morph: true}

// Shared pieces, as the exit's name or an app's, are in several views of
// a cell. Like the cell's title, one element shows each on its way between
// views: a copy of it drawn by the cell over its views, which moves with
// the cell's box as part of it and eases to where the arriving view puts
// it, relative to the cell. A Match flying between the views would chase a
// target the moving cell keeps moving, and lag. The copy is built every
// frame, unseen at rest, so that its text morphs; the view's own piece is
// laid out in place, which says where the copy goes (LayoutBounds, of the
// frame before), and shows once the view has arrived.
type sharedPiece struct {
	key   string
	at    *ui.Handle // in place, in its view
	build func(c *ui.Context) ui.Element
	box   bool // a row's box: its copy changes size, not scale
	// scroll is the scroll it sits in, if its view marked one (scrollShares):
	// its copy goes as far as the scroll does, at once.
	scroll *ui.ScrollState
}

type shareRec struct {
	rel    ui.Rect // relative to the view
	frame  int
	moving bool // still on its way: it shows until it lands, however long
	// fresh: first seen as its view arrives, a piece the leaving view
	// lacks; it has nowhere to fly from, and opens with its view instead,
	// its copy never drawn over the view's reveal.
	fresh bool
	since time.Time // when its cell took the view it was drawn for
	// The copy shows the arriving view's piece, laid out as that has it;
	// on a turn, the piece it showed before, as that was, fades out over
	// it rather than the words reflowing from one to the other.
	build  func(c *ui.Context) ui.Element
	old    func(c *ui.Context) ui.Element // the piece it showed before
	oldRel ui.Rect                        // that piece's place and size
	shown  time.Time                      // the view it last faded for
	// off is how far its scroll was scrolled as it was drawn, which the
	// next frame's layout is at; rel is then a place in the scroll's
	// content, not in the view, so that a scroll moves no copy on its way.
	off ui.Point
}

// shareTrace, if set, sees each copy on its way, and its piece in place,
// as of the frame before: for tests.
var shareTrace func(key string, copy, at ui.Rect)

// shareFrame, if set, sees each copy as it is drawn this frame, relative
// to its view: where it shows (scale taken in), where its piece is, and
// whether it shows at all: for tests.
var shareFrame func(key string, shows ui.Rect, target ui.Rect, move bool)

var (
	shareCell string        // the cell being built, "" outside one
	shareLift bool          // the arriving view lifts its pieces
	shared    []sharedPiece // the arriving view's
	leftOver  []sharedPiece // the leaving view's
	// shareScroll is the scroll the pieces being built sit in.
	shareScroll *ui.ScrollState
)

// scrollShares builds body, the content of the scroll sc, telling the
// shared pieces in it how far sc is scrolled: a scroll while they are on
// their way takes their copies as far, as it does the words around them,
// rather than them flying after it.
func scrollShares(sc ui.Element, body func()) ui.Element {
	st := ui.Local(sc, "share-scroll", func() ui.ScrollState { return ui.ScrollState{} })
	return sc.TrackScroll(st).Children(func() { withShareScroll(st, body) })
}

// withShareScroll builds body with st as the scroll its shared pieces sit
// in, for a scroll that tracks its state already.
func withShareScroll(st *ui.ScrollState, body func()) {
	was := shareScroll
	shareScroll = st
	body()
	shareScroll = was
}

// share builds a piece of key, shared between the views of the cell, in
// place, and notes it for the cell to show its copy; m is its Match, with
// which it still flies elsewhere, as between the board's states.
func (u *UI) share(c *ui.Context, m any, key string, build func(c *ui.Context) ui.Element) ui.Element {
	return u.sharePiece(c, m, key, build, false)
}

// shareMark is share for a group's color mark: its copy changes size
// rather than scaling, as a box's does, so that the compact view's bar
// down the side and the rows' square swatch turn into each other.
func (u *UI) shareMark(c *ui.Context, rid string, build func(c *ui.Context) ui.Element) ui.Element {
	return u.sharePiece(c, swatchMatch{rid}, "swatch:"+rid, build, true)
}

func (u *UI) sharePiece(c *ui.Context, m any, key string, build func(c *ui.Context) ui.Element, box bool) ui.Element {
	e := build(c)
	switch {
	case shareCell == "":
		return e.Transition(fly(m))
	case noFly:
		leftOver = append(leftOver, sharedPiece{key: key, at: u.home.place(e)})
		return e.Transition(fly(m))
	}
	shared = append(shared, sharedPiece{key: key, at: u.home.place(e), build: build, box: box, scroll: shareScroll})
	if u.home.flying(shareCell+"/"+key, shareLift) {
		return e.Opacity(0) // its copy shows it on its way
	}
	return e.Transition(fly(m))
}

// shareBox is share for a row's box, the piece that fills it: its copy
// takes the old box's size and eases to the new one's rather than scaling,
// so that a row's line travels and stretches as one piece, as the
// prototype's card ghosts do, while the row's words fly with share.
func (u *UI) shareBox(c *ui.Context, key string, build func(c *ui.Context) ui.Element) {
	e := build(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).IgnoreInput(true).AccessHidden(true)
	switch {
	case shareCell == "":
		return
	case noFly:
		leftOver = append(leftOver, sharedPiece{key: key, at: u.home.place(e)})
		return
	}
	shared = append(shared, sharedPiece{key: key, at: u.home.place(e), build: build, box: true, scroll: shareScroll})
	if u.home.flying(shareCell+"/"+key, shareLift) {
		e.Opacity(0)
	}
}

// rowLine is a route row's box: its line under it.
func rowLine(p *pal) func(c *ui.Context) ui.Element {
	return func(c *ui.Context) ui.Element {
		return ui.Box(c).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2)
	}
}

// steady returns was unless now is another place: an offset taken
// between two places in the window differs from frame to frame by a
// rounding error, and a target that changes, however little, starts its
// curve again (glide).
func steady(was, now ui.Rect) ui.Rect {
	const hair = 0.01
	if abs32(was.X-now.X) < hair && abs32(was.Y-now.Y) < hair && abs32(was.W-now.W) < hair && abs32(was.H-now.H) < hair {
		return was
	}
	return now
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// glide returns where the value name of e is on its way to v, easing
// there with motion, or there at once when !move. Pieces in a cell glide
// to their places in it rather than move with a Transition's Position,
// which heads for their place in the window, a target the moving cell
// keeps moving, restarting the curve every frame.
//
// Turned back on its way, as when a cell is opened and shut again
// quickly, a value takes the new target with a spring that keeps the
// velocity it had (AnimateTo keeps it for a spring, even a curve's): a
// curve would start again from rest, the piece stopping dead and
// setting off again, which jerks.
func glide(e ui.Element, name string, v float32, move bool) float32 {
	if !move {
		return e.Jump(name, v)
	}
	if !e.Settled(name) {
		return e.AnimateTo(name, v, turnBack)
	}
	return e.AnimateTo(name, v, motion)
}

// follow returns where the value name of a shared piece's copy is on its
// way to now, its piece's place, as glide does, but as an offset from that
// place, which eases to nothing: the place may drift as the view is laid
// out at the moving cell's size (a piece held to the bottom of a growing
// view moves with its bottom), and a copy gliding to it would set off
// again every frame and trail it. On a turn, as the cell takes another
// view, the offset takes up the jump from was, the place before, to now,
// so that the copy goes on from where it shows, and as fast.
func follow(e ui.Element, name string, was, now float32, turn, move bool) float32 {
	if !move {
		e.Jump(name, 0)
		return now
	}
	o := e.AnimateTo(name, 0, motion)
	if turn && was != now {
		a := motion
		if !e.Settled(name) {
			a = turnBack
		}
		// In the frame of the AnimateTo, the Jump keeps the velocity.
		e.Jump(name, o+was-now)
		o = e.AnimateTo(name, 0, a)
	}
	return now + o
}

// crossFade returns how far the copy e has faded from the piece it
// showed to the arriving one: on a turn (fades) it starts again from as
// much of the arriving one as showed, so that a cell turned back on its
// way goes on from the mix that showed, the two pieces swapping roles.
func crossFade(e ui.Element, fades, move bool) float32 {
	if !move {
		return e.Jump("xf", 1)
	}
	f := e.AnimateTo("xf", 1, fade)
	if fades {
		e.Jump("xf", 1-f)
		f = e.AnimateTo("xf", 1, fade)
	}
	return f
}

// fade is how long a copy takes to fade from one piece to the other: the
// first third of its way, before the two are far apart in size.
var fade = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseInOut}

// turnBack is the spring that takes over a glide turned on its way,
// without bouncing, and as quick as motion: critically damped, of a period
// of 320 ms, it keeps within 5% of motion's curve all the way. A spring of
// motion's 520 ms is a third slower in the first half: turned back, the
// boxes and the pieces flying in them then trailed the views, which open
// with motion, the rows showing in place while their names were still a
// third of the way off.
var turnBack = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}}

// place binds e, a shared piece in place, to a handle of this frame, by
// which drawShared finds it once its view is built.
func (h *homeUI) place(e ui.Element) *ui.Handle {
	if h.placed == len(h.pieces) {
		h.pieces = append(h.pieces, new(ui.Handle))
	}
	r := h.pieces[h.placed]
	h.placed++
	e.Bind(r)
	return r
}

func (h *homeUI) hadCopy(k string) bool {
	r, ok := h.copies[k]
	return ok && r.frame == h.frame-1
}

// flying reports whether the copy of k shows this frame rather than its
// piece in place: while its view arrives (lift), and after, until it has
// landed. A copy turned back late in the arrival lands after it, and
// handing over before would jump to the piece.
func (h *homeUI) flying(k string, lift bool) bool {
	return h.hadCopy(k) && !h.copies[k].fresh && (lift || h.copies[k].moving)
}

// drawShared draws the copies of the pieces of the arriving view in, a
// child of the cell at its top left, and hides those of the leaving view
// that the arriving one has. live tells that in is laid out at the moving
// cell's size, rather than its final one.
func (u *UI) drawShared(c *ui.Context, cell string, in ui.Element, lift, live bool) {
	h := &u.home
	keys := map[string]bool{}
	view := in.LayoutBounds()
	if h.viewSize == nil {
		h.viewSize = map[string]ui.Rect{}
	}
	// A view laid out at the moving cell's size (live), as the map is,
	// changes size frame by frame, and a piece in it that moves no more
	// than that drifts with it; the others are laid out at their final
	// sizes, and their pieces move only when laid out anew.
	vw := h.viewSize[cell]
	drift := float32(.5)
	if live {
		// Some pieces drift further than the view grows, as a line that
		// wraps anew: twice as far is still drift.
		drift += 2 * max(abs32(view.W-vw.W), abs32(view.H-vw.H))
	}
	h.viewSize[cell] = view
	for _, s := range shared {
		if keys[s.key] {
			// A piece of this key has its copy already: a second would take
			// the same keys (share-, share-old-), and draw over the first.
			continue
		}
		keys[s.key] = true
		k := cell + "/" + s.key
		had := h.hadCopy(k)
		rel := h.copies[k].rel
		was := rel
		// A flight starts, or turns, only when the cell takes another
		// view; between, its piece's place drifts as the view is laid
		// out at the moving cell's size, and the copy keeps to it.
		since := h.shown[cell].since
		turn := had && !h.copies[k].since.Equal(since)
		prev := h.copies[k]
		// It fades from the piece it showed to the arriving one as soon
		// as the cell takes the view, whether or not its place is known.
		fades := had && !prev.shown.Equal(since)
		old, oldRel := prev.old, prev.oldRel
		if fades {
			old, oldRel = prev.build, prev.rel
		}
		// In a scroll, its place is in the scroll's content: off is how far
		// the scroll is now, lay how far it was as the layout read here was
		// made, the frame before.
		var off ui.Point
		if s.scroll != nil {
			off = ui.Point{X: s.scroll.X, Y: s.scroll.Y}
		}
		lay := off
		if had {
			lay = prev.off
		}
		at := c.Resolve(*s.at)
		if b := at.LayoutBounds(); view.W > 0 && (b.W > 0 || b.H > 0) {
			rel = steady(rel, ui.Rect{X: b.X - view.X + lay.X, Y: b.Y - view.Y + lay.Y, W: b.W, H: b.H})
		} else if !had {
			continue // no place for it yet: its piece shows in place
		}
		move := h.flying(k, lift)
		// Moved further than the view's size changed, its piece was laid
		// out elsewhere, as a list flows anew: a turn too.
		jumped := had && max(abs32(rel.X-was.X), abs32(rel.Y-was.Y), abs32(rel.W-was.W), abs32(rel.H-was.H)) > drift
		// The old piece, under the arriving one, in a box of its own: a
		// piece may key itself, as the arriving one does in the cell.
		ob := ui.Box(c.Key("share-old-" + s.key)).Absolute().IgnoreInput(true).AccessHidden(true)
		xf := float32(1) // how far it has faded from the old piece
		if !s.box {
			xf = crossFade(ob, fades, move)
		}
		if old != nil && xf < 1 && oldRel.H > 0 {
			ob.Children(func() { old(c).Margin(0, 0, 0, 0).Fill() })
		} else {
			ob.Size(0, 0).Opacity(0)
		}
		cp := s.build(c.Key("share-" + s.key))
		if shareTrace != nil && move {
			shareTrace(k, cp.LayoutBounds(), at.LayoutBounds())
		}
		// Its place glides, and its size, below. Its place is as of the frame before; in a live view, which has
		// changed size since, it is where its drift takes it by now.
		to := rel
		if live && had && !turn && !jumped {
			to = ui.Rect{X: 2*rel.X - was.X, Y: 2*rel.Y - was.Y, W: 2*rel.W - was.W, H: 2*rel.H - was.H}
		}
		// Where the scroll has the content now: the copy and its place
		// move as far, the copy keeping its way to the place.
		to.X, to.Y = to.X-off.X, to.Y-off.Y
		// On a turn, it goes on from where it was drawn: at the offset then.
		x, y := follow(cp, "x", was.X-lay.X, to.X, turn || jumped, move), follow(cp, "y", was.Y-lay.Y, to.Y, turn || jumped, move)
		// Its size eases from the old piece's, as the prototype's ghosts
		// scale: a title that was 25 DIPs tall starts that tall.
		// The height it shows glides, not its scale: turned back on its
		// way, it goes on from the height it showed, where a scale taken
		// from the old piece's height would snap to that height first.
		// Each piece is laid out at its own size all the way and only
		// scaled, never laid out anew on its way: its words keep their
		// places in it, where a piece laid out at another width moves
		// them across and down as its line breaks or cuts off anew.
		sc, w, hh := float32(1), to.W, to.H
		shows := w * sc // how wide it shows
		switch {
		case s.box:
			w, hh = follow(cp, "w", was.W, to.W, turn || jumped, move), follow(cp, "h", was.H, to.H, turn || jumped, move)
			shows = w
		case to.H > 0:
			sh := follow(cp, "sh", was.H, to.H, turn || jumped, move)
			sc = sh / to.H
			shows = w * sc
			if old != nil && xf < 1 && oldRel.H > 0 {
				// It goes late, under the arriving one coming in: the
				// two, the same words often, never show fainter than
				// either, as two halves would.
				osc := sh / oldRel.H
				ob.Left(x).Top(y).Size(oldRel.W, oldRel.H).TransformOrigin(0, 0).Scale(osc, osc).Opacity(1 - xf*xf*xf)
				shows = shows*xf + oldRel.W*osc*(1-xf)
			}
		}
		op := float32(0)
		if move {
			op = xf
		}
		cp.Absolute().Left(x).Top(y).Size(w, hh).Margin(0, 0, 0, 0).TransformOrigin(0, 0).Scale(sc, sc).
			IgnoreInput(true).AccessHidden(true).Opacity(op)
		if shareFrame != nil {
			shareFrame(k, ui.Rect{X: x, Y: y, W: shows, H: hh * sc}, ui.Rect{X: rel.X - lay.X, Y: rel.Y - lay.Y, W: rel.W, H: rel.H}, move)
		}
		landed := cp.Settled("x") && cp.Settled("y") && cp.Settled("sh") && cp.Settled("w") && cp.Settled("h") && ob.Settled("xf")
		// New, or new as its view arrives (its cell may take the view
		// a pass after it shows), it is fresh till the view has arrived.
		fresh := !had || lift && h.copies[k].fresh
		if turn && was == rel {
			// Its new place isn't laid out yet: the turn is still to come.
			since = h.copies[k].since
		}
		h.copies[k] = shareRec{rel: rel, frame: h.frame, moving: move && !landed, fresh: fresh, since: since,
			build: s.build, old: old, oldRel: oldRel, shown: h.shown[cell].since, off: off}
	}
	for _, s := range leftOver {
		if keys[s.key] {
			c.Resolve(*s.at).Opacity(0)
		}
	}
	shared, leftOver = shared[:0], leftOver[:0]
}

// ---- Layout ----

type cell struct {
	id   string
	rows []int // rows 1–4
	cols []int // columns 1–3
}

// The board, in the order it is read: top left the switch, whether it
// takes over and where traffic leaves (主控), beside the map; under it how
// it takes over, the proxy's ways (开发者配置), beside the route groups;
// along the bottom the traffic and who is using it.
//
//	[主控][map ][map ]
//	[主控][map ][map ]
//	[代理][分组][分组]
//	[代理][分组][分组]
//	[代理][流量][连接]
var cells = []cell{
	{"hero", []int{1, 2}, []int{1}}, {"map", []int{1, 2}, []int{2, 3}},
	{"takeover", []int{3, 4, 5}, []int{1}}, {"routes", []int{3, 4}, []int{2, 3}},
	{"traffic", []int{5}, []int{2}}, {"apps", []int{5}, []int{3}},
}

const sqRow, sqCol = 78, 190

// shortBoard is the height under which the board is a short one: a phone
// on its side, or a tablet's window as short (never the desktop's, whose
// window is 660 high at least). Its tracks, shortCols and shortRows, give
// the hero room
// and squeeze who is using it and what just happened into strips along the
// bottom (normalView), as an open cell squeezes the others.
const shortBoard = 480

// Across the board's five rows, of 600: the hero over 230, 分组策略 over
// 240 (tall enough to list every group in a scroll, not squeezed into a
// strip) and the strip along the bottom 130.
var shortCols, shortRows = []float32{460, 300, 300}, []float32{150, 80, 190, 50, 130}

// columnBoard is the width under which the board, tall enough not to be
// a short one, is one column that scrolls: a tablet held upright, beside
// the rail (the phone's own home is under phoneWidth; the desktop's window
// is 960 wide at least). Two columns there left 主控's lines cut short and
// a third of the page empty under 开发者配置.
const columnBoard = 700

// columnOrder is the column's order: 主控, the map, 开发者配置, 分组策略,
// 流量 and 连接.
var columnOrder = []string{"hero", "map", "takeover", "routes", "traffic", "apps"}

// columnBoxes are the cells one under the other in a board w wide, each as
// tall as it needs (分组策略 every group), and the column's height.
func (u *UI) columnBoxes(w float32) (map[string]ui.Rect, float32) {
	groups := len(u.snap.Routes) + 1 // and 开发者网络's
	takeH := float32(250)
	if len(u.snap.Sources) > 0 {
		takeH += 48 // 下载源's row
	}
	hs := map[string]float32{
		"hero": 340, "map": max(260, w*.5), "takeover": takeH,
		"routes":  16 + 18 + 30 + routeRowH*float32(groups) + 12,
		"traffic": 210, "apps": 250,
	}
	out := map[string]ui.Rect{}
	var y float32
	for _, id := range columnOrder {
		out[id] = ui.Rect{Y: y, W: w, H: hs[id]}
		y += hs[id] + 1
	}
	return out, y - 1
}

// boardH is the board's height in the tracks' units.
const boardH = 686

// nCols, nRows are the board's tracks.
const nCols, nRows = 3, 5

// tracks are the board's column widths and row heights (relative) for the
// state: normal, or a cell expanded. The open cell's rows share what the
// squeezed rows, strips, leave. The map is twice the traffic's height.
func (u *UI) tracks(x string) (cols, rows []float32) {
	// 主控 and the map (rows 1–2) are two fifths of the board's height;
	// under them 开发者配置 (3–5), 分组策略 (3–4), and 流量 with 连接.
	cols, rows = []float32{400, 330, 330}, []float32{180, 94, 134, 138, 140}
	for _, c := range cells {
		if c.id != x {
			continue
		}
		big := (boardH - float32(nRows-len(c.rows))*sqRow) / float32(len(c.rows))
		for i := range rows {
			rows[i] = sqRow
			if slices.Contains(c.rows, i+1) {
				rows[i] = big
			}
		}
		// 主控 open picks a node from a list: it takes half of two of the
		// 接管 cell's squeezed rows too.
		if x == "hero" {
			rows[2], rows[3] = sqRow/2, sqRow/2
			rows[0] += sqRow / 2
			rows[1] += sqRow / 2
		}
		// Its columns share what the squeezed ones leave.
		wide := (1060 - float32(nCols-len(c.cols))*sqCol) / float32(len(c.cols))
		for i := range cols {
			cols[i] = sqCol
			if slices.Contains(c.cols, i+1) {
				cols[i] = wide
			}
		}
	}
	return cols, rows
}

// boxes turns tracks into cell rectangles for a board of w×h (1 DIP gaps).
func boxes(cols, rows []float32, w, h float32) map[string]ui.Rect {
	// sizes scales a to total less its gaps; at are where they start.
	sizes := func(a []float32, total float32) (out, at []float32) {
		var sum float32
		for _, v := range a {
			sum += v
		}
		gaps := float32(len(a) - 1)
		var x float32
		for _, v := range a {
			out = append(out, (total-gaps)*v/sum)
			at = append(at, x)
			x += out[len(out)-1] + 1
		}
		return out, at
	}
	cw, x := sizes(cols, w)
	rh, y := sizes(rows, h)
	out := map[string]ui.Rect{}
	for _, c := range cells {
		r := ui.Rect{X: x[c.cols[0]-1], Y: y[c.rows[0]-1]}
		for _, col := range c.cols {
			r.W += cw[col-1]
		}
		for _, row := range c.rows {
			r.H += rh[row-1]
		}
		r.W += float32(len(c.cols) - 1)
		r.H += float32(len(c.rows) - 1)
		out[c.id] = r
	}
	return out
}

// variant is the summary a squeezed cell shows, chosen from its size.
func variant(r ui.Rect) string {
	switch {
	case r.H < 120 && r.W < 260:
		return "mini"
	case r.H < 120:
		return "strip"
	case r.W < 260:
		return "column"
	}
	return "wide"
}

// ---- The board ----

func (u *UI) homePage(c *ui.Context, p *pal) {
	h := &u.home
	// Escape folds the open cell; only while one is open, so with the
	// board whole it puts the window away (view). The routes cell shows its
	// list and a group side by side, so it has no step back of its own.
	// While a rule is being edited in it, Escape ends the editing first.
	// On a service's page in 分组规则, Escape goes back to the list first.
	if (h.x != "" || h.sub != "") && u.routes.editing == "" {
		c.OnWindowShortcut(0, ui.KeyEscape, func() {
			if h.x == "routes" && h.dtab == "rules" && u.routes.svc != "" {
				u.popService()
				return
			}
			h.x, h.sub = "", ""
		})
	}
	// The lines between the cells are the board showing through the gaps,
	// or, twisted, drawn over them.
	twisted := u.shownSettings().Borders == "twisted"
	board := ui.Box(c).Grow(1).Background(p.hair).Clip()
	if twisted {
		board.Background(p.paper)
	} else {
		h.walls, h.lines = nil, nil
	}
	// The board's size is the last frame's. A board that had no last frame
	// (the window just opened, or the page was just come back to) is the
	// window under the title bar: a size made up here would show the board
	// through the cells' end for a frame and then move every cell to its
	// place, which reads as a blank strip and a bounce.
	r := board.LayoutBounds()
	w, hh := r.W, r.H
	// When the window changes size, the last frame's board is the old
	// one: build once more, so that the board takes the new size even if
	// nothing else moves after it.
	if ww, wh := c.Size(); ww != h.winW || wh != h.winH {
		if h.winW != 0 {
			c.Invalidate()
		}
		h.winW, h.winH = ww, wh
	}
	if w <= 0 {
		w, hh = c.Size()
		hh -= titleBarHeight(c)
	}
	// Turned back on their way, as when a cell is opened and shut again
	// quickly, the boxes keep their velocity (turnBack) rather than stop
	// dead and set off again.
	if now := c.Now(); h.x != h.boardX {
		h.boardTurn = !h.boardAt.IsZero() && now.Sub(h.boardAt) < motion.Duration
		h.boardX, h.boardAt = h.x, now
	}
	h.boxAnim = &motion
	if h.boardTurn {
		h.boxAnim = &turnBack
	}
	cols, rows := u.tracks(h.x)
	ncols, nrows := u.tracks("")
	h.short = hh < shortBoard
	if hh < shortBoard && h.x == "" {
		cols, rows = shortCols, shortRows
	}
	if hh < shortBoard {
		ncols, nrows = shortCols, shortRows
	}
	final := boxes(cols, rows, w, hh)
	normal := boxes(ncols, nrows, w, hh)
	// Upright on a tablet, one column that scrolls; a cell opens over the
	// page where it is scrolled to, the page's size, the others staying as
	// they are under it, and the page stays there while it is open.
	wasColumn := h.column
	h.column = w > 0 && w < columnBoard && hh >= shortBoard
	contentH := hh
	if h.column {
		col, colH := u.columnBoxes(w)
		normal, contentH = col, max(colH, hh)
		if !wasColumn {
			h.colScroll.Y = 0
		}
		if h.x == "" {
			final, h.colY = col, h.colScroll.Y
		} else {
			h.colScroll.Y = h.colY
			final = maps.Clone(col)
			final[h.x] = ui.Rect{Y: h.colY, W: w, H: hh}
		}
	}
	h.frame++
	h.placed = 0
	for k, r := range h.copies {
		if r.frame < h.frame-1 {
			delete(h.copies, k)
		}
	}
	inner := func() {
		for _, cl := range cells {
			if h.column && cl.id == h.x {
				continue // last, over the others
			}
			u.cell(c, p, cl, final[cl.id], normal[cl.id])
		}
		for _, cl := range cells {
			if h.column && cl.id == h.x {
				u.cell(c, p, cl, final[cl.id], normal[cl.id])
			}
		}
		if !twisted {
			return
		}
		// Over the cells, as they are drawn on the cells' edges: the lines,
		// then the walls over them.
		for _, cl := range cells {
			h.line(c, p, cl.id, final[cl.id], w, contentH)
		}
		for _, cl := range cells {
			h.wall(c, p, cl.id, final[cl.id], w, contentH)
		}
	}
	board.Children(func() {
		if h.column {
			ui.Scroll(c.Key("column")).Absolute().Fill().TrackScroll(&h.colScroll).Children(func() {
				ui.Box(c.Key("column-in")).Width(w).Height(contentH).Children(inner)
			})
		} else {
			inner()
		}
		// The gateway's automatic step, which its switch in the hero, on
		// the board or open, asks in.
		if gatewaySupported() {
			u.gwAutoDialog(c, p)
		}
	})
}

func (u *UI) cell(c *ui.Context, p *pal, cl cell, box, normalBox ui.Rect) {
	h := &u.home
	v := "normal"
	if h.x == cl.id {
		v = "expanded"
	} else if h.x != "" && !h.column { // in the column, the open one covers the others
		v = "compact"
	}
	e := ui.ButtonBase(c.Key(cl.id)).Absolute().Left(box.X).Top(box.Y).Size(box.W, box.H).Clip().
		Background(p.paper).Transition(ui.ElementTransition{Animation: h.boxAnim, Colors: true, Position: true, Size: true}).
		FocusRingOffset(-3) // inside: the board clips what goes past a cell, and Tab's ring on a cell showed nowhere
	if v == "expanded" {
		// Open, the cell is a place, not a button: what is in it must
		// reach assistive technology, which a button's insides don't.
		e.Background(p.sheet).Cursor(ui.CursorDefault).Role(ui.RoleRegion)
	} else if e.Hovered() {
		e.Background(p.paper.Mix(p.ink, .035))
	}
	if v != "expanded" && cl.id != "map" || cl.id == "map" && v != "expanded" {
		e.OnClick(func() { u.home.x, u.home.sub, u.home.query, u.home.region = cl.id, "", "", "" })
	} else if cl.id == "map" || cl.id == "apps" || cl.id == "traffic" || cl.id == "hero" || cl.id == "takeover" {
		// Open, a press where nothing in it answers puts it back.
		e.OnClick(func() { u.home.x, u.home.sub = "", "" })
	}
	u.pinchCell(e, cl.id, v)
	e.Children(func() {
		if cl.id == "map" {
			// The map stays one view that grows, but its speed is a piece
			// shared between the views, so it travels as the others do.
			now := c.Now()
			cur := h.shown[cl.id]
			if cur.view != v || cur.since.IsZero() {
				cur.since = now
			}
			h.shown[cl.id] = shownView{view: v, size: box, since: cur.since}
			lift := now.Sub(cur.since) < 700*time.Millisecond
			if lift {
				c.After(100 * time.Millisecond) // rebuild once it has arrived
			}
			shareCell, shareLift = cl.id, lift
			in := u.anaCell(c, p, v, box)
			shareCell, shareLift = "", false
			u.drawShared(c, cl.id, in, lift, true)
			return
		}
		// One view at a time, each laid out at its final size, so nothing
		// reflows while the cell moves. The old view folds up like a
		// drawer at its own size; the new one opens top-down in place.
		shareCell = cl.id
		defer func() { shareCell = "" }()
		size := normalBox
		if v != "normal" {
			size = box
		}
		now := c.Now()
		if prev, ok := h.shown[cl.id]; ok && prev.view != v {
			h.leaving[cl.id] = leavingView{shownView: prev, start: now}
		}
		cur := h.shown[cl.id]
		if cur.view != v || cur.since.IsZero() {
			cur.since = now
		}
		h.shown[cl.id] = shownView{view: v, size: size, since: cur.since}
		// 分组策略 opening keeps its list on the screen: the list narrows
		// from the right to its column (routesExpanded) rather than the
		// board's list folding up and the new one opening top-down.
		narrows := cl.id == "routes" && v == "expanded"
		if lv, ok := h.leaving[cl.id]; ok && narrows && lv.view == "normal" {
			h.listFrom = lv.size.W
			delete(h.leaving, cl.id)
		}
		was := h.showing[cl.id]
		showing := map[string]float32{}
		if h.showing == nil {
			h.showing = map[string]map[string]float32{}
		}
		h.showing[cl.id] = showing
		gone := float32(1) // how far the leaving view has gone
		if lv, ok := h.leaving[cl.id]; ok {
			if now.Sub(lv.start) < foldOut+50*time.Millisecond && lv.view != v {
				out := ui.Column(c.Key("leaving-"+lv.view)).Absolute().Left(0).Top(0).Size(lv.size.W, lv.size.H).IgnoreInput(true).AccessHidden(true)
				q := out.AnimateTo("fold", 0, ui.Animation{Duration: foldOut, Ease: ui.EaseIn})
				f := out.AnimateTo("fade", 0, leaveFade)
				if now.Equal(lv.start) {
					// It folds from as much of it as showed: a view
					// still opening folds from there, not whole.
					from, ok := was[lv.view]
					if !ok {
						from = 1
					}
					out.Jump("fold", from)
					q = out.AnimateTo("fold", 0, ui.Animation{Duration: foldOut, Ease: ui.EaseIn})
					out.Jump("fade", from)
					f = out.AnimateTo("fade", 0, leaveFade)
				}
				// It fades out quickly and as a whole, before the shared
				// pieces flying out of it are far: folding alone, its top
				// would show longest, where those pieces cross it.
				showing[lv.view] = min(q, f)
				gone = max(0, 1-2*f)
				out.ClipInsetPercent(0, 0, (1-q)*100, 0, 0).Translate(0, -6*(1-q)).Opacity(f * f)
				noFly = true
				out.Children(func() { u.viewOf(c, p, cl.id, lv.view, lv.size) })
				noFly = false
				c.After(16 * time.Millisecond)
			} else {
				delete(h.leaving, cl.id)
			}
		}
		in := ui.Column(c.Key(v)).Absolute().Left(0).Top(0).Size(size.W, size.H)
		open := motion
		open.Delay = 50 * time.Millisecond // the leaving view's fade is under way
		reveal := in.AnimateTo("open", 1, open)
		if _, fresh := h.leaving[cl.id]; fresh && reveal == 1 {
			// A view called back as it folds opens again from as much
			// of it as still shows, at once.
			from := was[v]
			if from > 0 {
				open.Delay = 0
			}
			reveal = in.Jump("open", from)
			reveal = in.AnimateTo("open", 1, open)
		}
		// What isn't shared opens only as the leaving view goes, so that
		// the two never show over each other, as two lists of the same
		// rows would when the cell is turned back quickly.
		reveal = min(reveal, gone)
		showing[v] = reveal
		if !narrows {
			// It fades in as it opens, late: what it has alone shows in
			// place at once, while the shared pieces are still on their
			// way to theirs among it, and at full strength the two run
			// over each other.
			in.ClipInsetPercent(0, 0, (1-reveal)*100, 0, 0).Translate(0, -6*(1-reveal)).Opacity(reveal * reveal)
		}
		arriving = now.Sub(h.shown[cl.id].since) < 700*time.Millisecond
		if arriving {
			c.After(100 * time.Millisecond) // rebuild once it has arrived
		}
		kickNow = nil
		lift := arriving
		shareLift = lift
		in.Children(func() { u.viewOf(c, p, cl.id, v, box) })
		arriving, shareLift = false, false
		u.drawShared(c, cl.id, in, lift, false)
		if k := kickNow; k != nil {
			kickNow = nil
			t := kicker(c.Key("kicker"), p, k.text)
			t.Absolute().Left(glide(t, "x", k.x, true)).Top(glide(t, "y", k.y, true)).NoWrap().IgnoreInput(true).ContentTransition(morphText)
		}
	})
}

// The focused cell's wall: its edge, drawn as the logo's line, thick and
// bending. Inside the line is the cell; outside, its neighbors. Edges on the
// board's border are drawn a little inside, so that the line shows whole.
const (
	wallWidth = 2   // the line, DIPs
	wallSwing = 2.6 // how far it bends to either side of the edge
	wallWave  = 46  // DIPs from one bulge to the next, about
	wallRound = 12  // the corners' radius
	wallInk   = .5  // how strong the line is, of the ink
	wallReach = wallSwing + wallWidth/2 + 1.5
)

// wall draws the wall of cell id, at box on a board w×h: it twists in as
// the cell takes the focus and untwists as it gives it up, its bulges
// rolling along the edge as they swell or settle.
func (h *homeUI) wall(c *ui.Context, p *pal, id string, box ui.Rect, w, hh float32) {
	m := float32(wallReach)
	e := ui.Box(c.Key("wall-"+id)).Absolute().Left(box.X-m).Top(box.Y-m).Size(box.W+2*m, box.H+2*m).
		IgnoreInput(true).AccessHidden(true).Transition(ui.ElementTransition{Animation: h.boxAnim, Position: true, Size: true})
	on := h.x == id
	twist := motion
	twist.Duration = 640 * time.Millisecond
	if on {
		twist.Delay = 110 * time.Millisecond
	}
	k := e.AnimateTo("twist", map[bool]float32{false: 0, true: 1}[on], twist)
	if k <= 0 {
		delete(h.walls, id)
		return
	}
	if h.walls == nil {
		h.walls = map[string]*wallPaths{}
	}
	wp := h.walls[id]
	if wp == nil {
		wp = &wallPaths{}
		h.walls[id] = wp
	}
	// Which sides are on the board's border, from the box at rest.
	left, top, right, bottom := box.X < .5, box.Y < .5, box.X+box.W > w-.5, box.Y+box.H > hh-.5
	e.Draw(func(pt *ui.Painter, r ui.Rect) {
		cell := ui.Rect{X: r.X + m, Y: r.Y + m, W: r.W - 2*m, H: r.H - 2*m}
		base := cell
		if left {
			base.X, base.W = base.X+m, base.W-m
		}
		if top {
			base.Y, base.H = base.Y+m, base.H-m
		}
		if right {
			base.W -= m
		}
		if bottom {
			base.H -= m
		}
		if key := [5]float32{base.X, base.Y, base.W, base.H, k}; key != wp.key || cell != wp.cell {
			wp.key, wp.cell = key, cell
			wp.build(cell, base, wallSwing*k, float64(1-k)*2.5*math.Pi)
		}
		// Side by side, so that each shape is a strip along an edge, not as
		// large as the cell: the shapes are rasterized anew as they change.
		// The line is opaque, so that where the sides meet doesn't darken.
		ink := p.sheet.Mix(p.ink, wallInk).Alpha(min(1, 2*k))
		for i := range 4 {
			pt.FillPath(&wp.out[i], p.paper.Alpha(k))
			pt.FillPath(&wp.in[i], p.sheet.Alpha(k))
		}
		for i := range 4 {
			pt.StrokePath(&wp.wall[i], wallWidth*(.5+.5*k), ink)
		}
	})
}

// wallPaths are a wall's paths by side (top, right, bottom, left), kept
// while it stays put: the board is drawn often, a wall seldom changes.
type wallPaths struct {
	key           [5]float32
	cell          ui.Rect
	wall, out, in [4]ui.Path
}

// build makes the wall round cell, bending about base: the line; the paper
// outside it, over the gap past the cell's edge and its line; and the sheet
// inside it, where it bulges past the cell's edge.
func (wp *wallPaths) build(cell, base ui.Rect, swing float32, roll float64) {
	line, cuts := wobblyFrame(base, wallRound, swing, wallWave, roll)
	n := len(line)
	if n == 0 {
		for i := range 4 {
			wp.wall[i].Reset()
			wp.out[i].Reset()
			wp.in[i].Reset()
		}
		return
	}
	reach := float32(lineReach)
	// The outer corners, clockwise from the top left's.
	outer := [4][2]float32{
		{cell.X - reach, cell.Y - reach}, {cell.X + cell.W + reach, cell.Y - reach},
		{cell.X + cell.W + reach, cell.Y + cell.H + reach}, {cell.X - reach, cell.Y + cell.H + reach},
	}
	// past puts q on the cell's edge on side i unless it is past it.
	past := func(i int, q [2]float32) ([2]float32, bool) {
		switch i {
		case 0:
			return [2]float32{q[0], min(q[1], cell.Y)}, q[1] < cell.Y
		case 1:
			return [2]float32{max(q[0], cell.X+cell.W), q[1]}, q[0] > cell.X+cell.W
		case 2:
			return [2]float32{q[0], max(q[1], cell.Y+cell.H)}, q[1] > cell.Y+cell.H
		}
		return [2]float32{min(q[0], cell.X), q[1]}, q[0] < cell.X
	}
	for i := range 4 {
		// Side i runs from the middle of the corner before it to that of
		// the corner after.
		from, to := cuts[(i+3)%4], cuts[i]
		if to < from {
			to += n
		}
		side := make([][2]float32, 0, to-from+1)
		for j := from; j <= to; j++ {
			side = append(side, line[j%n])
		}
		w := wp.wall[i].Reset()
		w.MoveTo(side[0][0], side[0][1])
		for j := 1; j < len(side)-1; j++ {
			w.QuadTo(side[j][0], side[j][1], (side[j][0]+side[j+1][0])/2, (side[j][1]+side[j+1][1])/2)
		}
		w.LineTo(side[len(side)-1][0], side[len(side)-1][1])
		// Outside: between the line, its bulges in, and the outer edge.
		o := wp.out[i].Reset()
		o.MoveTo(side[0][0], side[0][1])
		for _, q := range side[1:] {
			o.LineTo(q[0], q[1])
		}
		o.LineTo(outer[(i+1)%4][0], outer[(i+1)%4][1]).LineTo(outer[i][0], outer[i][1]).Close()
		// Inside, past the cell's edge: between its bulges out and the edge.
		in := wp.in[i].Reset()
		bulges := false
		for j, q := range side {
			e, out := past(i, q)
			bulges = bulges || out
			if j == 0 {
				in.MoveTo(e[0], e[1])
			} else {
				in.LineTo(e[0], e[1])
			}
		}
		if !bulges {
			in.Reset()
			continue
		}
		last, _ := past(i, side[len(side)-1])
		first, _ := past(i, side[0])
		// Back along the edge.
		if i%2 == 0 {
			in.LineTo(last[0], cellEdge(cell, i)).LineTo(first[0], cellEdge(cell, i))
		} else {
			in.LineTo(cellEdge(cell, i), last[1]).LineTo(cellEdge(cell, i), first[1])
		}
		in.Close()
	}
}

// cellEdge is where side i of cell is: its y for the top and bottom, its x
// for the right and left.
func cellEdge(cell ui.Rect, i int) float32 {
	switch i {
	case 0:
		return cell.Y
	case 1:
		return cell.X + cell.W
	case 2:
		return cell.Y + cell.H
	}
	return cell.X
}

// wobblyFrame is the rounded rectangle r, corners rad, its line swung swing
// to either side of the edge about every wave DIPs, as points eight a wave,
// clockwise from the top's left end; cuts are the indexes of the middles of
// the corners, clockwise from the top right's. The bulges go round a whole
// number of times, so the line meets itself smoothly; a slower second wave
// makes them unequal, as a drawn line's are. roll moves them along the
// edge, in radians of a wave.
func wobblyFrame(r ui.Rect, rad, swing, wave float32, roll float64) (pts [][2]float32, cuts [4]int) {
	rad = min(rad, r.W/2, r.H/2)
	if rad < 0 {
		return nil, cuts
	}
	sw, sh := float64(r.W-2*rad), float64(r.H-2*rad)
	R := float64(rad)
	arc := math.Pi / 2 * R
	total := 2*(sw+sh) + 4*arc
	if total <= 0 {
		return nil, cuts
	}
	k := math.Max(3, math.Round(total/float64(wave)))
	x0, y0 := float64(r.X), float64(r.Y)
	// at is the point s along the edge and the outward normal there.
	at := func(s float64) (x, y, nx, ny float64) {
		corner := func(cx, cy, from float64) (float64, float64, float64, float64) {
			a := from + s/R
			return cx + R*math.Cos(a), cy + R*math.Sin(a), math.Cos(a), math.Sin(a)
		}
		if s < sw {
			return x0 + R + s, y0, 0, -1
		}
		if s -= sw; s < arc {
			return corner(x0+R+sw, y0+R, -math.Pi/2)
		}
		if s -= arc; s < sh {
			return x0 + 2*R + sw, y0 + R + s, 1, 0
		}
		if s -= sh; s < arc {
			return corner(x0+R+sw, y0+R+sh, 0)
		}
		if s -= arc; s < sw {
			return x0 + R + sw - s, y0 + 2*R + sh, 0, 1
		}
		if s -= sw; s < arc {
			return corner(x0+R, y0+R+sh, math.Pi/2)
		}
		if s -= arc; s < sh {
			return x0, y0 + R + sh - s, -1, 0
		}
		s -= sh
		return corner(x0+R, y0+R, math.Pi)
	}
	n := int(k) * 8
	pts = make([][2]float32, n)
	for i := range pts {
		s := total * float64(i) / float64(n)
		x, y, nx, ny := at(s)
		t := 2 * math.Pi * s / total
		d := float64(swing) * (.8*math.Sin(k*t+roll) + .2*math.Sin(math.Round(k/3)*t+1-roll/2))
		pts[i] = [2]float32{float32(x + nx*d), float32(y + ny*d)}
	}
	for i, s := range [4]float64{sw + arc/2, sw + sh + arc*1.5, 2*sw + sh + arc*2.5, 2*sw + 2*sh + arc*3.5} {
		cuts[i] = int(math.Round(s/total*float64(n))) % n
	}
	return pts, cuts
}

// The twisted lines between the cells: thin, bending less, their bulges
// fixed to the board so that they stay put as the cells move.
const (
	lineSwing = 1.4
	lineReach = lineSwing + 2 // how far past a cell's edge its line goes
)

// line draws the twisted lines of cell id, at box on a board w×h: its right
// and bottom edges, unless they are the board's, so that each line between
// two cells is drawn once.
func (h *homeUI) line(c *ui.Context, p *pal, id string, box ui.Rect, w, hh float32) {
	left, top := box.X < .5, box.Y < .5
	right, bottom := box.X+box.W > w-.5, box.Y+box.H > hh-.5
	if right && bottom {
		return
	}
	if h.lines == nil {
		h.lines = map[string]*linePaths{}
	}
	lp := h.lines[id]
	if lp == nil {
		lp = &linePaths{}
		h.lines[id] = lp
	}
	m := float32(lineReach)
	col := p.hair.Over(p.paper) // opaque, so that lines crossing don't darken
	ui.Box(c.Key("line-"+id)).Absolute().Left(box.X-m).Top(box.Y-m).Size(box.W+2*m, box.H+2*m).
		IgnoreInput(true).AccessHidden(true).Transition(ui.ElementTransition{Animation: h.boxAnim, Position: true, Size: true}).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			cell := ui.Rect{X: r.X + m, Y: r.Y + m, W: r.W - 2*m, H: r.H - 2*m}
			if cell != lp.cell {
				lp.cell = cell
				lp.path.Reset()
				// The gaps' middles round the cell. A line ends where it meets
				// the line across it, which bends about the gap too: both lines
				// pass there, so they join. At the board's border it runs off.
				lx, ty := cell.X-.5, cell.Y-.5
				rx, by := cell.X+cell.W+.5, cell.Y+cell.H+.5
				meet := func(x, y float32) [2]float32 { return [2]float32{x + lineBend(y), y + lineBend(x)} }
				off := func(x, y float32, down bool) [2]float32 {
					if down {
						return [2]float32{x + lineBend(y), y}
					}
					return [2]float32{x, y + lineBend(x)}
				}
				if !right {
					from, to := meet(rx, ty), meet(rx, by)
					if top {
						from = off(rx, cell.Y-m, true)
					}
					if bottom {
						to = off(rx, cell.Y+cell.H+m, true)
					}
					wavyLine(&lp.path, rx, from, to, true)
				}
				if !bottom {
					from, to := meet(lx, by), meet(rx, by)
					if left {
						from = off(cell.X-m, by, false)
					}
					if right {
						to = off(cell.X+cell.W+m, by, false)
					}
					wavyLine(&lp.path, by, from, to, false)
				}
			}
			pt.StrokePath(&lp.path, 1, col)
		})
}

// linePaths are a cell's twisted lines, kept while it stays put.
type linePaths struct {
	cell ui.Rect
	path ui.Path
}

// lineBend is how far a twisted line at t along the board's x (or y) bends
// from its gap: the bulges are the board's, not the line's, so that a line
// moved along keeps them where they were, and lines that cross meet.
func lineBend(t float32) float32 {
	u := 2 * math.Pi * float64(t) / wallWave
	return lineSwing * float32(.8*math.Sin(u)+.2*math.Sin(u/3+1))
}

// wavyLine adds to path the twisted line of the gap at gap along the
// board's y (or, down, its x), from a to b: across the board, or down it.
func wavyLine(path *ui.Path, gap float32, a, b [2]float32, down bool) {
	along := func(q [2]float32) float32 {
		if down {
			return q[1]
		}
		return q[0]
	}
	at := func(t float32) [2]float32 {
		if down {
			return [2]float32{gap + lineBend(t), t}
		}
		return [2]float32{t, gap + lineBend(t)}
	}
	pts := [][2]float32{a}
	step := float32(wallWave) / 8
	ta, tb := along(a), along(b)
	for t := float32(math.Floor(float64(ta/step))+1) * step; t < tb-step/4; t += step {
		pts = append(pts, at(t))
	}
	pts = append(pts, b)
	path.MoveTo(pts[0][0], pts[0][1])
	for i := 1; i < len(pts)-1; i++ {
		path.QuadTo(pts[i][0], pts[i][1], (pts[i][0]+pts[i+1][0])/2, (pts[i][1]+pts[i+1][1])/2)
	}
	path.LineTo(b[0], b[1])
}

func (u *UI) viewOf(c *ui.Context, p *pal, id, v string, box ui.Rect) {
	switch v {
	case "normal":
		u.normalView(c, p, id, box)
	case "compact":
		u.compactView(c, p, id, variant(box))
	default:
		u.expandedView(c, p, id, box.W)
	}
}

func (u *UI) normalView(c *ui.Context, p *pal, id string, box ui.Rect) {
	if u.phone.shown { // a phone's own board (ui_phone_home.go)
		u.phoneCellNormal(c, p, id, box)
		return
	}
	// On a short board (shortRows), a cell too short for its view shows
	// its strip, as squeezed.
	if box.H < 120 && id != "hero" {
		u.compactView(c, p, id, variant(box))
		return
	}
	switch id {
	case "hero":
		u.heroNormal(c, p)
	case "routes":
		u.routesNormal(c, p, box.W, box.H)
	case "apps":
		u.appsNormal(c, p, box)
	case "traffic":
		u.trafficNormal(c, p, box)
	case "takeover":
		if u.home.short {
			// A phone on its side: its rows scroll, as 分组策略's do,
			// rather than the last showing half.
			scrollShares(ui.Scroll(c.Key("takeover-scroll")).Grow(1).Basis(0).MinHeight(0), func() { u.takeoverNormal(c, p) })
			return
		}
		u.takeoverNormal(c, p)
	}
}

func (u *UI) expandedView(c *ui.Context, p *pal, id string, w float32) {
	if u.phone.shown {
		u.phoneCellExpanded(c, p, id, w)
		return
	}
	switch id {
	case "hero":
		u.heroExpanded(c, p, w)
	case "routes":
		u.routesExpanded(c, p, w)
	case "apps":
		u.appsExpanded(c, p)
	case "traffic":
		u.trafficExpanded(c, p, w)
	case "takeover":
		u.takeoverExpanded(c, p)
	}
}

// pad is the padding of a normal view.
func pad(c *ui.Context, top float32) ui.Element {
	kickAt = ui.Point{X: paneX, Y: top}
	return ui.Column(c).Fill().Padding(top, paneX, 18, paneX)
}

// cellKicker is the stand-in for the cell's title, at kickAt in its view.
func cellKicker(c *ui.Context, p *pal, cell, text string) ui.Element {
	if !noFly {
		kickNow = &kickSpot{text: text, x: kickAt.X, y: kickAt.Y}
	}
	return kicker(c, p, text).Opacity(0).AccessHidden(true)
}

// detailHead is the header of an expanded view: its label, a title, controls, and ×.
func (u *UI) detailHead(c *ui.Context, p *pal, cell, label string, title func(), right func()) {
	kickAt = ui.Point{X: paneX, Y: 16}
	// The label has a line of its own, so the controls and × center on the
	// title rather than on label and title together, which left them
	// floating between the two.
	ui.Column(c).Gap(4).Padding(16, paneX, 12, paneX).BorderWidth(0, 0, 1, 0).BorderColor(p.hair).Children(func() {
		cellKicker(c, p, cell, label)
		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Children(title)
			if right != nil {
				right()
			}
			iconBtn(c.Key("collapse"), p, "×", 18, i18n.T("收起", "Collapse")).Margin(-4, -6, -4, 0).OnClick(func() { u.home.x, u.home.sub = "", "" })
		})
	})
}

func detailTitle(c *ui.Context, p *pal, s string) ui.Element {
	return disp(ui.Text(c, s), p).FontSize(textTitle).FontWeight(700).TextColor(p.ink)
}

// ---- Compact summaries ----

// compact is a squeezed cell: a label, the value, and only what fits.
func (u *UI) compact(c *ui.Context, p *pal, v, cell, label string, value func(size float32), sub string, list func()) {
	u.compactWith(c, p, v, cell, label, nil, value, nil, sub, list)
}

// compactWith is compact with beside, drawn after the kicker, and trail,
// at the end of the value's line: the hero's state and its switch.
func (u *UI) compactWith(c *ui.Context, p *pal, v, cell, label string, beside func(), value func(size float32), trail func(), sub string, list func()) {
	kickAt = ui.Point{X: 18, Y: 12}
	if v == "strip" {
		kickAt.Y += 4
	}
	ui.Column(c).Fill().Padding(12, 18).Gap(5).Children(func() {
		var k ui.Element
		// The hero is named by the logo's line, as on the board; in a
		// narrow column what is beside the name gets a line of its own.
		own := v == "column" && beside != nil
		ui.Row(c).Gap(10).AlignItems(ui.Center).MinWidth(0).Children(func() {
			if cell == "hero" {
				k = u.heroLogo(c, p, 13)
			} else {
				k = cellKicker(c, p, cell, label).Shrink(0)
			}
			if beside != nil && !own {
				beside()
			}
			// Narrow, the switch goes up beside the logo: the value
			// keeps the whole line, and one line, as in every view,
			// so that it travels between them without rewrapping.
			if own && trail != nil {
				ui.Spacer(c)
				ui.Row(c).Shrink(0).Children(trail)
			}
		})
		if own {
			ui.Row(c).MinWidth(0).Children(beside)
		}
		if v == "strip" {
			k.Margin(4, 0, 0, 0)
		}
		size := float32(17)
		if v == "wide" {
			size = 24
		}
		ui.Row(c).Gap(10).AlignItems(ui.Baseline).MinWidth(0).Children(func() {
			value(size)
			if sub != "" && v == "strip" {
				ui.Text(c, sub).FontSize(11.5).TextColor(p.mute).NoWrap().Shrink(1).MinWidth(0).Ellipsis("…")
			}
			if trail != nil && !own {
				ui.Spacer(c)
				ui.Row(c).AlignSelf(ui.Center).Shrink(0).Children(trail)
			}
		})
		if sub != "" && (v == "column" || v == "wide") {
			ui.Text(c, sub).FontSize(11.5).TextColor(p.mute).MaxLines(2).Ellipsis("…")
		}
		if list != nil && (v == "column" || v == "wide") {
			ui.Column(c).Gap(8).Margin(8, 0, 0, 0).Children(list)
		}
	})
}

func (u *UI) compactView(c *ui.Context, p *pal, id, v string) {
	if u.phone.shown {
		u.phoneStrip(c, p, id, v)
		return
	}
	s := u.snap
	switch id {
	case "hero":
		rid := u.heroRoute()
		ex, ok := u.heroExit(rid)
		val, flag := i18n.T("未接管", "Not taken over"), false
		switch {
		case !s.Takeover.On:
		case ok:
			val, flag = ex.Display, true
		case s.Mode == "direct":
			val = i18n.T("直接连接", "Direct")
		case len(s.Nodes) == 0:
			val = i18n.T("还没有节点", "No nodes yet")
		case rid != routes.Default:
			val = u.exitWord(u.route(rid))
		}
		label := "BOWEL"
		sub := ""
		if names := u.entryNames(); len(names) > 0 {
			sub = modeWord(s.Mode) + " · " + strings.Join(names, " + ")
		}
		if ok {
			sub = strings.TrimPrefix(sub+" · "+fmt.Sprintf("%s · %s", fmtDelay(ex), placeName(ex)), " · ")
		}
		// The state beside BOWEL and the switch stay in every view but the
		// smallest, so that they move with the cell as the exit does.
		var beside, trail func()
		if v != "mini" {
			beside = func() { u.heroState(c, p) }
			trail = func() { u.heroSwitch(c, p) }
		}
		u.compactWith(c, p, v, id, label, beside, func(size float32) {
			u.share(c, exitMatch{"default"}, "exit", func(c *ui.Context) ui.Element {
				text := func() ui.Element {
					// One line in every view, as in the hero's own: a
					// name that wrapped in one view and not in the next
					// would change its shape on the way between them.
					// The hero's weight and spacing, only smaller: the two
					// are one name scaled, its letters where they were.
					t := disp(ui.Text(c, val), p).FontSize(size).FontWeight(700).LetterSpacing(-.8 * size / heroBig).TextColor(p.ink).ContentTransition(morphText).
						NoWrap().Ellipsis("…").Tooltip(val).Shrink(1).MinWidth(0)
					return shimmer(t, u.pending("node:"+rid), p)
				}
				if flag {
					return flagged(c, p, ex, size, func() { text() }).Shrink(1).MinWidth(0)
				}
				return text()
			})
		}, trail, sub, func() {
			if ok {
				ui.Text(c, i18n.T("来自 ", "From ")+u.providerName(ex.Provider)).FontSize(12).TextColor(p.ink2).MaxLines(1).Ellipsis("…")
				mode := i18n.T("手动选择", "Manual")
				if u.route(rid).Auto {
					mode = i18n.T("自动选最快", "Auto-pick fastest")
				}
				ui.Text(c, mode).FontSize(12).TextColor(p.ink2)
			}
		})
	case "routes":
		var proxied []RouteView
		for _, r := range s.Routes {
			if r.ID != "default" && !r.Direct {
				proxied = append(proxied, r)
			}
		}
		if v == "strip" {
			u.compact(c, p, v, id, i18n.T("分组策略", "Route groups"), func(float32) {
				ui.Row(c).Gap(14).Children(func() {
					for _, r := range proxied {
						ui.Row(c).Gap(5).Children(func() {
							swatch(c, p.routeColor(r.ID), 8)
							name := "—"
							if n, ok := u.node(r.Node); ok {
								name = n.Display
							}
							ui.Text(c, r.Name+" → "+name).FontSize(12.5).TextColor(p.ink2).NoWrap()
						})
					}
				})
			}, "", nil)
			return
		}
		// Taller: today's traffic as one bar in the groups' colors, then
		// each group on its exit as a row with its color down the side,
		// 其他流量 last, where the rest goes.
		rows := slices.Clone(proxied)
		for _, r := range s.Routes {
			if r.ID == routes.Default {
				rows = append(rows, r)
			}
		}
		u.compact(c, p, v, id, i18n.T("分组策略", "Route groups"), func(float32) {
			ui.Box(c.Key("share-bar")).Height(6).Grow(1).AlignSelf(ui.Center).Radius(p.r(3)).Background(p.hair2).
				Tooltip(i18n.T("今日流量按分组", "Today's traffic by group")).Draw(func(pt *ui.Painter, b ui.Rect) {
				var total float32
				for _, r := range s.Routes {
					total += float32(r.Share)
				}
				if total <= 0 {
					return
				}
				x := b.X
				for _, r := range s.Routes {
					w := b.W * float32(r.Share) / total
					if w >= 1 {
						pt.Fill(ui.Rect{X: x, Y: b.Y, W: max(1, w-1.5), H: b.H}, p.routeColor(r.ID), 0)
					}
					x += w
				}
			})
		}, "", func() {
			ui.Column(c.Key("rows")).Children(func() { u.compactRouteRows(c, p, rows) })
		})
	case "apps":
		top := "—"
		sub := fmt.Sprintf(i18n.T("共 %d 个连接", "%d connections"), u.tick.Active)
		if len(u.tick.Apps) > 0 {
			top = u.tick.Apps[0].App
			sub = fmtRate(u.tick.Apps[0].Down) + " · " + sub
		}
		u.compact(c, p, v, id, connsWord(), func(size float32) {
			u.share(c, appMatch{top}, "app:"+top, func(c *ui.Context) ui.Element {
				return disp(ui.Text(c, top), p).FontSize(size).FontWeight(600).TextColor(p.ink).NoWrap()
			})
		}, sub, func() {
			for i, a := range u.tick.Apps {
				if i == 0 || i > 2 {
					continue
				}
				app, down := a.App, a.Down
				ui.Row(c).Gap(8).Children(func() {
					u.share(c, appMatch{app}, "app:"+app, func(c *ui.Context) ui.Element {
						return ui.Text(c, app).FontSize(12).TextColor(p.ink2).NoWrap().Transition(colorsMove)
					})
					u.share(c, rateMatch{app}, "rate:"+app, func(c *ui.Context) ui.Element {
						return ui.Text(c, fmtRate(down)).FontSize(12).TextColor(p.mute).FontFeatures("tnum").NoWrap().Transition(colorsMove)
					})
				})
			}
			for i, ev := range u.events() {
				if i >= 3 {
					break
				}
				u.eventText(c, p, ev, i, 12, p.mute)
			}
		})
	case "traffic":
		u.trafficCompact(c, p, v)
	case "takeover":
		u.takeoverCompact(c, p, v)
	}
}

// ---- Hero: the exit ----

// exitNode is the node the default route uses now, if traffic goes through one.
func (u *UI) exitNode() (NodeView, bool) {
	if !u.snap.Takeover.On || u.snap.Mode == "direct" || u.snap.Exit == nil {
		return NodeView{}, false
	}
	u.see(u.snap.Exit.Node, u.route(routes.Default).Main.URL) // asked for to be drawn
	return u.node(u.snap.Exit.Node)
}

// heroRoute is the route group the hero shows: the one chosen for it
// (settings.HeroRoute), or the default route while none is or the one
// chosen is gone or can no longer leave by a node.
func (u *UI) heroRoute() string {
	var ids []string
	for _, r := range u.heroChoices() {
		ids = append(ids, r.ID)
	}
	return u.shownSettings().Hero(ids)
}

// heroChoices are the route groups the hero can show, the default route
// first: those whose exit can be chosen, as the route list opens them.
func (u *UI) heroChoices() []RouteView {
	var def, rest []RouteView
	for _, r := range u.snap.Routes {
		switch {
		case r.Direct && (!routes.ChoosesExit(r.ID) || u.snap.Imported != nil):
			// 直连, 拦截: nothing to watch or change
		case r.ID == routes.Default:
			def = append(def, r)
		default:
			rest = append(rest, r)
		}
	}
	if u.snap.Imported == nil { // as the route list orders them
		order := u.shownSettings().Routing.GroupOrder()
		slices.SortStableFunc(rest, func(a, b RouteView) int {
			return cmp.Compare(slices.Index(order, a.ID), slices.Index(order, b.ID))
		})
	}
	return append(def, rest...)
}

// heroExit is the node route rid uses now, if its traffic goes through
// one: for the default route the core's exit (exitNode), which covers a
// chain's end; for another, its node in use.
func (u *UI) heroExit(rid string) (NodeView, bool) {
	if rid == routes.Default {
		return u.exitNode()
	}
	r := u.route(rid)
	if !u.snap.Takeover.On || r.Direct || u.snap.Mode == "direct" && !r.Locked {
		return NodeView{}, false
	}
	n, ok := u.node(r.Node)
	if !ok {
		return NodeView{}, false
	}
	u.see(n.Name, r.Main.URL)
	return n.On(rid), true
}

// heroLabel is the hero's title: what its route is.
func (u *UI) heroLabel(rid string) string {
	if rid == routes.Default {
		return i18n.T("其他流量的出口", "Exit for other traffic")
	}
	return fmt.Sprintf(i18n.T("%s 的出口", "Exit for %s"), u.route(rid).Name)
}

// setHeroRoute shows route group rid on the hero, from now on.
func (u *UI) setHeroRoute(rid string) {
	if rid == routes.Default {
		rid = ""
	}
	u.changeRouting(func(s *settings.Settings) { s.HeroRoute = rid }, nil)
}

// The sizes of the hero's headline: from heroBig to heroSmall, and in a
// short cell from heroShort to heroLeast.
const heroBig, heroSmall, heroShort, heroLeast = 46, 30, 36, 22

// heroSize is the largest size, from big down to small, at which
// the hero's headline fits on one line in room DIPs (with its flag when
// flag): a long node name such as "Origin-Hysteria2-443" otherwise breaks
// at its hyphens and runs past the cell. one is false when it doesn't fit
// even at small. room is the previous frame's; before the first, the
// headline is big.
func heroSize(c *ui.Context, s string, room float32, flag bool, big, small float32) (size float32, one bool) {
	if room <= 0 {
		return big, true
	}
	for size = big; size >= small; size -= 2 {
		r := room
		if flag { // as flagged lays it out
			r -= round(round(size*.62)*4/3) + round(size*.36)
		}
		w, _ := c.MeasureText(0, ui.Span{Text: s, Size: size, Weight: 700})
		w -= .8 * size / heroBig * float32(len([]rune(s))) // its letter spacing
		if w <= r {
			return size, true
		}
	}
	return small, false
}

// entryChoices are the two ways of taking over, to press.
func (u *UI) entryChoices(c *ui.Context, p *pal) {
	u.choice(c, p, "sys", i18n.T("系统代理", "System proxy"), i18n.T("浏览器和大多数应用 · 推荐", "Browsers and most apps · Recommended"))
	install := i18n.T("所有应用 · 首次需要授权", "All apps · Needs authorization the first time")
	switch {
	case tunAsks && !u.snap.Takeover.Service.Running:
		install = i18n.T("所有应用 · Windows 每次启动内核时都会请求授权", "All apps · Windows asks for authorization each time the core starts")
	case u.snap.Takeover.Tun.Status != "install":
		install = i18n.T("所有应用，包括不认系统代理的", "All apps, including those that ignore the system proxy")
	}
	u.choice(c, p, "tun", "TUN", install)
}

func (u *UI) choice(c *ui.Context, p *pal, id, word, desc string) {
	busy := u.pending("entry:" + id)
	b := ui.ButtonBase(c.Key(id)).Column().AlignItems(ui.Start).Padding(14, 18).Radius(p.r(12)).Border(1, p.hair).Gap(3)
	if b.Hovered() || busy {
		b.Border(1.5, p.ink).Background(p.card)
	}
	b.Transition(ui.ElementTransition{Colors: true, Duration: 150 * time.Millisecond})
	b.OnClick(func() {
		if id == "sys" {
			u.do(func() error { return u.app.setSystemProxy(true) })
		} else {
			u.do(func() error { return u.app.setTun(true) })
		}
	}).Children(func() {
		shimmer(disp(ui.Text(c, word), p).FontSize(22).FontWeight(700).TextColor(p.ink).Opacity(flyAlpha()).Transition(fly(entryMatch{id})), busy, p)
		if busy {
			msg := i18n.T("正在接管…", "Taking over…")
			switch {
			case id == "tun" && u.snap.Takeover.Tun.Asking:
				msg = tunAskWait()
			case id == "tun" && u.snap.Takeover.Tun.Status == "install":
				msg = i18n.T("正在安装，请在系统弹窗中确认…", "Installing; confirm in the system dialog…")
			}
			ui.Text(c, msg).FontSize(12).TextColor(p.mute)
		} else {
			ui.Text(c, desc).FontSize(12).TextColor(p.mute)
		}
	})
}

func stabilityBars(c *ui.Context, p *pal, hist []int, w, h float32) ui.Element {
	return stabilityBarsIn(c, p, p.ink.Alpha(.7), hist, w, h)
}

// stabilityDots is a node's recent tests as dots, oldest first, each in
// its delay's color, a failure in the signal's; none tested, nothing.
func stabilityDots(c *ui.Context, p *pal, hist []int) ui.Element {
	const d, gap = 5, 3
	n := len(hist)
	return ui.Box(c).Size(float32(max(n, 1))*(d+gap)-gap, d).Shrink(0).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		for i, ms := range hist {
			col := p.signal
			if ms > 0 {
				col = delayColor(p, ms, true)
			}
			pt.Fill(ui.Rect{X: r.X + float32(i)*(d+gap), Y: r.Y, W: d, H: d}, col, d/2)
		}
	})
}

// protoShort is a node's protocol as people write it in short: HY2 for
// Hysteria2, SS for Shadowsocks; the core's own name for the rest.
func protoShort(t string) string {
	switch strings.ToLower(t) {
	case "shadowsocks":
		return "SS"
	case "shadowsocksr":
		return "SSR"
	case "vmess":
		return "VMess"
	case "vless":
		return "VLESS"
	case "hysteria2":
		return "HY2"
	case "hysteria":
		return "HY"
	case "tuic":
		return "TUIC"
	case "wireguard":
		return "WG"
	case "socks5":
		return "SOCKS5"
	case "http":
		return "HTTP"
	case "ssh":
		return "SSH"
	}
	return t
}

func stabilityBarsIn(c *ui.Context, p *pal, ink ui.Color, hist []int, w, h float32) ui.Element {
	n := len(hist)
	return ui.Box(c).Size(float32(max(n, 1))*(w+3), h).Draw(func(pt *ui.Painter, r ui.Rect) {
		for i, d := range hist {
			bh := h
			col := p.signal
			if d > 0 {
				bh = max(3, h-float32(d)/7)
				col = ink
			}
			x := r.X + float32(i)*(w+3)
			pt.Fill(ui.Rect{X: x, Y: r.Y + h - bh, W: w, H: bh}, col, 0)
		}
	})
}

// searchGlyph is a small magnifying glass, the mark of a search field.
func searchGlyph(c *ui.Context, col ui.Color) {
	ui.Box(c).Size(12, 12).Shrink(0).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		var ring ui.Path
		ring.Circle(r.X+5, r.Y+5, 4)
		pt.StrokePath(&ring, 1.3, col)
		var handle ui.Path
		handle.MoveTo(r.X+8, r.Y+8).LineTo(r.X+11.5, r.Y+11.5).Cap(ui.RoundCap)
		pt.StrokePath(&handle, 1.3, col)
	})
}

// The filter row's measures: its padding, the gap before 测速, and what
// the search keeps at least twice of.
const (
	regionBarPad  = paneX
	regionBarGap  = space2
	regionSearchW = 180
)

// nodePicker lists every node a route can use, fastest first.
// nodePicker is the nodes route rid can leave by. What sits above them
// (lead, then the strategy's range, the regions, the notes and the test
// sites) is the list's first row, so it scrolls away with the nodes and
// leaves them the sheet: only the sheet's own header stays.
// nodeList is the state of the node list being built.
func (h *homeUI) nodeList() *ui.ListState {
	if h.inHero {
		return &h.heroNodes
	}
	return &h.nodes
}

func (u *UI) nodePicker(c *ui.Context, p *pal, rid string, w float32, lead func()) {
	h := &u.home
	r := u.route(rid)
	if u.snap.Imported != nil {
		u.groupPicker(c, p, r)
		return
	}
	q := u.policy(rid)
	testing := u.pending("test:" + rid)
	countries := map[string]string{}
	var order []string
	for _, n := range u.snap.Nodes {
		if pl := n.Where.Place; pl != nil {
			if _, seen := countries[pl.Country]; !seen {
				countries[pl.Country] = pl.Flag
				order = append(order, pl.Country)
			}
		}
	}
	sort.Strings(order)
	regions := []nodeRegion{{"", "-", i18n.T("全部", "All")}}
	for _, cc := range order {
		regions = append(regions, nodeRegion{cc, countries[cc], cc})
	}
	regions = append(regions, nodeRegion{"?", "", i18n.T("未知", "Unknown")})
	downloading := u.pending(bandwidthKey(rid))
	// shown is the nodes the list's filters let through (the range in
	// 自动最快, the region otherwise, and the search), which a download test
	// takes its nodes from: filled in below, before the head that uses it.
	var shown []string
	q2 := strings.ToLower(strings.TrimSpace(h.query))
	tabs := q.Mode != routes.ModeAuto // 自动最快 has its range instead
	picking := q.Mode == routes.ModeAuto && h.picking == rid
	// listed is the range the list of 自动最快 shows: while picking, every
	// node the regions and sources allow.
	listed := q
	if picking {
		listed = withoutPicks(q)
	}
	queried := func(n NodeView) bool {
		return q2 == "" || strings.Contains(strings.ToLower(n.Display), q2)
	}
	// The picks the core no longer lists, when it lists any: a pick is
	// kept by name, so it comes back if its node does.
	var gone []string
	if len(u.snap.Nodes) > 0 {
		for _, name := range q.Nodes {
			if _, ok := u.node(name); !ok {
				gone = append(gone, name)
			}
		}
	}
	head := func() {
		if lead != nil {
			lead()
		}
		// One row, as 活动's filter: a box holding what narrows the list
		// (自动最快's range, the region otherwise) and the search, then
		// 测速, as 提供商's, holding the delay and the download tests.
		// Under the strategy's segments, as one group with them.
		ui.Row(c).Gap(regionBarGap).Padding(0, regionBarPad, space4, regionBarPad).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).AlignItems(ui.Start).Children(func() {
			bar := ui.Row(c.Key("nfbar")).Wrap().GapX(6).GapY(4).AlignItems(ui.Center).Padding(2, 2, 2, 10).
				MinHeight(ctlM).Radius(p.r(ctlR)).Background(p.card).Border(1, p.hair).Grow(1).Basis(0).MinWidth(0)
			var input ui.Element
			bar.Children(func() {
				var fields []scopeField
				if tabs {
					fields = u.regionChip(c, p, regions)
				} else {
					fields = u.scopeChips(c, p, rid, q)
				}
				defer scopeAdd(c, p, fields)
				searchGlyph(c, p.faint)
				input = ui.TextInputBase(c.Key("q"), &h.query).Grow(1).Basis(0).MinWidth(regionSearchW/2).Padding(4, 4).
					FontSize(ctlFont).TextColor(p.ink).FocusRing(false).Placeholder(i18n.T("搜索节点", "Search nodes")).Label(i18n.T("搜索节点", "Search nodes"))
				if input.Shortcut(0, ui.KeyEscape) && h.query != "" {
					h.query = ""
				}
				if h.query != "" {
					x := ui.ButtonBase(c.Key("q-clear")).Padding(0, 6).AlignSelf(ui.Stretch).AlignItems(ui.Center).Shrink(0).
						Label(i18n.T("清除搜索", "Clear the search")).OnClick(func() { h.query = "" })
					col := p.mute
					if x.Hovered() {
						col = p.ink
					}
					x.Children(func() { ui.Text(c, "×").FontSize(13).TextColor(col) })
				}
			})
			fieldState(bar, p, input.Focused())
			u.routeTestBtn(c, p, rid, testing, downloading, q.ByDownload() && !r.Direct, func() []string { return shown })
		})
		if !tabs && h.regionsEdit {
			u.commonRegionsRow(c, p, q)
		}
		note := func(text string, bad bool) {
			col := p.mute
			if bad {
				col = p.signal
			}
			ui.Text(c, text).FontSize(12).TextColor(col).Padding(space3, paneX, 0, paneX)
		}
		switch q.Mode {
		case routes.ModeAuto:
			switch {
			case picking && q.ExceptNodes:
				note(i18n.T("排除划掉的节点，其余节点仍按地区和来源筛选。订阅更新后按名字保留。", "Crossed-out nodes are excluded. The remaining nodes still follow the region and source filters. Picks are kept by name when a subscription updates."), false)
			case picking:
				note(i18n.T("勾选的节点就是范围，自动最快只在它们之间选；一个都不勾就是地区和来源里的全部。订阅更新后按名字保留。", "The ticked nodes are the range, and the fastest is picked among them; none ticked is every node the regions and sources allow. Picks are kept by name when a subscription updates."), false)
			case r.Broken == "all":
				note(lockedOutSay(), true)
			case r.Broken != "":
				note(i18n.T("这个范围里没有可用节点，放宽地区、来源或勾选的节点。范围不会被悄悄放宽。", "No usable node in this range: widen the regions, sources or picked nodes. A range is never widened on its own."), true)
			case q.ByDownload():
				note(u.downloadSay(r, q), false)
			}
			if q2 != "" {
				// The search's hits the range leaves out, which the list
				// doesn't show: what it leaves them out by (#377).
				var found []NodeView
				for _, n := range u.snap.Nodes {
					if queried(n) && scopeMiss(listed, n) != "" {
						found = append(found, n)
					}
				}
				if s := foundOutSay(listed, found); s != "" {
					note(s, false)
				}
			} else if !picking {
				if s := outOfRangeSay(q, u.snap.Nodes); s != "" {
					note(s, false)
				}
			}
			if len(gone) > 0 && !picking {
				if q.ExceptNodes {
					note(fmt.Sprintf(i18n.T("有 %d 个排除项已不在订阅里，节点回来时仍会排除。可以在「节点 → 挑选」里移除这些记录。", "%d excluded nodes are no longer in their subscription. They will still be excluded if they return. Remove their entries under Nodes → Pick."), len(gone)), false)
				} else {
					note(fmt.Sprintf(i18n.T("勾选的节点里有 %d 个已不在订阅里，会被跳过；在「节点 → 挑选」里能看到并去掉。", "%d of the picked nodes are no longer in their subscription and are skipped; Nodes → Pick shows them, to untick."), len(gone)), false)
				}
			}
		case routes.ModeOrder:
			if r.Broken != "" {
				note(i18n.T("排好的节点都不通。加入能用的节点，或换一种策略。", "None of these nodes work. Add one that does, or change strategy."), true)
			} else {
				note(i18n.T("一直用排在最前的；不通就用下一个，恢复后回到第 1 位（◆ 为当前）。", "Uses the first in line, the next if it's down, and returns to No. 1 when it recovers (◆ is current)."), false)
			}
		default:
			if r.Broken != "" {
				note(fmt.Sprintf(i18n.T("%s 不通。固定节点不会自动切换，换一个能用的。", "%s is down. A fixed node doesn't switch by itself: pick one that works."), u.nodeDisplay(q.Fixed)), true)
			}
		}
		if r.Locked && r.Broken != "" && r.Broken != "all" {
			note(lockedOutSay(), true) // the lock is what refuses, not only a node that is down
		}
		if downloadsAlike(u.snap.Nodes) {
			note(i18n.T("测出来的下载速度都差不多：瓶颈可能在本地网络，换节点帮助不大。", "The download speeds came out about the same: the limit is likely your own connection, and another node won't help much."), false)
		}
		u.siteStrip(c, p, r, testing)
	}
	u.targetsDialog(c, p, r)
	u.bandwidthDialog(c, p, r)
	inTab := func(n NodeView) bool {
		return !(h.region == "?" && n.Where.Place != nil || h.region != "" && h.region != "?" && (n.Where.Place == nil || n.Where.Place.Country != h.region))
	}
	// A row is a node, or (in 顺序备用) one of the list's two headings.
	type pick struct {
		n     NodeView
		place int    // its place in the order, from 1; 0 if not in it
		head  string // a heading instead of a node
		gone  bool   // in the order, no longer among the nodes
	}
	var list []pick
	for _, n := range u.snap.Nodes {
		switch {
		case !queried(n):
		case q.Mode == routes.ModeAuto && !nodeInScope(listed, n):
		case q.Mode != routes.ModeAuto && !inTab(n):
		case q.Mode == routes.ModeOrder && slices.Contains(q.Order, n.Name):
			// Listed in the order above, which the region doesn't filter:
			// the region and the search say what a download test takes.
			shown = append(shown, n.Name)
		default:
			list = append(list, pick{n: n.On(rid)})
			shown = append(shown, n.Name)
		}
	}
	if picking {
		at := h.pickOrderOf(rid, func() []NodeView {
			var all []NodeView
			for _, n := range u.snap.Nodes {
				if nodeInScope(listed, n) { // withoutPicks(q) while picking
					all = append(all, n.On(rid))
				}
			}
			return all
		})
		// A node the order doesn't have (a provider brought it since) goes
		// below the rest, which are ranked as they were.
		place := func(p pick) int {
			if i, ok := at[p.n.Name]; ok {
				return i
			}
			return len(at)
		}
		sort.SliceStable(list, func(i, j int) bool { return place(list[i]) < place(list[j]) })
	} else {
		sortNodes(list, func(p pick) NodeView { return p.n }, h.sortBy)
		// Held while the same nodes show for the same order: a search or
		// a region changing them sorts them afresh.
		held, prev := map[string]bool{}, make([]pick, len(h.nodeHeld))
		for i, name := range h.nodeHeld {
			held[name], prev[i].n.Name = true, name
		}
		same := h.heldFor == rid+"\x00"+h.sortBy && len(held) == len(list) &&
			!slices.ContainsFunc(list, func(p pick) bool { return !held[p.n.Name] })
		// Only a measured order (delay, Ping, speed) moves on its own; the
		// source and name orders follow the providers at once.
		measured := h.sortBy != "source" && h.sortBy != "name"
		if h.nodeHold && same && measured {
			list = holdOrder(list, prev, func(p pick) string { return p.n.Name })
		}
		h.nodeHeld, h.heldFor = h.nodeHeld[:0], rid+"\x00"+h.sortBy
		for _, p := range list {
			h.nodeHeld = append(h.nodeHeld, p.n.Name)
		}
		if h.pickFor != "" {
			h.pickOrder, h.pickFor, h.pickSortBy = nil, "", ""
		}
	}
	if picking {
		var head []pick
		for _, name := range gone {
			head = append(head, pick{n: NodeView{Name: name, Display: display(name)}, gone: true})
		}
		list = append(head, list...)
	}
	if q.Mode == routes.ModeOrder {
		head := []pick{{head: fmt.Sprintf(i18n.T("备用顺序 · %d", "Backup order · %d"), len(q.Order))}}
		for i, name := range q.Order {
			if n, ok := u.node(name); ok {
				head = append(head, pick{n: n.On(rid), place: i + 1})
			} else {
				head = append(head, pick{n: NodeView{Name: name, Display: display(name)}, place: i + 1, gone: true})
			}
		}
		list = append(append(head, pick{head: i18n.T("点击加入", "Click to add")}), list...)
	}
	// With nothing to list, the same list holds the header and a line
	// saying so: a different container would move the search field, which
	// would lose the focus mid-word.
	if len(list) == 0 {
		nl := h.nodeList()
		nl.Header = nil
		u.detailScroll(ui.List(c.Key("nodes"), nl, 2, func(i int) {
			if i == 0 {
				ui.Column(c.Key("\x00head")).Children(head)
				return
			}
			ui.Text(c, i18n.T("没有符合条件的节点", "No nodes match")).FontSize(12.5).TextColor(p.mute).Padding(30, paneX)
		}))
		return
	}
	// In 顺序备用 every row has the same columns, in the order or not: its
	// place before the flag and the actions after the delays. A row leaves
	// empty the ones it doesn't use, so the two lists' flags, names, delays
	// and actions line up with each other and with the columns' names.
	byOrder := q.Mode == routes.ModeOrder
	// The download column is there once a node in the list has been tested.
	downloads := slices.ContainsFunc(list, func(p pick) bool { return p.head == "" && p.n.Download != nil })
	// The columns' names, over the columns at the rows' end.
	columns := func() {
		// The head's background, the detail's sheet, hides the rows it pins over.
		tableHeadRule(ui.Row(c.Key("\x00cols")).Gap(nodeGap).Padding(7, nodeRowX, 5, nodeRowX).AlignItems(ui.Center).Background(p.sheet), p).Children(func() {
			// A column's name orders the nodes by it when clicked; the one
			// they are ordered by is in ink, with an arrow: up for a name,
			// A to Z, down for a delay, fastest first.
			columnHead := func(key, s, tip string, start bool) {
				b := tableSortHead(c, p, "sort"+key, s, h.sortBy == key, start, start, !start, func() { h.setNodeSort(key) }).Shrink(0)
				if !start {
					b.Width(nodeColW)
				}
				b.Tooltip(tip + i18n.T("。点击按它排序", ". Click to sort by it"))
			}
			if byOrder {
				ui.Box(c).Width(14).Shrink(0)
			}
			columnHead("name", i18n.T("名称", "Name"), i18n.T("按节点名称", "By the node's name"), true)
			columnHead("source", i18n.T("来源顺序", "Source order"), i18n.T("按来源顺序", "By source order"), true)
			ui.Spacer(c)
			columnHead("ping", "Ping", i18n.T("从这台电脑 ping 节点服务器的耗时，不经过节点；服务器不回应时显示 —", "Time for the node's server to answer a ping from this computer, not going through the node. — if it doesn't answer"), false)
			main := r.Main.Name
			if main == "" {
				main = "URL"
			}
			columnHead("", main, fmt.Sprintf(i18n.T("经节点请求 %s 的耗时，自动选择也按它", "Time to request %s through the node, which Auto also goes by"), r.Main.URL), false)
			if downloads {
				columnHead("down", i18n.T("下载", "Down"), i18n.T("经节点下载测速文件的速度，点「测下载」时才测", "How fast the test file came down through the node, tested when you click Downloads"), false)
			}
			ui.Box(c).Width(nodeMarkW).Shrink(0)
			if byOrder {
				ui.Box(c).Width(nodeActW).Shrink(0)
			}
		})
	}
	// The columns' names are a row of their own, which stays at the top
	// as the nodes scroll under it.
	nl := h.nodeList()
	nl.Header = func(i int) bool { return i == 1 }
	lst := u.detailScroll(ui.List(c.Key("nodes"), nl, len(list)+2, func(i int) {
		switch i {
		case 0:
			ui.Column(c.Key("\x00head")).Children(head)
			return
		case 1:
			columns()
			return
		}
		item := list[i-2]
		if item.head != "" {
			ui.Text(c.Key(item.head), item.head).FontSize(11.5).FontWeight(700).TextColor(p.mute).Padding(12, nodeRowX, 6, nodeRowX)
			return
		}
		n := item.n
		if !item.gone {
			u.see(n.Name, r.Main.URL)
			u.seePing(n.Name)
		}
		ordered := item.place > 0
		adding := q.Mode == routes.ModeOrder && !ordered
		on := r.Node == n.Name && r.Broken == "" && !adding && !picking
		picked := picking && slices.Contains(q.Nodes, n.Name)
		sw := u.pending("node:"+rid) && on
		row := ui.ButtonBase(c.Key(n.Name)).Padding(8, nodeRowX).Gap(nodeGap).Row().AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2)
		ink, sub := p.ink, p.mute
		// The current node is marked quietly: a faint wash and a thin bar at
		// the left edge, not an inverted row that outshines the whole sheet.
		tableRowFill(row, p, on)
		row.OnClick(func() {
			switch {
			case picking:
				name := n.Name
				u.draftPolicy(rid, func(q *routes.Policy) { q.Nodes = toggled(q.Nodes, name) })
			case ordered:
			case adding:
				u.draftPolicy(rid, func(q *routes.Policy) { q.Order = append(slices.Clone(q.Order), n.Name) })
			case !on || q.Mode != routes.ModeFixed:
				u.do(func() error { return u.app.selectNode(rid, n.Name) })
			}
		})
		dropMark := func() {}
		if ordered {
			dropMark = u.sortsOrder(c, p, row, rid, n.Name, q.Order)
		}
		row.Children(func() {
			if on {
				ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(2).Background(p.ink)
			}
			if ordered {
				dropMark()
				u.orderGrip(c, p, row, rid, n.Name)
			}
			if byOrder {
				place := ""
				if ordered {
					place = fmt.Sprint(item.place)
				}
				ui.Text(c, place).FontSize(12).FontFeatures("tnum").TextColor(p.mute).Width(14).Shrink(0)
			}
			// The name and its line give way to the delay: a long name ends
			// in "…" (its tooltip has it whole) instead of pushing the delay
			// past the sheet's edge. The flag leads the name on its line
			// rather than taking a column of its own, so the name has room.
			ui.Column(c).Grow(1).Shrink(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
					flagBadge(c, p, nodeFlag(n), 12)
					name := ui.Text(c, n.Display).FontSize(13).FontWeight(600).TextColor(ink).MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0).Tooltip(n.Display)
					if picked && q.ExceptNodes {
						name.Strikethrough()
					}
					shimmer(name, sw, p)
				})
				ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
					if item.gone {
						why := i18n.T("节点已不存在，会被跳过", "This node is gone and will be skipped")
						if picked && q.ExceptNodes {
							why = i18n.T("已不存在的节点", "Node no longer exists")
						}
						ui.Text(c, why).FontSize(11).TextColor(sub).NoWrap()
						return
					}
					// Only what the name and the flag do not say already: the
					// place when the name lacks it, and how it is known only
					// when that is news (measured, locating, unknown); "by
					// name" is most nodes' and would crowd out the rest.
					place := placeName(n)
					showPlace := n.Where.Place == nil || !strings.Contains(n.Display, place)
					if showPlace {
						ui.Text(c, place).FontSize(11).TextColor(sub).NoWrap().Shrink(0)
					}
					if n.Where.Source != "name" {
						locTag(c, p, n.Where.Source)
					}
					more := protoShort(n.Type)
					if len(u.snap.Providers) > 1 {
						more += " · " + u.providerName(n.Provider)
					}
					if showPlace || n.Where.Source != "name" {
						more = "· " + more
					}
					ui.Text(c, more).FontSize(11).TextColor(sub).MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0)
				})
			})
			// Ping, with the recent tests as dots under it: one column, not
			// two, so the name keeps the room.
			ui.Column(c).Width(nodeColW).Shrink(0).Gap(4).AlignItems(ui.End).Children(func() {
				ui.Text(c, fmtMs(n.Ping, n.Ping > 0)).FontSize(12).FontFeatures("tnum").Width(nodeColW).NoWrap().TextAlign(ui.End).TextColor(delayColor(p, n.Ping, n.Ping > 0))
				if testing {
					ui.Box(c).Size(36, 5).Radius(p.r(2.5)).Background(sub.Alpha(.2))
				} else {
					stabilityDots(c, p, n.History)
				}
			})
			if p.timedOut(n.Delay, n.Tested) {
				ui.Row(c).Width(nodeColW).Shrink(0).Justify(ui.End).AlignItems(ui.Center).Children(func() { failTag(c, p, fmtDelay(n), 11) })
			} else {
				ui.Text(c, fmtDelay(n)).FontSize(12).FontFeatures("tnum").Width(nodeColW).Shrink(0).NoWrap().TextAlign(ui.End).TextColor(delayColor(p, n.Delay, n.Tested))
			}
			if downloads {
				downloadCell(c, p, n.Download, downloading)
			}
			// ✓ for a node chosen (fixed, or picked into the range); a dot
			// for the one Auto or the order is on now.
			ui.Row(c).Width(nodeMarkW).Shrink(0).Justify(ui.Center).Children(func() {
				switch {
				case picked && !q.ExceptNodes, on && q.Mode == routes.ModeFixed:
					ui.Icon(c, checkIcon).Size(13, 13).TextColor(ink)
				case on:
					ui.Box(c).Size(6, 6).Radius(3).Background(ink)
				}
			})
			if !byOrder {
				return
			}
			ui.Row(c).Width(nodeActW).Shrink(0).Gap(nodeActGap).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				if adding {
					// ＋ stands where the rows above have ×, as wide as that button.
					ui.Row(c).Size(32, 20).Shrink(0).Margin(0, -6, 0, 0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "＋").FontSize(12).TextColor(ink)
					})
					return
				}
				at := item.place - 1
				name := n.Name
				// ↑ and ↓ move the row without a pointer; the focus stays
				// on the row as it moves (shiftOrder).
				move := func(what, glyph, label string, by int, there bool) {
					if !there {
						ui.Box(c).Width(26).Shrink(0)
						return
					}
					b := iconBtn(c.Key(what), p, glyph, 13, label).Margin(-6, -6, -6, 0)
					u.takesOrderFocus(c, b, rid, name, what)
					b.OnClick(func() { u.shiftOrder(rid, name, by) })
				}
				move("up", "↑", i18n.T("上移", "Move up"), -1, at > 0)
				move("down", "↓", i18n.T("下移", "Move down"), 1, at < len(q.Order)-1)
				iconBtn(c.Key("rm"), p, "×", 15, i18n.T("移除", "Remove")).Margin(-6, -6, -6, 0).OnClick(func() {
					u.draftPolicy(rid, func(q *routes.Policy) {
						q.Order = slices.DeleteFunc(slices.Clone(q.Order), func(s string) bool { return s == name })
					})
				})
			})
		})
	}).Grow(1))
	if hold := !picking && lst.Hovered(); hold != h.nodeHold {
		h.nodeHold = hold
		c.Invalidate()
	}
}

// nodeColW is the width of the node rows' Ping and main target columns.
// nodeActW is the width of the actions after them in 顺序备用: three icon
// buttons, ↑ ↓ ×, (each 26 wide in the row, its last 6 DIPs hanging into
// the row's padding) nodeActGap apart.
// nodeRowX is a node row's inset at either side, nodeGap the room between
// its columns and nodeMarkW the width of the ✓ at its end: tighter than
// the sheet's paneX, as a row has several columns to fit.
const (
	nodeRowX  = space3
	nodeGap   = space2
	nodeMarkW = 14
)

const (
	nodeColW   = 56
	nodeActGap = 10
	nodeActW   = 3*26 + 2*nodeActGap
)

// siteStrip shows how long the route's other test sites take through the
// node it uses, and opens the dialog that changes them.
func (u *UI) siteStrip(c *ui.Context, p *pal, r RouteView, testing bool) {
	if len(r.Sites) == 0 { // the sites are set in 测速's menu
		return
	}
	ui.Row(c).Gap(space3).Padding(space3, paneX).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Wrap().GapX(space5).GapY(4).AlignItems(ui.Center).Grow(1).Shrink(1).Basis(0).MinWidth(0).Children(func() {
			if len(r.Sites) > 0 {
				ui.Text(c, i18n.T("经当前节点", "Through this node")).FontSize(11).TextColor(p.mute).NoWrap().Shrink(0).
					Tooltip(i18n.T("经当前节点请求各站点的耗时，不是下载速度", "Time to request each site through this node, not its download speed"))
			}
			_, node := u.node(r.Node)
			for _, s := range r.Sites {
				if node {
					u.see(r.Node, s.URL)
				}
				ui.Row(c.Key(s.URL)).Gap(6).AlignItems(ui.Baseline).Shrink(0).Tooltip(s.URL).Children(func() {
					ui.Text(c, s.Name).FontSize(12).FontWeight(500).TextColor(p.ink2).MaxWidth(150).MaxLines(1).Ellipsis("…")
					if testing {
						ui.Box(c).Size(36, 10).Radius(p.r(3)).Background(p.mute.Alpha(.2))
						return
					}
					if p.timedOut(s.Delay, s.Tested) {
						failTag(c, p, fmtSite(s), 11)
						return
					}
					ui.Text(c, fmtSite(s)).FontSize(12).FontFeatures("tnum").NoWrap().TextColor(siteColor(p, s.Delay, s.Tested))
				})
			}
		})
	})
}

// targetsDialog changes what route r is tested against. Each change takes
// effect at once; a new main target is tried first and refused if it fails.
func (u *UI) targetsDialog(c *ui.Context, p *pal, r RouteView) {
	h := &u.home
	busy := u.pending("targets:" + r.ID)
	save := func(list []routes.Target) {
		h.targetsErr = ""
		if u.app == nil {
			return
		}
		go func() {
			err := u.app.setRouteTargets(r.ID, list)
			if err != nil && u.win != nil {
				u.win.Update(func() { h.targetsErr = err.Error() })
			}
		}()
	}
	ui.Modal(c.Key("targets-dialog"), &h.targetsOpen, func() {
		ui.Column(c).Gap(12).Width(dialogW(c, 440)).Children(func() {
			ui.Text(c, fmt.Sprintf(i18n.T("%s的测速站点", "Test sites of %s"), r.Name)).FontSize(18).FontWeight(700).TextColor(p.ink).MaxLines(1)
			ui.Text(c, i18n.T("第一个是主目标：节点列表的延迟和自动选择都按它。其余的只经当前节点测，用来参考。", "The first is the main target: the node list's delays and Auto go by it. The others are only tested through the current node, for reference.")).FontSize(12).TextColor(p.mute)
			ui.Column(c).Children(func() {
				for i, t := range r.Targets {
					ui.Row(c.Key(t.URL)).Gap(10).Padding(7, 0).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).Children(func() {
						ui.Column(c).Gap(1).Grow(1).Shrink(1).Basis(0).MinWidth(0).Children(func() {
							ui.Text(c, t.Name).FontSize(13).FontWeight(600).TextColor(p.ink).MaxLines(1).Ellipsis("…")
							ui.Text(c, t.URL).FontSize(11).TextColor(p.mute).MaxLines(1).Ellipsis("…").Tooltip(t.URL)
						})
						if i == 0 {
							ui.Text(c, i18n.T("主目标", "Main")).FontSize(11).FontWeight(600).TextColor(p.ink2).NoWrap().Shrink(0)
							return
						}
						btn(c.Key("main"), p, i18n.T("设为主目标", "Make main")).Shrink(0).Disabled(busy).OnClick(func() {
							list := slices.Clone(r.Targets)
							list[0], list[i] = list[i], list[0]
							save(list)
						})
						btn(c.Key("remove"), p, i18n.T("移除", "Remove")).Shrink(0).Disabled(busy).OnClick(func() {
							save(slices.Delete(slices.Clone(r.Targets), i, i+1))
						})
					})
				}
			})
			add := func() {
				t, err := routes.ParseTarget(h.targetsNew)
				if err != nil {
					h.targetsErr = err.Error()
					return
				}
				h.targetsNew = ""
				save(append(slices.Clone(r.Targets), t))
			}
			if len(r.Targets) < routes.MaxTargets {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					label := i18n.T("网址，比如 www.bilibili.com", "An address, like www.bbc.com")
					in := ctlField(ui.TextInput(c.Key("target-new"), &h.targetsNew).Label(label).Placeholder(label), p, ctlM).
						Grow(1).Shrink(1).Basis(0).MinWidth(0)
					if in.Submitted() && strings.TrimSpace(h.targetsNew) != "" && !busy {
						add()
					}
					button(c.Key("target-add"), p, i18n.T("添加", "Add"), ctlPlain, ctlM).Disabled(busy || strings.TrimSpace(h.targetsNew) == "").OnClick(add)
				})
			}
			if h.targetsErr != "" {
				ui.Text(c, h.targetsErr).FontSize(12).TextColor(p.warn)
			}
			ui.Row(c).Gap(8).Margin(4, 0, 0, 0).AlignItems(ui.Center).Children(func() {
				btn(c.Key("target-reset"), p, i18n.T("恢复默认", "Reset")).Disabled(busy).OnClick(func() { save(nil) })
				ui.Box(c).Grow(1)
				if busy {
					ui.Text(c, i18n.T("测试中…", "Trying…")).FontSize(12).TextColor(p.mute).NoWrap()
				}
				btn(c.Key("target-done"), p, i18n.T("完成", "Done")).OnClick(func() { h.targetsOpen = false })
			})
		})
	})
}

// setNodeSort changes the picker's order explicitly. A frozen picking order
// notices the changed key on its next frame; test results and search do not.
func (h *homeUI) setNodeSort(by string) {
	h.sortBy = by
}

// pickOrderOf is each node's place in the picking list of route rid: the
// order the nodes ranked in when the picking began, which it keeps until the
// picking ends or the user explicitly chooses another order.
func (h *homeUI) pickOrderOf(rid string, nodes func() []NodeView) map[string]int {
	if h.pickFor != rid || h.pickSortBy != h.sortBy {
		all := nodes()
		sortNodes(all, func(n NodeView) NodeView { return n }, h.sortBy)
		h.pickOrder, h.pickFor, h.pickSortBy = nil, rid, h.sortBy
		for _, n := range all {
			h.pickOrder = append(h.pickOrder, n.Name)
		}
	}
	at := make(map[string]int, len(h.pickOrder))
	for i, name := range h.pickOrder {
		at[name] = i
	}
	return at
}

// missTally counts nodes out of a range by what leaves them out, in the
// order the range's rows go: "地区 8 · 来源 3".
func missTally(q routes.Policy, nodes []NodeView) string {
	n := map[string]int{}
	for _, x := range nodes {
		n[scopeMiss(q, x)]++
	}
	var parts []string
	for _, w := range []struct{ why, say string }{
		{"region", i18n.T("地区 %d", "%d by region")},
		{"provider", i18n.T("来源 %d", "%d by source")},
		{"node", i18n.T("未勾选 %d", "%d not picked")},
		{"except", i18n.T("已排除 %d", "%d excluded")},
	} {
		if n[w.why] > 0 {
			parts = append(parts, fmt.Sprintf(w.say, n[w.why]))
		}
	}
	return strings.Join(parts, " · ")
}

// outOfRangeSay is how many nodes range q leaves out and by what, "" for
// none: only a count, as a list of them would be tested on the group's
// target, where they mostly fail (#282, #377).
func outOfRangeSay(q routes.Policy, nodes []NodeView) string {
	var out []NodeView
	for _, n := range nodes {
		if scopeMiss(q, n) != "" {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return fmt.Sprintf(i18n.T("范围外还有 %d 个节点：%s", "%d more nodes are out of range: %s"), len(out), missTally(q, out))
}

// foundOutSay is what the search found that range q leaves out, "" for
// nothing: one node by name, more by count.
func foundOutSay(q routes.Policy, found []NodeView) string {
	switch len(found) {
	case 0:
		return ""
	case 1:
		why := map[string]string{
			"region":   i18n.T("地区", "its region"),
			"provider": i18n.T("来源", "its source"),
			"node":     i18n.T("没有勾选", "not picked"),
			"except":   i18n.T("已排除", "excluded"),
		}[scopeMiss(q, found[0])]
		return fmt.Sprintf(i18n.T("「%s」不在范围内：%s", "%s is out of range: %s"), found[0].Display, why)
	}
	return fmt.Sprintf(i18n.T("搜到的节点里有 %d 个不在范围内：%s", "%d of the nodes found are out of range: %s"), len(found), missTally(q, found))
}

// rankOf orders the node lists: fastest first, then the failed, then the
// untested last. A row that shows is tested (keepMeasured), and its result
// must not bring another untested row into view: a failure ranked below the
// untested ones did, and the list, row by row, tested every node it has
// while it never stopped moving (#282).
// sortNodes orders items by the node picker's column by: "" the delay to
// the main target, "ping", "down" (fastest first), "name" or "source".
// "source" leaves the providers' original order alone. Nodes with no measure
// go last, and ties keep their order.
func sortNodes[T any](items []T, node func(T) NodeView, by string) {
	if by == "source" {
		return
	}
	const none = 1 << 30
	key := func(n NodeView) float64 {
		switch by {
		case "ping":
			if n.Ping <= 0 {
				return none
			}
			return float64(n.Ping)
		case "down":
			if n.Download == nil || n.Download.Failed || n.Download.Mbps <= 0 {
				return none
			}
			return -n.Download.Mbps
		}
		return float64(rankOf(n))
	}
	if by == "name" {
		slices.SortStableFunc(items, func(a, b T) int { return naturalCompare(node(a).Display, node(b).Display) })
		return
	}
	slices.SortStableFunc(items, func(a, b T) int {
		ka, kb := key(node(a)), key(node(b))
		switch {
		case ka < kb:
			return -1
		case ka > kb:
			return 1
		}
		return 0
	})
}

// naturalCompare compares names as people read them: letters without case,
// and a run of digits by its number, so 香港 2 comes before 香港 10.
func naturalCompare(a, b string) int {
	ar, br := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	digit := func(r rune) bool { return r >= '0' && r <= '9' }
	i, j := 0, 0
	for i < len(ar) && j < len(br) {
		if digit(ar[i]) && digit(br[j]) {
			si, sj := i, j
			for i < len(ar) && digit(ar[i]) {
				i++
			}
			for j < len(br) && digit(br[j]) {
				j++
			}
			na := strings.TrimLeft(string(ar[si:i]), "0")
			nb := strings.TrimLeft(string(br[sj:j]), "0")
			if len(na) != len(nb) {
				return cmp.Compare(len(na), len(nb))
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			continue
		}
		if ar[i] != br[j] {
			return cmp.Compare(ar[i], br[j])
		}
		i, j = i+1, j+1
	}
	return cmp.Compare(len(ar)-i, len(br)-j)
}

func rankOf(n NodeView) int {
	switch {
	case !n.Tested:
		return 1 << 21
	case n.Delay <= 0:
		return 1 << 20
	}
	return n.Delay
}

// ---- Mode ----

// modeWord is a mode's name.
func modeWord(m string) string {
	switch m {
	case "rule":
		return i18n.T("规则", "Rule")
	case "global":
		return i18n.T("全局", "Global")
	case "direct":
		return i18n.T("直连", "Direct")
	}
	return m
}

// modeNoteNow is modeNote for the routing in use.
func (u *UI) modeNoteNow(m string) string {
	if m == "rule" && u.snap.Imported != nil {
		return i18n.T("按这份配置的规则分流", "Split by this config's rules")
	}
	return modeNote(m)
}

// modeNote is what a mode does, in a few words.
func modeNote(m string) string {
	switch m {
	case "rule":
		return i18n.T("按规则分到 5 条路由", "Split into 5 routes by rule")
	case "global":
		return i18n.T("所有流量走当前出口", "All traffic takes the current exit")
	case "direct":
		return i18n.T("不经过任何节点", "Through no node")
	}
	return ""
}

// section is a row of an expanded view: a title on the left, the
// content, and a control on the right.
func section(c *ui.Context, p *pal, title, sub string, content func(), control func()) {
	ui.Row(c).Gap(18).Padding(14, 0).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Width(180).Gap(3).Children(func() {
			disp(ui.Text(c, title), p).FontSize(18).FontWeight(700).TextColor(p.ink)
			if sub != "" {
				ui.Text(c, sub).FontSize(11.5).TextColor(p.mute)
			}
		})
		ui.Column(c).Grow(1).Children(content)
		if control != nil {
			control()
		}
	})
}

// ---- Takeover ----

func (u *UI) entryNames() []string {
	var names []string
	if t := u.snap.Takeover; t.On {
		if t.System.Wanted {
			names = append(names, i18n.T("系统代理", "System proxy"))
		}
		if t.Tun.Wanted {
			names = append(names, "TUN")
		}
		if t.Gateway.Wanted {
			names = append(names, i18n.T("网关", "Gateway"))
		}
	}
	return names
}

// lockWord is the exit lock's line under the entries where a group is
// locked and the lock holds by the system proxy alone or not at all:
// which groups it refuses while takeover is off, what stands in for a
// TUN that is lost, or why it can't hold.
func (u *UI) lockWord(c *ui.Context, p *pal) {
	l := u.snap.Takeover.Lock
	if l == nil {
		return
	}
	var names []string
	for _, r := range u.snap.Routes {
		if r.Locked {
			names = append(names, r.Name)
		}
	}
	// Takeover is off, so there is no TUN: only what follows the system
	// proxy reaches bowel to be refused. The line says by what it holds,
	// before the names, which may be cut; the tooltip says what that leaves out.
	text, col := i18n.T("出口锁定 · 经系统代理拦下 ", "Exit lock · refusing via the system proxy: ")+strings.Join(names, i18n.T("、", ", ")), p.ink2
	tip := proxyOnlySay()
	if l.Detail != "" {
		text, tip = l.Detail, l.Detail
	}
	if l.Status == "error" {
		col = p.signal
	}
	ui.Box(c).Height(1).BorderStyle(ui.BorderDashed).BorderWidth(1, 0, 0, 0).BorderColor(p.hair)
	ui.Row(c.Key("lock-word")).Gap(6).Padding(6, 0).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, lockIcon).Size(11, 11).Shrink(0).TextColor(col)
		ui.Text(c, text).FontSize(11.5).TextColor(col).SingleLine().Shrink(1).MinWidth(0).Tooltip(tip)
	})
}

// gatewayWord is the gateway's line on the board, under the entries. It
// has no switch: it says in a word where the gateway stands (off, manual,
// automatic), and a click opens the takeover, where it is set up. When
// something is wrong, what is wrong stands in the word's place.
func (u *UI) gatewayWord(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	ui.Row(c).Wrap().Justify(ui.Start).Padding(6, 0).GapX(12).GapY(2).AlignItems(ui.Baseline).Children(func() {
		col := p.faint
		if t.On && t.Gateway.Wanted {
			col = p.ink
		}
		dispIn(ui.Text(c, i18n.T("网关", "Gateway")), p, col).FontSize(20).FontWeight(600).TextColor(col).NoWrap().Shrink(0).Grow(1)
		dot, text := u.gatewayStatus(p)
		if !t.Gateway.Wanted || dot == p.good {
			text = gatewayStep(t.Gateway)
		}
		ui.Row(c).Gap(6).Shrink(1).MinWidth(0).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(6, 6).Radius(p.r(3)).Background(dot).Shrink(0)
			tcol := p.mute
			if dot == p.signal {
				tcol = p.signal
			}
			ui.Text(c, text).FontSize(11.5).TextColor(tcol).Shrink(1).MinWidth(0).MaxLines(1).Ellipsis("…")
		})
	})
}

// entryWord is a way of taking over on the board. Only its switch changes
// it: a click anywhere else opens the takeover cell, as on any cell.
func (u *UI) entryWord(c *ui.Context, p *pal, id, word string, e Entry) {
	t := u.snap.Takeover
	active := t.On && e.Wanted && e.Status == "on"
	busy := u.pending("entry:" + id)
	ui.Row(c.Key(id)).Gap(12).Padding(6, 0).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Wrap().Justify(ui.Start).GapX(12).GapY(2).AlignItems(ui.Baseline).Grow(1).Shrink(1).Basis(0).MinWidth(0).Children(func() {
			col := p.faint
			if t.On && e.Wanted {
				col = p.ink
			}
			// The word keeps its single line. When the status doesn't fit beside
			// it (long English labels in a narrow window) the row wraps and the
			// status drops under the word instead of splitting it.
			// The word flies to the title of its card when the cell opens.
			u.share(c, entryMatch{id}, "entry:"+id, func(c *ui.Context) ui.Element {
				return shimmer(dispIn(ui.Text(c, word), p, col).FontSize(20).FontWeight(600).TextColor(col).NoWrap(), busy, p)
			}).Shrink(0).Grow(1)
			dot, text, tcol := p.faint, i18n.T("未使用", "Not in use"), p.mute
			switch {
			case id == "tun" && e.Asking:
				dot, text, tcol = p.warn, tunAskWait(), p.warn
			case busy:
				text = i18n.T("正在应用…", "Applying…")
			case e.Status == "hijacked":
				dot, text, tcol = p.signal, i18n.T("被其他程序改掉了", "Changed by another app"), p.signal
			case e.Status == "error":
				dot, text, tcol = p.signal, e.Detail, p.signal
			case active:
				dot, text = p.good, i18n.T("生效中", "Active")
			case id == "tun" && t.On && t.System.Wanted && !e.Wanted:
				// On the system proxy alone, what TUN adds is what there is to
				// say beside its switch. The one authorization is in the card.
				text = i18n.T("不认系统代理的应用要开它", "For apps that ignore the system proxy")
			case id == "tun" && e.Status == "install":
				text = i18n.T("未使用 · 首次需要授权", "Not in use · Needs approval once")
			}
			ui.Row(c).Gap(6).Shrink(1).MinWidth(0).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Radius(p.r(3)).Background(dot).Shrink(0)
				shimmer(ui.Text(c, text).FontSize(11.5).TextColor(tcol).Shrink(1).MinWidth(0), busy, p)
			})
		})
		label := i18n.T("使用系统代理", "Use the system proxy")
		if id == "tun" {
			label = i18n.T("使用 TUN", "Use TUN")
		}
		want := t.On && e.Wanted
		if toggle(c.Key("switch"), p, &want).Label(label).Disabled(busy).Shrink(0).Changed() && u.app != nil {
			u.do(func() error {
				if id == "sys" {
					return u.app.setSystemProxy(want)
				}
				return u.app.setTun(want)
			})
		}
	})
}

func kv(c *ui.Context, p *pal, rows [][2]string) {
	ui.Column(c).Gap(5).Children(func() {
		for _, r := range rows {
			ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
				ui.Text(c, r[0]).FontSize(12).TextColor(p.mute).Width(110).Shrink(0)
				ui.Text(c, r[1]).FontSize(12).TextColor(p.ink).Grow(1)
			})
		}
	})
}

// ---- Routes ----

// The names on the board share one column, so the nodes beside them line
// up: it is as wide as the longest name, from the 58 it had when names
// were short to a share of the cell, past which a name ends in "…".
const (
	routeNameMin   = 58
	routeNameShare = .35
)

// routeNameColumn is the names' column for names this wide, in a cell
// whose rows are avail wide.
func routeNameColumn(widths []float32, avail float32) float32 {
	w := float32(routeNameMin)
	for _, x := range widths {
		w = max(w, float32(math.Ceil(float64(x))))
	}
	return min(w, max(routeNameMin, float32(math.Floor(float64(avail*routeNameShare)))))
}

// routeRowH is a route's row on the board.
const routeRowH = 34

// devNetsShown is whether the board lists 开发者网络: the developer
// networks route anything. Building that (overlayOf: every route, compiled)
// costs too much for every frame, so it is kept until the snapshot or the
// settings shown change.
func (u *UI) devNetsShown() bool {
	h := &u.home
	k := devNetsKey{u.snapSeq, u.set.seq, u.set.over == nil}
	if h.devAt != k || !h.devKnown {
		h.devAt, h.devKnown = k, true
		h.dev = u.snap.Imported == nil && !overlayOf(u.shownSettings(), u.snap.Dev.Env).Empty()
	}
	return h.dev
}

// devNetsKey says which snapshot and settings devNetsShown was worked out for.
type devNetsKey struct {
	snap, set int
	saved     bool
}

func (u *UI) routesNormal(c *ui.Context, p *pal, w, h float32) {
	var shown []RouteView
	var other *RouteView
	var widths []float32
	for _, r := range u.snap.Routes {
		if r.ID == routes.Default {
			other = &r
			continue
		}
		shown = append(shown, r)
	}
	// The developer networks first, as in the list they open: before
	// every group, and kept direct.
	// Only a phone's board has the row; the desktop lists them in 分组策略.
	dev := onPhone(c) && u.devNetsShown()
	if u.snap.Imported == nil { // in the order they match
		order := u.shownSettings().Routing.GroupOrder()
		slices.SortStableFunc(shown, func(a, b RouteView) int {
			return cmp.Compare(slices.Index(order, a.ID), slices.Index(order, b.ID))
		})
	}
	// As many rows as fit, 其他流量 last whatever: it is where the rest
	// goes. What doesn't fit is one row more that says how many.
	room := int((h - 16 - 18 - 30) / routeRowH)
	if dev {
		room--
	}
	var hidden []RouteView
	total := len(shown)
	if other != nil {
		total++
	}
	if h > 0 && total > room && !u.home.short {
		keep := max(1, room-2)
		if other == nil {
			keep = max(1, room-1)
		}
		if keep < len(shown) {
			shown, hidden = shown[:keep], shown[keep:]
		}
	}
	if other != nil {
		shown = append(shown, *other)
	}
	for _, r := range shown {
		nw, _ := c.MeasureText(0, ui.Span{Text: r.Name, Size: 12.5, Weight: 600})
		widths = append(widths, nw)
	}
	devName := i18n.T("开发者网络", "Developer networks")
	all := widths
	if dev {
		nw, _ := c.MeasureText(0, ui.Span{Text: devName, Size: 12.5, Weight: 600})
		all = append(slices.Clone(widths), nw)
	}
	nameW := routeNameColumn(all, w-32)
	pad(c, 16).Children(func() {
		cellKicker(c, p, "routes", i18n.T("分组策略", "Route groups"))
		var list ui.Element
		if u.home.short {
			// A phone on its side: too short for more than a row or two,
			// so every group is there, a scroll away.
			list = ui.Scroll(c.Key("routes-normal"))
		} else {
			list = ui.Column(c.Key("routes-normal"))
		}
		list.Grow(1).MinHeight(0).Margin(6, 0, 0, 0).ClipY().Children(func() {
			if dev {
				u.devRow(c, p, devName, nameW)
			}
			for i, r := range shown {
				u.routeRow(c, p, r, nameW, widths[i] > nameW)
			}
			if len(hidden) > 0 {
				u.routesMore(c, p, hidden)
			}
		})
	})
}

// devRow is the developer networks' row on the board: kept direct, before
// every group; it opens the list, where they are at the top.
func (u *UI) devRow(c *ui.Context, p *pal, name string, nameW float32) {
	b := ui.ButtonBase(c.Key("devnets")).Row().Gap(10).Height(routeRowH).Shrink(0).AlignItems(ui.Center).
		OnClick(func() { u.home.x, u.home.sub, u.home.query, u.home.region = "routes", "", "", "" })
	b.Children(func() {
		u.shareBox(c, "card:devnets", rowLine(p))
		u.shareMark(c, "devnets", func(c *ui.Context) ui.Element { return swatch(c, p.faint, 8).Shrink(0) })
		u.share(c, routeNameMatch{"devnets"}, "route:devnets", func(c *ui.Context) ui.Element {
			return ui.Text(c, name).FontSize(12.5).FontWeight(600).TextColor(p.ink).Width(nameW).Shrink(0).SingleLine().Transition(colorsMove)
		})
		if u.anyLocked() {
			ui.Box(c).Size(11, 11).Shrink(0).Margin(0, 0, 0, -4)
		}
		word := i18n.T("直接连接", "Direct")
		if ts := u.snap.Dev.Env.Tailscale; ts.Installed {
			word = "Tailscale " + meshWord(u.shownSettings(), ts)
		}
		ui.Text(c, word).FontSize(14).FontWeight(600).TextColor(p.ink).Grow(1).Shrink(1).MinWidth(0).SingleLine()
	})
}

// routesMore is the row for the groups the board has no room for: their
// colors, how many, how many are down, and the way to all of them.
func (u *UI) routesMore(c *ui.Context, p *pal, hidden []RouteView) {
	down := 0
	for _, r := range hidden {
		if _, say := lockNow(r); say != "" {
			down++
		} else if n, ok := u.node(r.Node); ok && !r.Direct && n.Tested && n.Delay <= 0 {
			down++
		}
	}
	b := ui.ButtonBase(c.Key("routes-more")).Row().Gap(8).Height(routeRowH).AlignItems(ui.Center).
		OnClick(func() { u.home.x, u.home.sub, u.home.query, u.home.region = "routes", "", "", "" })
	b.Children(func() {
		ui.Row(c).Gap(3).Shrink(0).Children(func() {
			for _, r := range hidden {
				swatch(c, p.routeColor(r.ID), 7)
			}
		})
		ui.Text(c, fmt.Sprintf(i18n.T("+%d 个分组策略", "+%d more groups"), len(hidden))).FontSize(12.5).FontWeight(600).TextColor(p.ink2).NoWrap()
		if down > 0 {
			ui.Text(c, fmt.Sprintf(i18n.T("· %d 条不通", "· %d down"), down)).FontSize(12).TextColor(p.signal).NoWrap()
		}
		ui.Spacer(c)
		col := p.mute
		if b.Hovered() {
			col = p.ink
		}
		ui.Text(c, i18n.T("展开 →", "Open →")).FontSize(12).TextColor(col).NoWrap()
	})
}

func (u *UI) routeRow(c *ui.Context, p *pal, r RouteView, nameW float32, cut bool) {
	rid := r.ID
	b := ui.ButtonBase(c.Key(rid)).Row().Gap(10).Height(routeRowH).Shrink(0).AlignItems(ui.Center).
		OnClick(func() {
			u.home.x, u.home.query, u.home.region = "routes", "", ""
			if !r.Direct || routes.ChoosesExit(rid) && u.snap.Imported == nil {
				u.home.sub = rid
			}
		})
	if !u.inMode(rid) {
		b.Opacity(.35)
	}
	b.Children(func() {
		u.shareBox(c, "card:"+rid, rowLine(p))
		u.shareMark(c, rid, func(c *ui.Context) ui.Element { return swatch(c, p.routeColor(rid), 8).Shrink(0) })
		u.share(c, routeNameMatch{rid}, "route:"+rid, func(c *ui.Context) ui.Element {
			t := ui.Text(c, r.Name).FontSize(12.5).FontWeight(600).TextColor(p.ink).Width(nameW).Shrink(0).SingleLine().Transition(colorsMove)
			if cut {
				t = t.Tooltip(r.Name)
			}
			return t
		})
		// The lock's slot, on every row once one is locked, so that the
		// exits stay in a column.
		if r.Locked {
			lockMark(c, p, r, 11).Margin(0, 0, 0, -4)
		} else if u.anyLocked() {
			ui.Box(c).Size(11, 11).Shrink(0).Margin(0, 0, 0, -4)
		}
		name, delay := i18n.T("直接连接", "Direct"), i18n.T("国内 · 局域网", "Domestic · LAN")
		if r.Reject {
			name, delay = noNodeWord(r), ""
		}
		n, hasNode := u.node(r.Node)
		n = n.On(r.ID)
		hasNode = hasNode && !r.Direct
		if hasNode {
			u.see(n.Name, r.Main.URL)
			name, delay = n.Display, fmtDelay(n)
		} else if r.Direct && routes.ChoosesExit(rid) && u.snap.Imported == nil {
			delay = "—" // direct by choice, whatever it holds
		}
		exit := func(c *ui.Context) ui.Element {
			text := func() ui.Element {
				return shimmer(ui.Text(c, name).FontSize(14).FontWeight(600).TextColor(p.ink).Grow(1).Shrink(1).MinWidth(0).SingleLine().
					ContentTransition(morphText), u.pending("node:"+rid), p)
			}
			if hasNode {
				return flagged(c, p, n, 14, func() { text() }).Grow(1).Shrink(1).Basis(0).MinWidth(0)
			}
			return text()
		}
		u.share(c, routeExitMatch(rid), "exit:"+rid, exit)
		if hasNode && n.Tested && !p.timedOut(n.Delay, n.Tested) {
			u.share(c, delayMatch{rid}, "delay:"+rid, func(c *ui.Context) ui.Element {
				return ui.Text(c, delay).FontSize(11.5).FontFeatures("tnum").TextColor(p.mute).NoWrap().Shrink(0).Transition(colorsMove)
			})
		} else {
			ui.Text(c, delay).FontSize(11.5).FontFeatures("tnum").TextColor(p.mute).NoWrap().Shrink(0)
		}
	})
}

// ---- Speed ----

// speedLine is the speed cell's rates: down, then up.
func speedLine(c *ui.Context, p *pal, t Tick) ui.Element {
	return ui.Row(c).Gap(20).AlignItems(ui.Baseline).Children(func() {
		dv, du := splitRate(t.Down)
		uv, uu := splitRate(t.Up)
		ui.Row(c).AlignItems(ui.Baseline).Gap(3).Shrink(0).Children(func() {
			disp(ui.Text(c, "↓ "+dv), p).FontSize(textPage).FontWeight(600).FontFeatures("tnum").TextColor(p.ink).NoWrap()
			ui.Text(c, du).FontSize(11.5).TextColor(p.mute).NoWrap()
		})
		if cellNarrow {
			return // the download alone: the upload is the open 流量's
		}
		ui.Row(c).AlignItems(ui.Baseline).Gap(3).Shrink(0).Children(func() {
			ui.Text(c, "↑ "+uv).FontSize(15).FontWeight(600).FontFeatures("tnum").TextColor(p.ink2).NoWrap()
			ui.Text(c, uu).FontSize(11.5).TextColor(p.mute).NoWrap()
		})
	})
}

// sharedBars is the last 90 seconds' bars, hh tall, under the map and in
// its expanded view: one box between them, which grows and moves as the
// map opens rather than one set of bars going and another coming, the
// same seconds in both.
func (u *UI) sharedBars(c *ui.Context, p *pal, hh float32) ui.Element {
	slot := ui.Box(c.Key("bars-slot")).Height(hh).FillWidth().Shrink(0)
	if shareCell == "" {
		return slot.Children(func() { u.trafficBars(c, p, 90).Fill() })
	}
	return slot.Children(func() {
		u.shareBox(c, "bars", func(c *ui.Context) ui.Element { return u.trafficBars(c, p, 90) })
	})
}

// trafficBars stacks each second's download by route, in route colors.
func (u *UI) trafficBars(c *ui.Context, p *pal, n int) ui.Element {
	hist := u.home.hist
	if len(hist) > n {
		hist = hist[len(hist)-n:]
	}
	order := []string{"direct", "dev", "ai", "default", "media"}
	return ui.Box(c).FillWidth().Draw(func(pt *ui.Painter, r ui.Rect) {
		// Not taken over and nothing recorded: a flat line. What was recorded
		// is drawn either way, as an app pointed at the port makes it.
		if !u.snap.Takeover.On && !u.home.moved() {
			pt.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, p.hair, 0)
			return
		}
		var peak int64 = 1
		for _, t := range hist {
			peak = max(peak, t.Down)
		}
		bw := r.W / float32(n)
		off := float32(n - len(hist))
		for i, t := range hist {
			y := r.Y + r.H
			for _, id := range order {
				v := t.ByRoute[id]
				if v <= 0 {
					continue
				}
				bh := r.H * float32(v) / float32(peak) / 1.05
				pt.Fill(ui.Rect{X: r.X + (off+float32(i))*bw + .5, Y: y - bh, W: max(bw-1.2, .5), H: bh}, p.routeColor(id).Alpha(.85), 0)
				y -= bh
			}
		}
	})
}

// ---- Apps ----

// cellNarrow is whether the cell being built is too narrow for its lines'
// furniture: a tablet upright gives 连接 and 流量 under 200 DIPs each. Its
// lines then keep their words and drop what sits beside them (an app's
// host and bar, an event's time, the foot's count, the upload speed),
// rather than run over each other.
var cellNarrow bool

func (u *UI) appsNormal(c *ui.Context, p *pal, box ui.Rect) {
	cellNarrow = box.W < 260
	defer func() { cellNarrow = false }()
	narrow := cellNarrow
	apps := u.tick.Apps
	var peak int64 = 1
	for _, a := range apps {
		peak = max(peak, a.Down)
	}
	pad(c, 14).Children(func() {
		cellKicker(c, p, "apps", connsWord())
		// Who is using it, the busiest two, then what just happened, as
		// many lines as there is room for.
		ui.Column(c).Gap(4).Margin(8, 0, 0, 0).Shrink(0).Children(func() {
			if len(apps) == 0 {
				ui.Text(c, i18n.T("现在没有经过 Bowel 的连接", "No connections through Bowel right now")).FontSize(12).TextColor(p.mute)
			}
			for i, a := range apps {
				if i >= homeRows(2) {
					break
				}
				ui.Row(c.Key(a.App)).Gap(10).AlignItems(ui.Center).Transition(ui.ElementTransition{Animation: &motion}).Children(func() {
					ui.Row(c).Gap(6).Grow(1).Shrink(1).MinWidth(0).Children(func() {
						u.share(c, appMatch{a.App}, "app:"+a.App, func(c *ui.Context) ui.Element {
							// At most most of the room, so the host still shows.
							return ui.Text(c, a.App).FontSize(12).TextColor(p.ink).MaxLines(1).Ellipsis("…").Shrink(0).MaxWidth(110).Transition(colorsMove)
						})
						if !narrow {
							ui.Text(c, a.Host).FontSize(12).TextColor(p.mute).MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0)
						}
					})
					if !narrow {
						ui.Box(c).Width(56).Height(3).Radius(p.r(2)).Background(p.hair).Shrink(0).Children(func() {
							ui.Box(c).WidthPercent(float32(a.Down) / float32(peak) * 100).FillHeight().Radius(p.r(2)).Background(p.routeColor(a.Route))
						})
					}
					// Its own width at the column's end, not a box it is
					// aligned in, so that it travels as the words it is.
					app, down := a.App, a.Down
					ui.Row(c).Width(64).Shrink(0).Justify(ui.End).Children(func() {
						u.share(c, rateMatch{app}, "rate:"+app, func(c *ui.Context) ui.Element {
							return ui.Text(c, fmtRate(down)).FontSize(12).FontFeatures("tnum").TextColor(p.ink2).NoWrap().Transition(colorsMove)
						})
					})
				})
			}
		})
		ui.Box(c).Height(1).Margin(7, 0, 6, 0).Shrink(0).BorderStyle(ui.BorderDashed).BorderWidth(1, 0, 0, 0).BorderColor(p.hair)
		evs := u.events()
		ui.Column(c).Gap(5).Grow(1).MinHeight(0).ClipY().Children(func() {
			if len(evs) == 0 {
				ui.Text(c, i18n.T("没有经过 Bowel 的流量", "No traffic through Bowel")).FontSize(11.5).TextColor(p.mute)
			}
			// Whole lines only, as many as its height leaves room for.
			n := min(6, max(1, int((box.H-125)/20)))
			for i, ev := range evs {
				if i >= n {
					break
				}
				u.eventLine(c, p, ev, i)
			}
		})
		u.eventsFoot(c, p)
	})
}

// connsWord is the connections cell's name: who is using it and what
// just happened, together.
func connsWord() string { return i18n.T("连接", "Connections") }

func (u *UI) appsExpanded(c *ui.Context, p *pal) {
	apps := u.tick.Apps
	var peak int64 = 1
	for _, a := range apps {
		peak = max(peak, a.Down)
	}
	u.detailHead(c, p, "apps", connsWord(), func() { detailTitle(c, p, i18n.T("应用与实时事件", "Apps and live events")) }, func() {
		btn(c, p, i18n.T("在活动中查看 →", "View in Activity →")).OnClick(func() { u.act.showAllConns(); u.page = "activity" })
	})
	scrollShares(ui.Scroll(c.Key("apps-x")).Grow(1).Padding(14, paneX, 18, paneX), func() {
		kicker(c, p, i18n.T("谁在用", "Who's using it"))
		for _, a := range apps {
			app := a.App
			// The hover reaches out past the text, which keeps to the cards' edge.
			b := ui.ButtonBase(c.Key(app)).Row().Gap(14).Padding(11, 6).Margin(0, -6).AlignItems(ui.Center).Radius(p.r(6)).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).
				OnClick(func() { u.act.filterApp(app); u.page = "activity" })
			if b.Hovered() {
				b.Background(p.hover)
			}
			b.Children(func() {
				u.share(c, appMatch{app}, "app:"+app, func(c *ui.Context) ui.Element {
					return ui.Text(c, app).FontSize(15).FontWeight(700).TextColor(p.ink).Width(160).Shrink(0).MaxLines(1).Ellipsis("…").Tooltip(app)
				})
				ui.Text(c, a.Host).FontSize(12).TextColor(p.mute).Grow(1).Shrink(1).Basis(0).MinWidth(0).MaxLines(1).Ellipsis("…")
				ui.Box(c).Width(100).Height(3).Radius(p.r(2)).Background(p.hair).Shrink(0).Children(func() {
					ui.Box(c).WidthPercent(float32(a.Down) / float32(peak) * 100).FillHeight().Radius(p.r(2)).Background(p.routeColor(a.Route))
				})
				ui.Text(c, fmtRate(a.Down)).FontSize(12).FontFeatures("tnum").TextColor(p.ink).Width(80).Shrink(0).NoWrap().TextAlign(ui.End)
				ui.Text(c, fmt.Sprintf(i18n.T("%d 连接", "%d conns"), a.Conns)).FontSize(12).TextColor(p.mute).MinWidth(54).Shrink(0).NoWrap()
				ui.Text(c, "›").FontSize(13).TextColor(p.mute).Shrink(0)
			})
		}
		if len(apps) == 0 {
			ui.Text(c, i18n.T("现在没有经过 Bowel 的连接", "No connections through Bowel right now")).FontSize(12.5).TextColor(p.mute).Padding(20, 0)
		}
		ui.Box(c).Height(22)
		kicker(c, p, i18n.T("实时事件", "Live events"))
		ui.Column(c.Key("events-x")).Gap(7).Margin(8, 0, 0, 0).Children(func() {
			for i, ev := range u.events() {
				u.eventLine(c, p, ev, i)
			}
		})
	})
	ui.Column(c).Padding(0, paneX, 14, paneX).Children(func() { u.eventsFoot(c, p) })
}

// ---- Events ----

func (u *UI) eventLine(c *ui.Context, p *pal, ev Event, i int) {
	ui.Row(c.Key(ev.Time.UnixNano() + int64(i))).Gap(8).Transition(ui.ElementTransition{Animation: &motion, Enter: &ui.Motion{Y: -4}}).Children(func() {
		if !cellNarrow {
			ui.Text(c, ev.Time.Format("04:05")).FontSize(11.5).FontFeatures("tnum").TextColor(p.faint).Width(40)
		}
		col := p.ink2
		if ev.Failed {
			col = p.signal
		}
		where := u.route(ev.Route).Name
		if ev.Node != "" {
			where += " · " + ev.Node
		}
		if ev.Failed {
			where += i18n.T(" · 失败", " · Failed")
		}
		// The words are a piece of their own, which 刚刚's other views
		// have too: they travel between them.
		if cellNarrow {
			// Its words alone, ellipsized at the cell's edge: not the shared
			// piece, which keeps its whole line to fly with.
			ui.Text(c, ev.Text).FontSize(11.5).TextColor(col).MaxLines(1).Ellipsis("…").Grow(1).Shrink(1).MinWidth(0)
			return
		}
		u.eventText(c, p, ev, i, 11.5, col)
		ui.Text(c, where).FontSize(11.5).TextColor(p.mute).MaxLines(1).Ellipsis("…").Grow(1).Shrink(1).MinWidth(0)
	})
}

// eventText is an event's words, shared between 刚刚's views.
func (u *UI) eventText(c *ui.Context, p *pal, ev Event, i int, size float32, col ui.Color) ui.Element {
	key := fmt.Sprintf("ev:%d:%d", ev.Time.UnixNano(), i)
	return u.share(c, eventMatch{key}, key, func(c *ui.Context) ui.Element {
		return ui.Text(c, ev.Text).FontSize(size).TextColor(col).NoWrap().Shrink(0).Transition(colorsMove)
	})
}

// routeExitMatch is the Match of route rid's exit in 分组策略: the default
// route's own, apart from the hero's exit, which is the same node.
func routeExitMatch(rid string) any {
	if rid == routes.Default {
		return exitMatch{"routes:" + rid}
	}
	return exitMatch{rid}
}

// colorsMove eases a shared piece's colors from view to view: its copy
// is one element on its way, built as each view has it.
var colorsMove = ui.ElementTransition{Animation: &motion, Colors: true}

// heroLogo is the logo's line on top of the hero, shared by its views.
func (u *UI) heroLogo(c *ui.Context, p *pal, h float32) ui.Element {
	return u.share(c, logoMatch{}, "logo", func(c *ui.Context) ui.Element { return logoMark(c, p.ink2, h) }).Margin(0, 2, 0, 0)
}

// events are 刚刚's events: those held while paused, the live ones otherwise.
func (u *UI) events() []Event {
	if u.home.paused != nil {
		return u.home.paused
	}
	return u.tick.Events
}

// eventsFoot is 刚刚's last line: how it stands, pause or go on, the log.
func (u *UI) eventsFoot(c *ui.Context, p *pal) {
	h := &u.home
	ui.Row(c.Key("events-foot")).Gap(12).Margin(6, 0, 0, 0).AlignItems(ui.Center).Children(func() {
		st := i18n.T("实时", "Live")
		if h.paused != nil {
			n := 0
			var last time.Time
			if len(h.paused) > 0 {
				last = h.paused[0].Time
			}
			for _, ev := range u.tick.Events {
				if ev.Time.After(last) {
					n++
				}
			}
			st = fmt.Sprintf(i18n.T("已暂停 · %d 条新事件", "Paused · %d new"), n)
		}
		st = fmt.Sprintf(i18n.T("%d 个连接 · ", "%d connections · "), u.tick.Active) + st
		if cellNarrow {
			ui.Spacer(c)
		} else {
			ui.Text(c, st).FontSize(11).TextColor(p.mute).Grow(1).NoWrap().Shrink(1).MinWidth(0).MaxLines(1).Ellipsis("…")
		}
		label := i18n.T("暂停", "Pause")
		if h.paused != nil {
			label = i18n.T("继续", "Resume")
		}
		link(c.Key("events-pause"), p, label, func() {
			if h.paused != nil {
				h.paused = nil
			} else {
				h.paused = append([]Event{}, u.tick.Events...)
			}
		})
		link(c.Key("events-log"), p, i18n.T("完整日志 →", "Full log →"), func() { u.act.showLogs(); u.page = "activity" })
	})
}

func (u *UI) eventsNormal(c *ui.Context, p *pal) {
	pad(c, 14).Children(func() {
		cellKicker(c, p, "events", i18n.T("刚刚", "Just now"))
		evs := u.events()
		ui.Column(c).Gap(5).Margin(8, 0, 0, 0).Grow(1).MinHeight(0).ClipY().Children(func() {
			if len(evs) == 0 {
				ui.Text(c, i18n.T("没有经过 Bowel 的流量", "No traffic through Bowel")).FontSize(11.5).TextColor(p.mute)
			}
			for i, ev := range evs {
				if i >= homeRows(6) {
					break
				}
				u.eventLine(c, p, ev, i)
			}
		})
		u.eventsFoot(c, p)
	})
}

func (u *UI) eventsExpanded(c *ui.Context, p *pal) {
	u.detailHead(c, p, "events", i18n.T("刚刚", "Just now"), func() { detailTitle(c, p, i18n.T("实时事件", "Live events")) }, func() {
		btn(c.Key("all-conns"), p, i18n.T("全部连接 →", "All connections →")).OnClick(func() { u.act.showAllConns(); u.page = "activity" })
	})
	scrollShares(ui.Scroll(c.Key("events-x")).Grow(1).Padding(8, paneX, 8, paneX).Gap(7), func() {
		for i, ev := range u.events() {
			u.eventLine(c, p, ev, i)
		}
	})
	ui.Column(c).Padding(0, paneX, 14, paneX).Children(func() { u.eventsFoot(c, p) })
}

// rulesWord is "rule" or "rules" for n, in English; Chinese has no plural
// and its format strings leave the word out.
func rulesWord(n int) string {
	if n == 1 {
		return "rule"
	}
	return "rules"
}

// compactRouteRows are the groups in 分组策略's taller compact view: each
// on its exit, its color down the side, its share of today and its delay.
func (u *UI) compactRouteRows(c *ui.Context, p *pal, rows []RouteView) {
	for i, r := range rows {
		rid := r.ID
		row := ui.Row(c.Key(rid)).Gap(10).AlignItems(ui.Stretch).Padding(8, 0)
		row.Children(func() {
			// The line between rows is the row's box, under it, as the
			// board's and the list's rows have theirs: it travels with
			// them. The last row has none.
			line := rowLine(p)
			if i == len(rows)-1 {
				line = func(c *ui.Context) ui.Element { return ui.Box(c) }
			}
			u.shareBox(c, "card:"+rid, line)
			u.shareMark(c, rid, func(c *ui.Context) ui.Element {
				return ui.Box(c).Width(3).Radius(p.r(2)).Background(p.routeColor(rid)).Shrink(0)
			})
			ui.Column(c).Gap(3).Grow(1).Basis(0).MinWidth(0).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
						u.share(c, routeNameMatch{rid}, "route:"+rid, func(c *ui.Context) ui.Element {
							return ui.Text(c, r.Name).FontSize(11).FontWeight(600).TextColor(p.mute).SingleLine().Shrink(1).MinWidth(0).
								Transition(colorsMove)
						})
					})
					if r.Share > 0 {
						ui.Text(c, fmt.Sprintf("%d%%", int(r.Share*100+.5))).FontSize(11).FontFeatures("tnum").TextColor(p.faint).NoWrap().Shrink(0)
					}
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).MinWidth(0).Children(func() {
					n, ok := u.node(r.Node)
					if !ok {
						ui.Text(c, u.exitWord(r)).FontSize(textRow).FontWeight(600).TextColor(p.ink2).SingleLine().Grow(1).Basis(0).MinWidth(0)
						return
					}
					// The same node, name and delay as the board's row
					// has: they travel between the two lists.
					u.share(c, routeExitMatch(rid), "exit:"+rid, func(c *ui.Context) ui.Element {
						return flagged(c, p, n, 13.5, func() {
							ui.Text(c, n.Display).FontSize(textRow).FontWeight(600).TextColor(p.ink).SingleLine().Shrink(1).MinWidth(0).Tooltip(n.Display)
						}).Grow(1).Shrink(1).Basis(0).MinWidth(0)
					})
					if p.timedOut(n.Delay, n.Tested) {
						failTag(c, p, fmtDelay(n), 10.5)
					} else if n.Tested {
						u.share(c, delayMatch{rid}, "delay:"+rid, func(c *ui.Context) ui.Element {
							return ui.Text(c, fmtDelay(n)).FontSize(11.5).FontWeight(600).FontFeatures("tnum").TextColor(delayColor(p, n.Delay, n.Tested)).NoWrap().Shrink(0).
								Transition(colorsMove)
						})
					}
				})
			})
		})
	}
}
