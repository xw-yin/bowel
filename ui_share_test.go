package main

// The pieces the board's views share (a group's name, its exit, the TUN
// entry) as they fly between views: seen from outside, frame by frame,
// where the tester finds their words. These stand for main's tests of
// the same names, which watched the copies through hooks MyGo 1.0's
// Match has no need of.

import (
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// sharedWords are the words of the fixture's shared pieces: the groups'
// names and exits, and the TUN entry.
func sharedWords(u *UI) []string {
	words := []string{"TUN"}
	for _, r := range u.snap.Peek().Routes {
		words = append(words, r.Name)
		if r.Node != "" {
			words = append(words, r.Node)
		}
	}
	return words
}

// wordsAt is where the tester finds each of words that shows.
func wordsAt(tt *ui.Tester, words []string) map[string]ui.Rect {
	m := map[string]ui.Rect{}
	for _, w := range words {
		if r, ok := tt.Find(w); ok && r.W > 0 {
			m[w] = r
		}
	}
	return m
}

func rectGap(a, b ui.Rect) float32 { return abs32(a.X-b.X) + abs32(a.Y-b.Y) }

// TestSharedPiecesKeepUp: the pieces shared between a cell's views go
// with the cell and get to their places on the views' own curve: 192 ms
// in, motion's curve has a few percent of the way left, and a piece
// chasing its place, or on a slower curve, has far more.
func TestSharedPiecesKeepUp(t *testing.T) {
	t.Run("control", func(t *testing.T) {
		sharedPiecesKeepUp(t, []string{">groups", "groups>", "groups>apps", ">apps", ">map", "map>", "map>traffic", ">traffic", ">takeover", "takeover>", ">mode", "mode>"})
	})
	t.Run("tablet", func(t *testing.T) {
		onTablet(t)
		sharedPiecesKeepUp(t, []string{">routes", "routes>", "routes>apps", "hero>speed", ">apps", ">map", "map>", ">takeover"})
	})
}

func sharedPiecesKeepUp(t *testing.T, moves []string) {
	left192 := 1 - motion.Ease(float32(192*time.Millisecond)/float32(motion.Duration))
	for _, move := range moves {
		from, to, _ := strings.Cut(move, ">")
		u := fixtureUI()
		tt := ui.NewTester(u.view, 1060, 760)
		u.home.x.Set(from)
		tt.Frame()
		tt.Advance(2 * time.Second)
		words := sharedWords(u)
		for _, a := range u.tick.Peek().Apps {
			words = append(words, a.App)
		}

		u.home.x.Set(to)
		tt.Frame()
		var seen []map[string]ui.Rect // every 16 ms from the move
		for at := time.Duration(0); at <= 600*time.Millisecond; at += 16 * time.Millisecond {
			seen = append(seen, wordsAt(tt, words))
			tt.Advance(16 * time.Millisecond)
		}
		tt.Advance(2 * time.Second)
		end := wordsAt(tt, words)

		moved := 0
		for w, there := range end {
			var start float32
			for _, f := range seen {
				if r, ok := f[w]; ok {
					start = max(start, rectGap(r, there))
				}
			}
			if start < 8 {
				continue
			}
			moved++
			for i, f := range seen {
				r, ok := f[w]
				if !ok {
					continue
				}
				at := time.Duration(i) * 16 * time.Millisecond
				if at == 192*time.Millisecond && rectGap(r, there) > (left192+.1)*start {
					t.Errorf("%s: %s has %.0f of its %.0f DIPs left at 192 ms; the curve has %.0f%% left", move, w, rectGap(r, there), start, left192*100)
				}
				if at >= 512*time.Millisecond && rectGap(r, there) > 1 {
					t.Errorf("%s: %s is %.1f DIPs off its place at %v", move, w, rectGap(r, there), at)
				}
			}
		}
		if moved == 0 {
			t.Errorf("%s: no shared piece moved", move)
		}
		noUntracked(t, tt)
		tt.Close()
	}
}

// TestSharedPiecesMonkey: the board's cells opened and shut at random, as
// fast as a user can click, some before the last move has landed: no
// piece leaps across the window in one frame where the frames round it
// barely move, and once still, every word is where a board that went
// straight there shows it, none lost or left on the way.
func TestSharedPiecesMonkey(t *testing.T) {
	t.Run("control", func(t *testing.T) { sharedPiecesMonkey(t, append([]string{""}, controlCells[1:]...)) })
	t.Run("tablet", func(t *testing.T) {
		onTablet(t)
		sharedPiecesMonkey(t, []string{"", "hero", "takeover", "routes", "map", "apps", "traffic"})
	})
}

func sharedPiecesMonkey(t *testing.T, xs []string) {
	for seed := int64(1); seed <= 6; seed++ {
		rng := rand.New(rand.NewSource(seed))
		u := fixtureUI()
		tt := ui.NewTester(u.view, 1060, 760)
		tt.Frame()
		tt.Advance(2 * time.Second)
		words := sharedWords(u)
		trail := map[string][]ui.Rect{} // each word's place, frame by frame
		frames := 0
		note := func() {
			at := wordsAt(tt, words)
			count := map[string]int{}
			for _, s := range tt.Texts() {
				count[s]++
			}
			for _, w := range words {
				r, ok := at[w]
				if !ok || count[w] != 1 {
					// Gone from the window, or shown twice (a copy on its
					// way out, the map's legend) so that the tester's
					// first match may be either: a new trail after it.
					trail[w] = append(trail[w], ui.Rect{W: -1})
					continue
				}
				trail[w] = append(trail[w], r)
			}
			frames++
		}
		x := ""
		var path []string
		for spent := time.Duration(0); spent < 5*time.Second; {
			x = xs[rng.Intn(len(xs))]
			path = append(path, x)
			u.home.x.Set(x)
			tt.Frame()
			hold := time.Duration(1+rng.Intn(25)) * 16 * time.Millisecond
			for d := time.Duration(0); d < hold; d += 16 * time.Millisecond {
				note()
				tt.Advance(16 * time.Millisecond)
			}
			spent += hold
		}
		for w, rs := range trail {
			// A step is one piece's from a frame to the next: the tester
			// tells pieces only by their words, so a word that changes
			// size more than a flight scales it in a frame, or shows
			// outside the window, as a view sliding in from below, is
			// taken for another piece.
			in := func(r ui.Rect) bool { return r.X >= 0 && r.Y >= 0 && r.X+r.W <= 1060 && r.Y+r.H <= 760 }
			step := func(i int) float32 {
				if i <= 0 || i >= len(rs) || rs[i].W < 0 || rs[i-1].W < 0 || !in(rs[i]) || !in(rs[i-1]) {
					return -1
				}
				if abs32(rs[i].W-rs[i-1].W) > max(1, .1*rs[i-1].W) {
					return -1
				}
				return rectGap(rs[i], rs[i-1])
			}
			for i := 1; i < len(rs); i++ {
				s := step(i)
				if s <= 6 {
					continue
				}
				if prev, next := step(i-1), step(i+1); prev >= 0 && next >= 0 && s > 3*max(prev, next) {
					t.Errorf("seed %d (%q): %s leapt %.0f DIPs in frame %d, between steps of %.1f and %.1f", seed, path, w, s, i, prev, next)
				}
			}
		}

		tt.Advance(2 * time.Second)
		straight := fixtureUI()
		st := ui.NewTester(straight.view, 1060, 760)
		straight.home.x.Set(x)
		st.Frame()
		st.Advance(2 * time.Second)
		for _, s := range words {
			want, ok := st.Find(s)
			if !ok {
				if r, shown := tt.Find(s); shown {
					t.Errorf("seed %d (%q): %q left at %+v; straight to %q it doesn't show", seed, path, s, r, x)
				}
				continue
			}
			got, ok := tt.Find(s)
			if !ok {
				t.Errorf("seed %d (%q): %q is gone; straight to %q it shows at %+v", seed, path, s, x, want)
				continue
			}
			if rectGap(got, want)+abs32(got.W-want.W) > 1 {
				t.Errorf("seed %d (%q): %q still at %+v; straight to %q it is at %+v", seed, path, s, got, x, want)
			}
		}
		noUntracked(t, tt)
		st.Close()
		tt.Close()
	}
}

// TestSharedCopiesScrollWithView: scrolling the open takeover cell while
// its TUN entry is still landing takes the entry as far as the words
// round it, in the same frame, rather than leaving it to fly after the
// scroll.
func TestSharedCopiesScrollWithView(t *testing.T) {
	// Two boards open the cell alike; one is scrolled. Frame by frame,
	// TUN is as far from the words under it in the one as in the other:
	// the scroll moves it with them while it lands.
	var tts [2]*ui.Tester
	for i := range tts {
		u := fixtureUI()
		tts[i] = ui.NewTester(u.view, 1060, 520) // short enough for the cell to scroll
		tts[i].Frame()
		tts[i].Advance(2 * time.Second)
		u.home.x.Set("takeover")
		tts[i].Frame()
		tts[i].Advance(112 * time.Millisecond)
		defer tts[i].Close()
	}
	tt, still := tts[0], tts[1]
	find := func(tt *ui.Tester, s string) ui.Rect {
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %s: %q", s, tt.Texts())
		}
		return r
	}
	off := func(tt *ui.Tester) float32 { return find(tt, "TUN").Y - find(tt, "本地端口").Y }
	var most, landing float32
	// A notch a frame for four frames, then the scroll eases out.
	for i := 0; i < 12; i++ {
		was := off(still)
		if i < 4 {
			tt.Wheel(ui.Point{X: 300, Y: 400}, 0, 30, false, 0)
		} else {
			tt.Frame()
		}
		still.Frame()
		landing = max(landing, abs32(off(still)-was))
		most = max(most, find(still, "本地端口").Y-find(tt, "本地端口").Y)
		if a, b := off(tt), off(still); abs32(a-b) > .5 {
			t.Errorf("frame %d: TUN is %.1f from 本地端口 scrolled, %.1f not: it doesn't go with the scroll", i, a, b)
		}
	}
	if landing < .3 {
		t.Fatalf("TUN has landed already (%.2f a frame at most): nothing to test", landing)
	}
	if most < 40 {
		t.Fatalf("the cell scrolled %.1f only", most)
	}
}

