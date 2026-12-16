package gl

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"sync"
	"unsafe"
)

// The programs are kept on disk as the driver compiled them, in the app's
// cache, which the system empties as it needs: a TV's driver takes 300 ms
// to compile one, and a few to load it again.

// fastEdges has the edges of shapes that move found without sampling
// (FAST_EDGES in shader.glsl).
const fastEdges = true

const (
	glBinaryRetrievable = 0x8257
	glBinaryLength      = 0x8741
)

var (
	programDirOnce sync.Once
	programDirPath string
)

// programDir returns where the programs of this driver are, "" for
// nowhere. It removes those of the drivers before, as of an older system.
func programDir() string {
	programDirOnce.Do(func() {
		cache, err := os.UserCacheDir()
		if err != nil {
			return
		}
		sum := sha256.Sum256([]byte(rendererString() + "\n" + versionString()))
		all := filepath.Join(cache, "mygo-gl")
		dir := filepath.Join(all, hex.EncodeToString(sum[:8]))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return
		}
		old, _ := os.ReadDir(all)
		for _, e := range old {
			if p := filepath.Join(all, e.Name()); p != dir {
				os.RemoveAll(p)
			}
		}
		programDirPath = dir
	})
	return programDirPath
}

func programPath(vertex, fragment string) string {
	dir := programDir()
	if dir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(vertex + "\x00" + fragment))
	return filepath.Join(dir, hex.EncodeToString(sum[:16]))
}

// loadProgram returns the program kept of these sources, or 0 when there is
// none the driver takes.
func loadProgram(vertex, fragment string) uint32 {
	path := programPath(vertex, fragment)
	if path == "" {
		return 0
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) <= 4 {
		return 0
	}
	program := glCreateProgram()
	glProgramBinary(program, binary.LittleEndian.Uint32(b), unsafe.Pointer(&b[4]), int32(len(b)-4))
	var ok int32
	if glGetProgramiv(program, glLinkStatus, &ok); ok == 0 {
		glGetError() // the binary's, not the frame's
		glDeleteProgram(program)
		os.Remove(path)
		return 0
	}
	return program
}

// keepable tells the driver, before program is linked, that it is kept.
func keepable(program uint32) { glProgramParameteri(program, glBinaryRetrievable, 1) }

// saveProgram keeps program, made of these sources.
func saveProgram(program uint32, vertex, fragment string) {
	path := programPath(vertex, fragment)
	if path == "" {
		return
	}
	var n int32
	if glGetProgramiv(program, glBinaryLength, &n); n <= 0 {
		return
	}
	b := make([]byte, 4+n)
	var format uint32
	glGetProgramBinary(program, n, &n, &format, unsafe.Pointer(&b[4]))
	if glGetError() != glNoError || n <= 0 {
		return
	}
	binary.LittleEndian.PutUint32(b, format)
	tmp := path + ".tmp"
	if os.WriteFile(tmp, b[:4+n], 0o600) == nil {
		os.Rename(tmp, path)
	}
}
