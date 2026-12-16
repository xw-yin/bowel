package text

import (
	"encoding/binary"
	"hash/fnv"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// keptGlyphs keeps the glyphs a host drew from one run of the app to the
// next, in its cache directory, which the system empties as it needs: on a
// TV Android takes most of a millisecond to draw one, and a page shown for
// the first time has a hundred or two, so that its first frame would come a
// tenth of a second late at every start. The widths of the words, for which
// the host is asked as often, are kept with them (pens).
type keptGlyphs struct {
	// path is the file, and sign tells the fonts it was drawn with: one
	// drawn with others, as after the system's font changed, is not read.
	path func() string
	sign func() uint64

	once   sync.Once // open
	mu     sync.Mutex
	glyphs map[[16]byte]*keptGlyph
	bytes  int
	seal   uint64
	fresh  bool          // some are not in the file
	wait   time.Duration // before the next save
}

type keptGlyph struct {
	bitmap
	used bool // in this run
}

const (
	keptMagic = "mygo glyphs 1\n\x00\x00"
	// keptMost is how much the file holds: the glyphs of an app's pages at
	// their sizes are a few hundred kilobytes to two megabytes.
	keptMost = 4 << 20
	// keptLargest is the largest bitmap kept: an emoji as large as a
	// screen's is not worth the room of a page's text.
	keptLargest = 64 << 10
	keptHead    = 16 + 4*2 + 1 // a glyph's key, its box and whether it is colored
	keptWait    = 5 * time.Second
)

// keptKey names a glyph by what the host draws it from.
func keptKey(parts ...[]byte) (k [16]byte) {
	h := fnv.New128a()
	var n [4]byte
	for _, p := range parts {
		binary.LittleEndian.PutUint32(n[:], uint32(len(p)))
		h.Write(n[:])
		h.Write(p)
	}
	h.Sum(k[:0])
	return k
}

// glyph returns the glyph of key, which draw draws unless it is kept.
func (c *keptGlyphs) glyph(key [16]byte, draw func() bitmap) bitmap {
	c.ready()
	c.mu.Lock()
	if g := c.glyphs[key]; g != nil {
		g.used = true
		c.mu.Unlock()
		return g.bitmap
	}
	c.mu.Unlock()
	b := draw()
	if b.subpixel || len(b.pix) > keptLargest || b.w > 1<<14 || b.h > 1<<14 {
		return b
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.glyphs[key] == nil {
		c.glyphs[key] = &keptGlyph{b, true}
		c.bytes += keptHead + len(b.pix)
		if !c.fresh {
			// Not at once: the page's others come with it, and the app's
			// start is busy. Later ones wait longer, as each save writes
			// them all.
			c.fresh = true
			time.AfterFunc(c.wait, c.save)
			c.wait = min(2*c.wait, 5*time.Minute)
		}
	}
	return b
}

// keptWords is how many words' widths are kept, with the glyphs.
const keptWords = 8192

// pens returns where the clusters of a word end (clusterHost.pens), which
// measure tells unless it is kept. A word with digits, as a rate that
// changes each second, is not kept: there is no end to them.
func (c *keptGlyphs) pens(key [16]byte, word []rune, measure func() []float32) []float32 {
	if slices.ContainsFunc(word, func(r rune) bool { return r >= '0' && r <= '9' }) {
		return measure()
	}
	c.ready()
	c.mu.Lock()
	full := len(c.glyphs) > keptWords
	c.mu.Unlock()
	if full {
		return measure()
	}
	// As a glyph a row high whose pixels are the numbers.
	b := c.glyph(key, func() bitmap {
		var pix []byte
		for _, x := range measure() {
			pix = binary.LittleEndian.AppendUint32(pix, math.Float32bits(x))
		}
		return bitmap{w: len(pix), h: 1, pix: pix}
	})
	if len(b.pix) == 0 {
		return nil
	}
	pens := make([]float32, len(b.pix)/4)
	for i := range pens {
		pens[i] = math.Float32frombits(binary.LittleEndian.Uint32(b.pix[4*i:]))
	}
	return pens
}

// ready opens the file, or waits until it is. An engine has it done as the
// app starts, on a thread of its own: by the first frame there is little of
// it left, of what takes a TV a tenth of a second.
func (c *keptGlyphs) ready() { c.once.Do(c.open) }

// open reads the file, if it was drawn with the fonts there are.
func (c *keptGlyphs) open() {
	c.glyphs, c.seal, c.wait = map[[16]byte]*keptGlyph{}, c.sign(), keptWait
	path := c.path()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) < len(keptMagic)+8 || string(data[:len(keptMagic)]) != keptMagic ||
		binary.LittleEndian.Uint64(data[len(keptMagic):]) != c.seal {
		return
	}
	data = data[len(keptMagic)+8:]
	// A few hundred bytes each: the map need not grow as it fills, nor each
	// glyph be allocated on its own.
	c.glyphs = make(map[[16]byte]*keptGlyph, len(data)/256)
	var some []keptGlyph
	for len(data) >= keptHead {
		at := func(i int) int { return int(int16(binary.LittleEndian.Uint16(data[16+2*i:]))) }
		if len(some) == cap(some) {
			some = make([]keptGlyph, 0, 256)
		}
		some = append(some, keptGlyph{bitmap: bitmap{left: at(0), top: at(1), w: at(2), h: at(3), color: data[24] != 0}})
		g := &some[len(some)-1]
		n := g.w * g.h
		if g.color {
			n *= 4
		}
		if g.w < 0 || g.h < 0 || len(data) < keptHead+n {
			return // cut short
		}
		g.pix = data[keptHead : keptHead+n : keptHead+n]
		c.glyphs[[16]byte(data)] = g
		c.bytes += keptHead + n
		data = data[keptHead+n:]
	}
}

// save writes the file, without those this run did not draw once there are
// more than it holds.
func (c *keptGlyphs) save() {
	c.mu.Lock()
	c.fresh = false
	path := c.path()
	if path == "" {
		c.mu.Unlock()
		return
	}
	if c.bytes > keptMost {
		for k, g := range c.glyphs {
			if !g.used {
				delete(c.glyphs, k)
				c.bytes -= keptHead + len(g.pix)
			}
		}
	}
	all := maps.Clone(c.glyphs)
	size := len(keptMagic) + 8 + min(c.bytes, keptMost)
	c.mu.Unlock() // what is drawn next need not wait for the rest
	out := make([]byte, 0, size)
	out = append(out, keptMagic...)
	out = binary.LittleEndian.AppendUint64(out, c.seal)
	for k, g := range all {
		if len(out)+keptHead+len(g.pix) > keptMost {
			continue
		}
		out = append(out, k[:]...)
		for _, v := range [4]int{g.left, g.top, g.w, g.h} {
			out = binary.LittleEndian.AppendUint16(out, uint16(int16(v)))
		}
		color := byte(0)
		if g.color {
			color = 1
		}
		out = append(append(out, color), g.pix...)
	}
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	// Whole or not at all: the app may end while it writes.
	tmp := path + ".tmp"
	if os.WriteFile(tmp, out, 0o600) == nil {
		_ = os.Rename(tmp, path)
	}
}
