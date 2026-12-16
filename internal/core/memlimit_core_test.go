package core

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Issue 580: thousands of nodes and large rule sets leave the core with more
// live memory than a limit of 64 MiB has room for, and it collected garbage
// without pause instead of passing traffic on. Loading such a config takes
// some 20 collections with room to spare, and took over 200.
func TestCoreHasRoomForManyNodesAndRules(t *testing.T) {
	bin, _ := bundledMihomo(t)
	t.Setenv("GOMEMLIMIT", "")
	t.Setenv("GOGC", "")
	t.Setenv("GODEBUG", "gctrace=1")
	port, err := FreePort()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "mixed-port: %d\nlog-level: warning\ndns: {enable: false}\nproxies:\n", port)
	for i := range 3000 {
		fmt.Fprintf(&b, "  - {name: n%d, type: ss, server: 127.0.0.1, port: 9, cipher: aes-128-gcm, password: p%d, udp: true}\n", i, i)
	}
	b.WriteString("rules:\n")
	for i := range 300_000 {
		fmt.Fprintf(&b, "  - DOMAIN-SUFFIX,host%d.example%d.com,DIRECT\n", i, i%977)
	}
	b.WriteString("  - MATCH,DIRECT\n")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	var log lockedBuf
	cmd := exec.Command(bin, "-d", dir, "-f", path)
	cmd.Env = (&Manager{Dir: dir}).env()
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	up := false
	for end := time.Now().Add(time.Minute); !up && time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second); err == nil {
			c.Close()
			up = true
		}
	}
	var gcs []string
	for l := range strings.Lines(log.String()) {
		if strings.HasPrefix(l, "gc ") {
			gcs = append(gcs, l)
		}
	}
	if !up || len(gcs) == 0 {
		t.Fatalf("the core did not start, or says nothing of its collections:\n%s", log.String())
	}
	if len(gcs) > 60 {
		t.Errorf("%d collections to load the config, the last: %s", len(gcs), gcs[len(gcs)-1])
	}
}
