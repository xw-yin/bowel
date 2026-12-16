//go:build (linux && !android && (amd64 || arm64)) || js || android

package gl

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
)

// skipBatch leaves batches out of drawBuilt, and noCores has the insides of
// layers and fills drawn with the shader of their edges, while profiling.
var (
	skipBatch func(i int) bool
	noCores   bool
)

// Profile logs what s costs the GPU, once the file MYGO_GPU_PROFILE names
// is there, which it takes away: s drawn whole
// into a texture, waited for, again and again, without one batch at a time.
// What leaving a batch out saves is its cost, also on a tile-based GPU,
// which draws nothing until the end and times no batch by itself. It takes
// seconds, the window standing still.
func (r *Renderer) Profile(s *scene.Scene) {
	profileFile := os.Getenv("MYGO_GPU_PROFILE") // the app's, set once it runs
	if profileFile == "" {
		return
	}
	if _, err := os.Stat(profileFile); err != nil || os.Remove(profileFile) != nil {
		return
	}
	var outer int32
	glGetIntegerv(glFramebufferBinding, &outer)
	var to target
	defer glBindFramebuffer(glFramebuffer, uint32(outer))
	defer to.release()
	built, err := r.buildScene(s, &r.b)
	if err != nil || to.fit(s.Width, s.Height) != nil {
		return
	}
	defer r.Invalidate()
	var px [4]byte
	draw := func() time.Duration {
		best := time.Hour
		for range 5 {
			glBindFramebuffer(glFramebuffer, to.fb)
			start := time.Now()
			if r.drawBuilt(built, &r.b, nil) != nil {
				return 0
			}
			glReadPixels(0, 0, 1, 1, glRGBA, glUnsignedByte, unsafe.Pointer(&px[0]))
			best = min(best, time.Since(start))
		}
		return best
	}
	defer func() { skipBatch = nil }()
	ms := func(d time.Duration) float64 { return d.Seconds() * 1000 }
	skipBatch = nil
	draw()
	whole := draw()
	skipBatch = func(int) bool { return true }
	fmt.Fprintf(os.Stderr, "mygo: gpu profile %d×%d: whole %.1f ms, nothing %.1f ms, %d batches\n", s.Width, s.Height, ms(whole), ms(draw()), len(r.b.Batches))
	skipBatch = nil
	var pix [2][]byte
	for i := range pix {
		noCores = i == 1
		d := draw()
		pix[i], _ = ReadFramebuffer(s.Width, s.Height)
		if noCores {
			differ, most := 0, 0
			for k := range min(len(pix[0]), len(pix[1])) {
				if d := max(int(pix[0][k])-int(pix[1][k]), int(pix[1][k])-int(pix[0][k])); d != 0 {
					differ, most = differ+1, max(most, d)
				}
			}
			fmt.Fprintf(os.Stderr, "mygo: gpu profile without cores %.1f ms, of whose pixels %d bytes of %d differ, by %d at most\n", ms(d), differ, len(pix[1]), most)
		}
	}
	noCores = false
	type cost struct {
		i int
		d time.Duration
	}
	var costs []cost
	for i := range r.b.Batches {
		skipBatch = func(j int) bool { return j == i }
		costs = append(costs, cost{i, whole - draw()})
	}
	slices.SortStableFunc(costs, func(a, b cost) int { return cmp.Compare(b.d, a.d) })
	for _, c := range costs[:min(len(costs), 24)] {
		bt := &r.b.Batches[c.i]
		var area float32
		for _, in := range r.b.Instances[bt.Start : bt.Start+bt.Count] {
			area += in.Rect[2] * in.Rect[3]
		}
		program := "general"
		if p := r.batchProgram(&r.b, bt); p == &r.core {
			program = "core"
		} else if p != nil {
			program = "class"
		}
		in := &r.b.Instances[bt.Start]
		var notes []string
		for _, n := range []struct {
			on   bool
			name string
		}{{bt.Effect != nil, "effect"}, {bt.Image != 0, "image"}, {bt.ClipMask != 0, "mask"}, {in.Params[2] != 0, "gradient"}, {in.Transform1[3] != 3, "clip"}, {in.Transform0[3] != 0, "transformed"}, {bt.Hole, "hole"}} {
			if n.on {
				notes = append(notes, n.name)
			}
		}
		if bt.Count < 5 && area > 4*coreMin && fillCore(&r.b, bt, bt.Scissor).Empty() && layerCore(&r.b, bt, bt.Scissor).Empty() {
			notes = append(notes, fmt.Sprintf("without a core: params %v border %v radii %v clip %v radii %v transform %v %v", in.Params, in.UV, in.Radii, in.Clip, in.ClipRadii, in.Transform0, in.Transform1))
		}
		fmt.Fprintf(os.Stderr, "mygo: gpu profile %5.2f ms  batch %3d  %-7s classes %#02x  %4d instances  %7.0f px  first %v color %.2f  scissor %v  %s\n",
			ms(c.d), c.i, program, classesOf(&r.b, bt), bt.Count, area, in.Rect, in.Color, bt.Scissor, strings.Join(notes, " "))
	}
}
