package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// board is a page of two regions side by side beside a navigation: the
// first holds rows with a button each, the second opens as it is clicked.
type board struct {
	order   []string
	opened  *Signal[bool]
	clicked string
	kept    string
	els     map[string]Element
}

func (b *board) view() {
	b.els = map[string]Element{}
	b.opened = NewSignal(false)
	order := NewSignal(strings.Join(b.order, ""))
	note := func(name string, el Element) Element {
		b.els[name] = el
		return el.OnClick(func() { b.clicked = name })
	}
	Current().SetSpatialFocus(true)
	Row().Children(func() {
		Column().Role(RoleTabList).FocusGroup(Vertical).FocusHome().Children(func() {
			note("tab", ButtonBase()).Role(RoleTab).Checked(true).Style(style.Width(50), style.Height(50))
			note("tab2", ButtonBase()).Role(RoleTab).Style(style.Width(50), style.Height(50))
		})
		b.els["L"] = Column().FocusRegion(FocusRegion{Flow: true}).Style(style.Width(200), style.Height(300), style.Padding(10)).Children(func() {
			For(func() []string { return strings.Split(order.Get(), "") }, func(s string) string { return s }, func(s string) {
				note(s, ButtonBase()).Style(style.Width(180), style.Height(40), style.Direction(style.Horizontal)).
					OnFocusMove(func() *FocusMove {
						was := order.Peek()
						return &FocusMove{
							Step: func(by int) bool {
								o := strings.Split(order.Peek(), "")
								i := slices.Index(o, s)
								if i+by < 0 || i+by >= len(o) {
									return false
								}
								o[i], o[i+by] = o[i+by], o[i]
								order.Set(strings.Join(o, ""))
								return true
							},
							End: func(keep bool) {
								if !keep {
									order.Set(was)
								}
								b.kept = order.Peek()
							},
						}
					}).Children(func() {
					Text("row " + s)
					note(s+"x", ButtonBase()).Style(style.Width(30), style.Height(20))
				})
			})
		})
		b.els["R"] = ButtonBase().FocusRegion(FocusRegion{Flow: true, Open: func() bool { return !b.opened.Peek() }}).
			Style(style.Width(200), style.Height(300), style.Direction(style.Vertical)).OnClick(func() { b.opened.Set(true) }).Children(func() {
			Show(b.opened.Get, func() { note("in", ButtonBase()).Style(style.Width(80), style.Height(40)) })
		})
	})
}

func (b *board) at(tt *Tester) string {
	for n, el := range b.els {
		if el.Valid() && el.node() == tt.e.focused {
			return n
		}
	}
	return ""
}

func newBoard(t *testing.T) (*board, *Tester) {
	b := &board{order: []string{"a", "b", "c"}}
	return b, NewTester(b.view, 500, 300)
}

func walk(t *testing.T, b *board, tt *Tester, steps ...any) {
	t.Helper()
	for i := 0; i < len(steps); i += 2 {
		tt.Key(0, steps[i].(Key))
		tt.Frame()
		if got := b.at(tt); got != steps[i+1] {
			t.Fatalf("step %d, key %v: the focus is on %q, want %q", i/2, steps[i], got, steps[i+1])
		}
	}
}

// TestFocusRegionLevels checks that the arrows go between regions, that OK
// goes into one and they stay in it, and that Back comes out to the
// region, the navigation and then leaves.
func TestFocusRegionLevels(t *testing.T) {
	b, tt := newBoard(t)
	if got := b.at(tt); got != "L" {
		t.Fatalf("the window opens with the focus on %q, want the page's first region", got)
	}
	walk(t, b, tt, KeyRight, "R", KeyLeft, "L", KeyEnter, "a", KeyDown, "b", KeyRight, "bx", KeyDown, "c", KeyDown, "c", KeyUp, "b",
		KeyEscape, "L", KeyEnter, "b", KeyEscape, "L", KeyEscape, "tab", KeyRight, "L", KeyLeft, "tab", KeyEnter, "L")
	tt.Key(0, KeyEscape)
	if tt.e.key(KeyEvent{Key: KeyEscape}) {
		t.Fatal("Back on the navigation was taken: the app never leaves")
	}
	// Android asks before it sends Back: it leaves the app on a no.
	if tt.e.spatial.takesBack() {
		t.Error("on the navigation the window says it takes Back")
	}
	walk(t, b, tt, KeyRight, "L")
	if !tt.e.spatial.takesBack() {
		t.Error("on a region the window leaves Back to the system")
	}
}

// TestFocusRegionOpens checks that OK clicks a region that opens and the
// focus goes into what it opened, and that Left flows back.
func TestFocusRegionOpens(t *testing.T) {
	b, tt := newBoard(t)
	walk(t, b, tt, KeyRight, "R", KeyEnter, "in", KeyLeft, "a", KeyRight, "ax", KeyRight, "in", KeyEscape, "R", KeyEscape, "tab")
}

