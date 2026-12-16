package text

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestKeptGlyphs: what one run drew the next reads, an empty glyph and a
// colored one too, but not with other fonts nor from a file cut short.
func TestKeptGlyphs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache", "glyphs")
	seal := uint64(7)
	run := func() (*keptGlyphs, *int) {
		return &keptGlyphs{path: func() string { return path }, sign: func() uint64 { return seal }}, new(int)
	}
	want := map[string]bitmap{
		"a": {left: -2, top: -14, w: 3, h: 2, pix: []byte{1, 2, 3, 4, 5, 6}},
		" ": {},
		"☺": {left: 1, top: -3, w: 1, h: 2, pix: []byte{1, 2, 3, 4, 5, 6, 7, 8}, color: true},
	}
	check := func(c *keptGlyphs, drawn *int) {
		t.Helper()
		for text, b := range want {
			g := c.glyph(keptKey([]byte(text)), func() bitmap { *drawn++; return b })
			if g.left != b.left || g.top != b.top || g.w != b.w || g.h != b.h || g.color != b.color || !bytes.Equal(g.pix, b.pix) {
				t.Errorf("%q is %+v, want %+v", text, g, b)
			}
		}
	}
	c, drawn := run()
	check(c, drawn)
	check(c, drawn)
	if *drawn != len(want) {
		t.Fatalf("the first run drew %d, want %d", *drawn, len(want))
	}
	c.save()
	c, drawn = run()
	if check(c, drawn); *drawn != 0 {
		t.Errorf("the next run drew %d again", *drawn)
	}
	whole, _ := os.ReadFile(path)
	if err := os.WriteFile(path, whole[:len(whole)-1], 0o600); err != nil {
		t.Fatal(err)
	}
	c, drawn = run()
	if check(c, drawn); *drawn != 1 {
		t.Errorf("of a file cut short by one it drew %d", *drawn)
	}
	seal = 8
	c, drawn = run()
	if check(c, drawn); *drawn != len(want) {
		t.Errorf("with other fonts it drew %d, want all", *drawn)
	}
}

// TestKeptPens: a word's widths too, but not those of one with digits.
func TestKeptPens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "glyphs")
	for run, want := range []int{3, 2} { // what is measured: 12ms twice, and bowel once
		c := &keptGlyphs{path: func() string { return path }, sign: func() uint64 { return 1 }}
		n := 0
		for range 2 {
			for _, word := range []string{"bowel", "12ms"} {
				got := c.pens(keptKey([]byte(word)), []rune(word), func() []float32 { n++; return []float32{0, 7.25, 16.5} })
				if !slices.Equal(got, []float32{0, 7.25, 16.5}) {
					t.Errorf("run %d: %q is %v", run, word, got)
				}
			}
		}
		if n != want {
			t.Errorf("run %d measured %d, want %d", run, n, want)
		}
		c.save()
	}
}

// TestKeptGlyphsMost: the file holds no more than keptMost, and what this
// run draws before what it did not.
func TestKeptGlyphsMost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "glyphs")
	run := func(from, to int) (drawn int) {
		c := &keptGlyphs{path: func() string { return path }, sign: func() uint64 { return 1 }}
		for i := from; i < to; i++ {
			c.glyph(keptKey([]byte{byte(i), byte(i >> 8)}), func() bitmap { drawn++; return bitmap{w: 250, h: 250, pix: make([]byte, 250*250)} })
		}
		c.save()
		return drawn
	}
	run(0, 50)
	run(50, 100)
	if st, err := os.Stat(path); err != nil || st.Size() > keptMost {
		t.Fatalf("the file: %v, %v", st, err)
	}
	if n := run(50, 100); n != 0 {
		t.Errorf("%d of the last run's were let go", n)
	}
}
