package ui

// Android draws a glyph at a new size in 0.2 ms to 0.5 ms on a TV's CPU:
// its font at the size first, then the glyph. A card that opens has a few
// hundred glyphs change size, so at 8 steps an octave the first frames of
// the animation took 100 ms each. At 2, what moves is drawn at 71% of its
// glyphs' size at least, which shows no difference in motion, and half the
// time at the size it has at rest, which is drawn already.
func init() { glyphSteps, glyphBuckets = 2, true }
