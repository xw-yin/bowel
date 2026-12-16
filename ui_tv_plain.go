package main

import "github.com/oboo/moho/internal/skinpack"

// A TV draws plainly: what it shows, and of what decorates it only what
// costs nothing more frame after frame. Its GPU (a Mali-G52 in the OnePlus
// TV) shades a 1080p frame in tens of milliseconds; a skin's texture drawn
// anew in every frame costs more than the rest of the frame, while the
// map's pulse around you redraws the window whole twenty times a second at
// rest. So on a TV a skin lays only its static layers over the window,
// baked into a bitmap once (skin_bake.go) and laid as one image after,
// those of many paths too (baked a few times over, till all have drawn);
// what twinkles, plays or falls (snow) isn't drawn, and the map holds still: the pulse and the comets
// drawn where they stand at rest, asking for no frames. Desktops and
// phones draw as before: each asks tvPlain first.

// tvStillLayers are those of layers a window lays: on a TV, its static
// ones only; elsewhere all of them.
func tvStillLayers(layers []*skinpack.Layer) []*skinpack.Layer {
	if !tvPlain() {
		return layers
	}
	var out []*skinpack.Layer
	for _, l := range layers {
		if l.Motion == "" || l.Motion == "static" {
			out = append(out, l)
		}
	}
	return out
}

// tvPlain reports whether the window draws plainly, as a TV does.
func tvPlain() bool { return tvNative() }

// tvNoMap reports whether the map's land, routes and places go undrawn,
// as on a TV: across a room the map says little that the groups and the
// numbers over it do not, and it is the most a TV's GPU draws. Its pane
// stays, with the speed, the stats and the traffic over it.
func tvNoMap() bool { return tvNative() }
