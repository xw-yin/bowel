package scene

import (
	"image"
	"slices"
	"testing"
)

func TestAtlasZones(t *testing.T) {
	a := NewAtlas(1, 128, 128)
	lx, ly, ok := a.Alloc(10, 10)
	if !ok || lx != 0 || ly != 0 {
		t.Fatalf("lasting at %d,%d %v", lx, ly, ok)
	}
	tx, ty, ok := a.AllocTransient(10, 10)
	if !ok || tx != 0 || ty != 128-12 { // shelves round up to 4 rows
		t.Fatalf("transient at %d,%d %v", tx, ty, ok)
	}
	// The zones share the rows between them and never overlap.
	var lasting, transient []image.Rectangle
	for {
		x, y, ok := a.Alloc(20, 20)
		if !ok {
			break
		}
		lasting = append(lasting, image.Rect(x, y, x+21, y+21))
		x, y, ok = a.AllocTransient(20, 20)
		if !ok {
			break
		}
		transient = append(transient, image.Rect(x, y, x+21, y+21))
	}
	if len(lasting) == 0 || len(transient) == 0 {
		t.Fatalf("%d lasting, %d transient", len(lasting), len(transient))
	}
	for _, l := range lasting {
		for _, r := range transient {
			if l.Overlaps(r) {
				t.Fatalf("%v overlaps %v", l, r)
			}
		}
	}
	a.ResetTransient()
	if x, y, ok := a.AllocTransient(10, 10); !ok || x != tx || y != ty {
		t.Errorf("after ResetTransient at %d,%d %v, want %d,%d", x, y, ok, tx, ty)
	}
}

func TestAtlasPutClearsPadding(t *testing.T) {
	a := NewAtlas(1, 16, 16)
	x, y, _ := a.AllocTransient(3, 3)
	a.Put(x, y, 3, 3, []byte{9, 9, 9, 9, 9, 9, 9, 9, 9}, 3)
	a.ResetTransient()
	x, y, _ = a.AllocTransient(2, 2)
	a.Put(x, y, 2, 2, []byte{1, 1, 1, 1}, 2)
	for j := range 3 {
		for i := range 3 {
			want := byte(0)
			if i < 2 && j < 2 {
				want = 1
			}
			if got := a.Pix[(y+j)*a.W+x+i]; got != want {
				t.Errorf("pixel %d,%d is %d, want %d", i, j, got, want)
			}
		}
	}
	rects, full := a.Changes(a.Generation(), a.Version()-1)
	if full || len(rects) != 1 || rects[0] != image.Rect(x, y, x+3, y+3) {
		t.Errorf("changes %v %v", rects, full)
	}
}

func TestAtlasRepackAndGrow(t *testing.T) {
	a := NewAtlas(1, 32, 32)
	var rects []image.Rectangle
	for i := range 6 {
		w, h := 4+i, 6-i/2
		x, y, ok := a.Alloc(w, h)
		if !ok {
			t.Fatal("full")
		}
		pix := make([]byte, w*h)
		for k := range pix {
			pix[k] = byte(10*i + k%7)
		}
		a.Put(x, y, w, h, pix, w)
		rects = append(rects, image.Rect(x, y, x+w, y+h))
	}
	kept := []image.Rectangle{rects[1], rects[4], rects[5]}
	want := make([][]byte, len(kept))
	for i, r := range kept {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			want[i] = append(want[i], a.Pix[y*a.W+r.Min.X:y*a.W+r.Max.X]...)
		}
	}
	check := func(what string, pos []image.Point) {
		t.Helper()
		for i, r := range kept {
			var got []byte
			for y := pos[i].Y; y < pos[i].Y+r.Dy(); y++ {
				got = append(got, a.Pix[y*a.W+pos[i].X:y*a.W+pos[i].X+r.Dx()]...)
			}
			if string(got) != string(want[i]) {
				t.Errorf("%s: rectangle %d holds %v, want %v", what, i, got, want[i])
			}
		}
	}
	gen := a.Generation()
	pos, ok := a.Repack(kept)
	if !ok || a.Generation() == gen {
		t.Fatalf("Repack: %v, generation %d", ok, a.Generation())
	}
	check("repacked", pos)
	if _, ok := a.Repack([]image.Rectangle{image.Rect(0, 0, 40, 4)}); ok {
		t.Error("Repack placed a rectangle wider than the atlas")
	}
	check("after a failed repack", pos)
	if !a.Grow() || a.W != 64 || a.H != 64 {
		t.Fatalf("Grow: %dx%d", a.W, a.H)
	}
	check("grown", pos)
	if _, _, ok := a.Alloc(40, 40); !ok {
		t.Error("no room after growing")
	}
}

