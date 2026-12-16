//go:build !android

package gl

// Programs are kept on disk on Android alone (programs_android.go), and made
// on a thread of their own there alone (Renderer.Background).

func loadProgram(vertex, fragment string) uint32          { return 0 }
func keepable(program uint32)                             {}
func saveProgram(program uint32, vertex, fragment string) {}
func glFinish()                                           {}

// fastEdges is Android's alone, whose GPUs need it (programs_android.go).
const fastEdges = false