// TestFocusMove checks that OK held picks a row up, the arrows move it, OK
// puts it down and Back returns it; that OK pressed shortly clicks it.
func TestFocusMove(t *testing.T) {
	b, tt := newBoard(t)
	walk(t, b, tt, KeyEnter, "a", KeyEnter, "a")
	if b.clicked != "a" {
		t.Fatalf("OK clicked %q, want a", b.clicked)
	}
	b.clicked = ""
	lift := func() {
		tt.KeyPress(0, KeyEnter)
		tt.Advance(500 * time.Millisecond)
		tt.KeyRepeat(0, KeyEnter)
		tt.KeyRelease(0, KeyEnter)
	}
	lift()
	walk(t, b, tt, KeyDown, "a", KeyDown, "a", KeyDown, "a", KeyEnter, "a")
	if b.kept != "bca" || b.clicked != "" {
		t.Fatalf("put down at %q with %q clicked, want bca and none", b.kept, b.clicked)
	}
	lift()
	walk(t, b, tt, KeyUp, "a", KeyEscape, "a")
	if b.kept != "bca" {
		t.Fatalf("returned to %q, want bca", b.kept)
	}
	walk(t, b, tt, KeyUp, "c")
}

// TestFocusPlate checks that what has the focus paints turned over, and as
// before once the focus goes on.
func TestFocusPlate(t *testing.T) {
	th := *DarkTheme()
	th.Spatial = SpatialLook{Plate: style.RGB(250, 250, 250), PlateText: style.RGB(10, 10, 10), Page: style.RGB(20, 20, 20), Ink: style.RGB(240, 240, 240), Around: .4, Inside: .5}
	tt := NewTester(func() {
		Current().SetTheme(&th)
		Current().SetSpatialFocus(true)
		Column().Style(style.Background(style.RGB(20, 20, 20)), style.Width(200), style.Height(100)).Children(func() {
			for _, n := range []string{"one", "two"} {
				ButtonBase().Style(style.Width(200), style.Height(40)).OnClick(func() {}).Children(func() {
					Text(n).Style(style.TextColor(style.RGB(240, 240, 240)))
				})
			}
		})
	}, 200, 100)
	lit := func(y int) bool { c := tt.Image().RGBAAt(150, y); return c.R > 200 }
	for i, want := range [][2]bool{{true, false}, {false, true}, {true, false}} {
		if got := [2]bool{lit(20), lit(60)}; got != want {
			t.Fatalf("after %d moves the rows are lit %v, want %v", i, got, want)
		}
		if i == 0 {
			tt.Key(0, KeyDown)
		} else {
			tt.Key(0, KeyUp)
		}
	}
}

// TestFocusAsIs: a picture on the plate keeps its colors, what is before
// and after it turns over.
func TestFocusAsIs(t *testing.T) {
	th := *DarkTheme()
	th.Spatial = SpatialLook{Plate: style.RGB(250, 250, 250), PlateText: style.RGB(10, 10, 10), Page: style.RGB(20, 20, 20), Ink: style.RGB(240, 240, 240)}
	part := func() Element {
		return Box().Style(style.Width(60), style.Height(20), style.Background(style.RGB(240, 240, 240)))
	}
	tt := NewTester(func() {
		Current().SetTheme(&th)
		Current().SetSpatialFocus(true)
		ButtonBase().Style(style.Width(200), style.Height(80), style.Direction(style.Vertical)).OnClick(func() {}).Children(func() {
			part()
			part().FocusAsIs()
			part()
		})
	}, 200, 100)
	for i, dark := range []bool{true, false, true} {
		if c := tt.Image().RGBAAt(100, 20+20*i); (c.R < 60) != dark {
			t.Errorf("part %d is %v, want dark %v", i, c, dark)
		}
	}
}

// TestFocusRegionReads: words under a head with the only button scroll by
// the arrows, the focus staying, until a button comes into view.
func TestFocusRegionReads(t *testing.T) {
	tt := NewTester(func() {
		Current().SetSpatialFocus(true)
		Column().FocusRegion(FocusRegion{Direct: true}).Style(style.Height(200), style.Width(200)).Children(func() {
			Button("head")
			ScrollView().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
				Box().Style(style.Height(500), style.NoShrink(true))
				Button("end")
			})
		})
	}, 200, 200)
	tt.Focus("head")
	for i := 0; i < 12 && tt.Focused("head"); i++ {
		tt.Key(0, KeyDown)
		tt.Advance(400 * time.Millisecond)
	}
	if !tt.Focused("end") {
		t.Fatal("Down never read on to the button at the end")
	}
}

// TestFocusAsIsWithoutPlate: a swatch that has the focus itself paints as
// it is where the theme has no plate, and turns nothing else over.
func TestFocusAsIsWithoutPlate(t *testing.T) {
	tt := NewTester(func() {
		Current().SetSpatialFocus(true)
		Column().Children(func() {
			Box().Style(style.Width(100), style.Height(40), style.Background(style.RGB(240, 240, 240)))
			ButtonBase().FocusAsIs().Style(style.Width(100), style.Height(40), style.Background(style.RGB(200, 30, 30))).OnClick(func() {})
		})
	}, 200, 100)
	tt.Key(0, KeyDown)
	im := tt.Image()
	if c := im.RGBAAt(50, 20); c.R != 240 || c.G != 240 {
		t.Errorf("what is before the swatch is %v", c)
	}
	if c := im.RGBAAt(50, 60); c.R != 200 || c.G != 30 {
		t.Errorf("the swatch is %v", c)
	}
}