// TestTurnedBackPiecesKeepUpWithViews: 路由组 opened and shut quickly,
// as a user clicking it and pressing Escape a few times in a row: the
// pieces turned back on their way get to their places on the curve of a
// move from rest, not trailing it.
func TestTurnedBackPiecesKeepUpWithViews(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Frame()
	tt.Advance(2 * time.Second)
	words := sharedWords(u)
	home := wordsAt(tt, words)
	// Open, shut, open, at a quick click's pace: each turned back 96 ms in.
	for _, x := range []string{"routes", "", "routes"} {
		u.home.x.Set(x)
		tt.Frame()
		for i := 0; i < 6; i++ {
			tt.Advance(16 * time.Millisecond)
		}
	}
	u.home.x.Set("")
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	worst := func() (float32, string) {
		var most float32
		var who string
		for w, r := range wordsAt(tt, words) {
			if there, ok := home[w]; ok && rectGap(r, there) > most {
				most, who = rectGap(r, there), w
			}
		}
		return most, who
	}
	from, _ := worst() // the way the furthest piece has to go, as it turns
	if from < 50 {
		t.Fatalf("the pieces barely turned: %.1f DIPs to go", from)
	}
	for at := 16; at < 216; at += 16 {
		tt.Advance(16 * time.Millisecond)
	}
	left := 1 - motion.Ease(float32(216*time.Millisecond)/float32(motion.Duration))
	if now, who := worst(); now > (left+.1)*from {
		t.Errorf("216 ms after turning back, %s has %.0f of %.0f DIPs to go; the curve has %.0f%% left", who, now, from, left*100)
	}
	tt.Advance(400 * time.Millisecond)
	if now, who := worst(); now > 1 {
		t.Errorf("616 ms after turning back, %s is %.1f DIPs off its place", who, now)
	}
}