func TestAtlasTallNarrowStripsShareShelf(t *testing.T) {
	a := NewAtlas(1, 1024, 1024)
	strips := [][2]int{
		{9, 511}, {9, 352}, {9, 257}, {5, 221}, {9, 147},
		{12, 480}, {12, 310}, {12, 190}, {8, 410}, {8, 275},
	}
	for i, s := range strips {
		if _, _, ok := a.Alloc(s[0], s[1]); !ok {
			t.Fatalf("strip %d (%dx%d) failed to pack into 1024x1024 atlas", i, s[0], s[1])
		}
	}
	// Plenty of vertical room remains for transient shelves too.
	for i, s := range strips {
		if _, _, ok := a.AllocTransient(s[0], s[1]); !ok {
			t.Fatalf("transient strip %d (%dx%d) failed to pack alongside lasting strips", i, s[0], s[1])
		}
	}
}

// TestAtlasChangesAreWhatChanged tells a renderer the bitmaps a frame put,
// joined where they lie near each other, not the rows between them: a
// page showing for the first time puts its glyphs on several lasting
// shelves at the top and its masks on the transient ones at the bottom,
// and the one rectangle around them all is most of the atlas.
func TestAtlasChangesAreWhatChanged(t *testing.T) {
	a := NewAtlas(1, 2048, 2048)
	var put []image.Rectangle
	add := func(x, y, w, h int, ok bool) {
		if !ok {
			t.Fatalf("no room for bitmap %d", len(put))
		}
		a.Put(x, y, w, h, make([]byte, w*h), w)
		put = append(put, image.Rect(x, y, x+w, y+h))
	}
	// An earlier frame's bitmap: the first shelf goes on far from the
	// left, where the others start.
	x, y, ok := a.Alloc(600, 8)
	add(x, y, 600, 8, ok)
	since := a.Version()
	put = put[:0]
	for i := range 40 {
		// Four heights, each on a shelf of its own, a bitmap on each in
		// turn.
		h := 8 + i%4*8
		x, y, ok := a.Alloc(12, h)
		add(x, y, 12, h, ok)
	}
	for range 10 {
		// As far from the left as those at the top.
		x, y, ok := a.AllocTransient(12, 12)
		add(x, y, 12, 12, ok)
	}
	rects, full := a.Changes(a.Generation(), since)
	if full {
		t.Fatal("everything changed")
	}
	var all image.Rectangle
	for _, p := range put {
		all = all.Union(p)
		in := false
		for _, r := range rects {
			in = in || p.In(r)
		}
		if !in {
			t.Errorf("the bitmap put at %v is in none of the changes %v", p, rects)
		}
	}
	told := 0
	for _, r := range rects {
		told += r.Dx() * r.Dy()
	}
	// Those at the top go as one, those at the bottom as another.
	if len(rects) != 2 || told > all.Dx()*all.Dy()/10 {
		t.Errorf("%d pixels to upload in %d rectangles for bitmaps at the top and at the bottom, %d around them all: %v", told, len(rects), all.Dx()*all.Dy(), rects)
	}
}

