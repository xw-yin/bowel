package ui

import (
	"errors"
	"os"
	"strings"

	"github.com/egoist/mygo/internal/gpu/gl"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
)

// newGPURenderer returns an OpenGL ES renderer drawing into the surface's
// ANativeWindow, with an EGL context of its own.
func newGPURenderer(n platform.SurfaceNative) (gpuRenderer, error) {
	if n.Window == 0 {
		return nil, nil
	}
	w, err := gl.NewWindow(n.Window)
	if err != nil {
		return nil, err
	}
	r, err := gl.New()
	if err != nil {
		w.Release()
		return nil, err
	}
	// A frame that changes nothing, as after Window.Invalidate, draws
	// nothing and is not swapped: the surface keeps showing the last
	// one, and the GPU, which the views' frames share, stays free (#2339).
	// Where the surface tells how old its buffers are, one that changes
	// little draws only that: a focus moving across a TV redraws the two
	// places it left and reached, not the screen.
	r.Unchanged, r.Background = true, w.Background
	if w.Ages && partialOn(gl.RendererName()) {
		r.Partial, r.BufferAge, r.Redraws = true, w.BufferAge, w.Redraws
	}
	return &windowRenderer{Renderer: r, w: w}, nil
}

// partialOn reports whether frames draw in part on the GPU of that name:
// on PowerVR's, which TVs have, and the Adreno 800s, where it was found to
// hold (an Adreno 825 spends a fifth less of its CPU on a page that moves
// in places). Some phones' Adreno and Mali showed old pages for a frame
// when buffers were taken to hold what they said, so the others draw whole
// until they are tried.
// MYGO_PARTIAL=1 and 0 turn it on and off anywhere.
func partialOn(gpu string) bool {
	switch os.Getenv("MYGO_PARTIAL") {
	case "1":
		return true
	case "0":
		return false
	}
	return strings.Contains(gpu, "PowerVR") || strings.Contains(gpu, "Adreno (TM) 8")
}

// windowRenderer draws a frame and shows it. One the same as the last draws
// nothing and is not swapped (gl.Renderer.Drew); the first frame on a new
// EGL surface, after a resize or the background, draws whole (Invalidate).
// It outlives the SurfaceView's surface (renewableRenderer): as the app
// goes to the background and comes back, the EGL context and the renderer's
// programs, atlases and textures stay, and only the EGL surface is made
// anew, in milliseconds rather than the second making them again took,
// past the second Android waits for the window's first draw (#2055).
type windowRenderer struct {
	*gl.Renderer
	w *gl.Window
}

func (r *windowRenderer) Render(s *scene.Scene) error {
	r.w.MakeCurrent()
	r.Profile(s)
	if err := r.Renderer.Render(s); err != nil {
		return err
	}
	if !r.Drew() {
		return nil
	}
	if err := r.w.Swap(r.Changed(), s.Height); err != nil {
		r.Invalidate()
		return err
	}
	return nil
}

func (r *windowRenderer) Release() {
	r.w.MakeCurrent()
	r.Renderer.Release()
	r.w.Release()
}

var _ renewableRenderer = (*windowRenderer)(nil)

func (r *windowRenderer) Detach() { r.w.Detach() }

func (r *windowRenderer) Attach(n platform.SurfaceNative) error {
	if n.Window == 0 {
		return errors.New("ui: no window to draw into")
	}
	err := r.w.Attach(n.Window)
	r.Invalidate()
	return err
}
