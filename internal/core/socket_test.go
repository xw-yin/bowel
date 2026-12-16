package core

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// iosCoreDir is the core's folder as an iPhone has it: in the App Group's
// container, whose path is this long on every device (the UUID is 36).
const iosCoreDir = "/private/var/mobile/Containers/Shared/AppGroup/0F9A2C4E-7B1D-4E6A-9C3F-5D8B1A2E4C6F/core"

// The controller's socket on iOS: in the App Group, where the tunnel
// serves it, a unix socket and not the TCP fallback, with room to spare
// under the 103 bytes a unix socket's path may have on Darwin (sun_path is
// 104 with its NUL). "mihomo.sock" there is 100, at the limit New keeps.
func TestControllerSocketFitsTheAppGroup(t *testing.T) {
	path, unix := controllerSocket(iosCoreDir, "ios")
	if !unix {
		t.Fatalf("the controller in %s is not a unix socket", iosCoreDir)
	}
	if filepath.Dir(path) != iosCoreDir {
		t.Errorf("the socket %s is not in the core's folder, which the tunnel shares", path)
	}
	const sunPath, margin = 103, 6
	if len(path) > sunPath-margin {
		t.Errorf("the socket's path is %d bytes, over %d: %s", len(path), sunPath-margin, path)
	}

	// A path of that length binds here: the same limit, Darwin's.
	base, err := os.MkdirTemp("/tmp", "s")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	name := filepath.Base(path)
	dir := filepath.Join(base, strings.Repeat("d", len(path)-len(base)-len(name)-2))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, name)
	if len(sock) != len(path) {
		t.Fatalf("the stand-in is %d bytes, the real one %d", len(sock), len(path))
	}
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("a socket at a path of %d bytes: %v", len(sock), err)
	}
	l.Close()
}

// Elsewhere the socket keeps its name, which a core the last version left
// running is found by; a folder too deep for one, and Windows, use TCP.
func TestControllerSocketElsewhere(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "android"} {
		if path, unix := controllerSocket("/data/core", goos); !unix || path != "/data/core/mihomo.sock" {
			t.Errorf("%s: %s, unix %v", goos, path, unix)
		}
	}
	if _, unix := controllerSocket(`C:\Users\x\AppData\Roaming\bowel\core`, "windows"); unix {
		t.Errorf("Windows has a unix socket")
	}
	if _, unix := controllerSocket("/"+strings.Repeat("d", 95), "linux"); unix {
		t.Errorf("a socket in a folder 96 bytes deep")
	}
}