// TestAtlasChangesJoinWithinSlack pins how far apart two changes are
// joined: while joining takes no more than joinSlack pixels along beyond
// theirs, each time one joins, and none for a place put again.
func TestAtlasChangesJoinWithinSlack(t *testing.T) {
	// Squares of 16, as far apart as the slack lets them join.
	const side = 16
	const far = joinSlack/side + side
	at := func(xs ...int) []image.Rectangle {
		var rects []image.Rectangle
		for _, x := range xs {
			rects = append(rects, image.Rect(x, 0, x+side, side))
		}
		return rects
	}
	span := func(x0, x1 int) image.Rectangle { return image.Rect(x0, 0, x1+side, side) }
	for _, c := range []struct {
		name string
		xs   []int
		want []image.Rectangle
	}{
		{"the slack apart", []int{0, far}, []image.Rectangle{span(0, far)}},
		{"a pixel more", []int{0, far + 1}, at(0, far+1)},
		{"a third as far", []int{0, far, 2 * far}, []image.Rectangle{span(0, 2*far)}},
		{"a third a pixel more", []int{0, far, 2*far + 1}, []image.Rectangle{span(0, far), span(2*far+1, 2*far+1)}},
		{"past a gap", []int{0, far, 3 * far, 4 * far}, []image.Rectangle{span(0, far), span(3*far, 4*far)}},
		{"out of order", []int{far + 1, 0}, at(0, far+1)},
		{"put again", []int{0, 0, 0, 0, far + 1}, at(0, far+1)},
		{"put again, then near", []int{0, 0, 0, 0, far}, []image.Rectangle{span(0, far)}},
	} {
		if got := joinNear(at(c.xs...), 4); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v joined into %v, want %v", c.name, at(c.xs...), got, c.want)
		}
	}
	// Whatever the order they were put in, those that start at the same
	// place too, wider or taller than each other, and those that end at
	// the same.
	for _, c := range [][3]image.Rectangle{
		{image.Rect(0, 0, 4000, 10), image.Rect(0, 0, 10, 4000), image.Rect(20, 1, 4000, 12)},
		{image.Rect(0, 0, 10, 5), image.Rect(100, 30, 110, 40), image.Rect(100, 30, 4090, 40)},
		{image.Rect(0, 0, 5, 10), image.Rect(100, 30, 110, 40), image.Rect(100, 30, 110, 4000)},
		{image.Rect(3995, 0, 4000, 5), image.Rect(3990, 30, 4000, 40), image.Rect(100, 30, 4000, 40)},
	} {
		one := joinNear(slices.Clone(c[:]), 4)
		for _, o := range [][3]int{{0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
			in := []image.Rectangle{c[o[0]], c[o[1]], c[o[2]]}
			if other := joinNear(slices.Clone(in), 4); !slices.Equal(one, other) {
				t.Errorf("put in another order, %v joined into %v, want %v", in, other, one)
			}
		}
	}
	// To the pixel: a strip and a dot at the corners of a rectangle of
	// the slack and a row more take the slack along, and a strip a pixel
	// shorter a pixel more than it.
	const rows = joinSlack / 256
	dot := image.Rect(256, rows-1, 257, rows)
	for _, c := range []struct {
		strip image.Rectangle
		joins bool
	}{{image.Rect(0, 0, rows-1, 1), true}, {image.Rect(0, 0, rows-2, 1), false}} {
		want := []image.Rectangle{c.strip, dot}
		if c.joins {
			want = []image.Rectangle{c.strip.Union(dot)}
		}
		if got := joinNear([]image.Rectangle{c.strip, dot}, 4); !slices.Equal(got, want) {
			t.Errorf("%v and %v joined into %v, want %v", c.strip, dot, got, want)
		}
	}
}

// TestAtlasChangesAreWholeWhereApartSavesLittle uploads the one rectangle
// around what changed, as before, where uploading it apart would not
// save joinWorth bytes for each upload more: that many cost no less than
// an upload does.
func TestAtlasChangesAreWholeWhereApartSavesLittle(t *testing.T) {
	// Bitmaps at the left and the right of the atlas in turn, a row
	// each: none near the one before it, all in a few rows.
	var zigzag []image.Rectangle
	for i := range 10 {
		zigzag = append(zigzag, image.Rect(i%2*4080, i*9, i%2*4080+16, i*9+9))
	}
	whole := []image.Rectangle{image.Rect(0, 0, 4096, 90)}
	for _, bpp := range []int{1, 4} {
		if got := joinNear(slices.Clone(zigzag), bpp); !slices.Equal(got, whole) {
			t.Errorf("%d bytes a pixel: 10 bitmaps in 90 rows joined into %v, want %v", bpp, got, whole)
		}
	}
	// Far from each other, they are uploaded apart.
	far := []image.Rectangle{image.Rect(0, 0, 16, 16), image.Rect(3000, 3000, 3016, 3016)}
	if got := joinNear(slices.Clone(far), 1); !slices.Equal(got, far) {
		t.Errorf("%v joined into %v, want them apart", far, got)
	}
	// To the byte: a strip and a dot at the corners of a rectangle of
	// joinWorth pixels and those two are whole in an atlas of masks, a
	// byte a pixel; a strip a pixel shorter is apart, and so are both in
	// an atlas of colors, four bytes a pixel.
	const w, h = 513, joinWorth / 512
	var strip image.Rectangle
	dot := image.Rect(w-1, h-1, w, h)
	for _, c := range []struct {
		bpp   int
		strip image.Rectangle
		whole bool
	}{{1, image.Rect(0, 0, 511, 1), true}, {1, image.Rect(0, 0, 510, 1), false}, {4, image.Rect(0, 0, 511, 1), false}} {
		want := []image.Rectangle{c.strip, dot}
		if c.whole {
			want = []image.Rectangle{c.strip.Union(dot)}
		}
		if got := joinNear([]image.Rectangle{c.strip, dot}, c.bpp); !slices.Equal(got, want) {
			t.Errorf("%d bytes a pixel: %v and %v joined into %v, want %v", c.bpp, c.strip, dot, got, want)
		}
	}
	// Through the atlas, by the bytes of its pixels: a strip and a dot
	// 400 pixels apart each way, put 20 times each, are whole in one of
	// masks and apart in one of colors.
	strip, dot = image.Rect(0, 0, 301, 2), image.Rect(398, 398, 400, 400)
	for _, bpp := range []int{1, 4} {
		a := NewAtlas(bpp, 1024, 1024)
		a.Put(1000, 1000, 1, 1, make([]byte, bpp), bpp)
		since := a.Version()
		for range 20 {
			a.Put(0, 0, 300, 1, make([]byte, 300*bpp), 300*bpp)
			a.Put(398, 398, 1, 1, make([]byte, bpp), bpp)
		}
		want := []image.Rectangle{strip, dot}
		if bpp == 1 {
			want = []image.Rectangle{strip.Union(dot)}
		}
		if got, full := a.Changes(a.Generation(), since); full || !slices.Equal(got, want) {
			t.Errorf("%d bytes a pixel: 40 changes are %v (all of it: %v), want %v", bpp, got, full, want)
		}
	}
}

// TestAtlasChangesAreAtMost32 uploads no more rectangles apart than a
// frame of few changes does, 32: more than that are joined where they
// lie near each other, and into the one rectangle around them all when
// that still leaves more.
func TestAtlasChangesAreAtMost32(t *testing.T) {
	// changes puts far bitmaps too far apart to join, then near ones
	// beside the last, and returns what changed and the rectangle around
	// it all.
	changes := func(far, near int) (rects []image.Rectangle, all image.Rectangle) {
		a := NewAtlas(1, 4096, 4096)
		a.Put(4000, 4000, 1, 1, []byte{0}, 1)
		since := a.Version()
		put := func(x, y int) {
			a.Put(x, y, 10, 10, make([]byte, 100), 10)
			all = all.Union(image.Rect(x, y, x+11, y+11))
		}
		for i := range far {
			put(i%2*3000, i*100)
		}
		for i := range near {
			put((far-1)%2*3000+20+i*20, (far-1)*100)
		}
		rects, full := a.Changes(a.Generation(), since)
		if full {
			t.Fatal("everything changed")
		}
		return rects, all
	}
	for _, c := range []struct{ far, near, want int }{
		// As put, the two side by side apart too.
		{32, 0, 32}, {31, 1, 32},
		// Joined: those side by side go as one.
		{32, 1, 32}, {31, 2, 31},
		// Too many still: the one around them all.
		{33, 0, 1}, {33, 1, 1},
	} {
		rects, all := changes(c.far, c.near)
		if len(rects) != c.want || c.want == 1 && rects[0] != all {
			t.Errorf("%d changes far apart and %d beside the last: %d rectangles, want %d (%v around them all): %v", c.far, c.near, len(rects), c.want, all, rects)
		}
	}
}

// TestAtlasFewChangesStayApart keeps the changes of a frame that put a
// few bitmaps as they were put: joining saves nothing there, and would
// upload the pixels between them.
func TestAtlasFewChangesStayApart(t *testing.T) {
	a := NewAtlas(1, 256, 256)
	since := a.Version()
	var put []image.Rectangle
	for range 3 {
		x, y, ok := a.Alloc(10, 10)
		if !ok {
			t.Fatal("no room")
		}
		a.Put(x, y, 10, 10, make([]byte, 100), 10)
		// With the pixel of padding to its right and below it.
		put = append(put, image.Rect(x, y, x+11, y+11))
	}
	if rects, full := a.Changes(a.Generation(), since); full || !slices.Equal(rects, put) {
		t.Errorf("changes are %v (everything: %v), want %v", rects, full, put)
	}
}
