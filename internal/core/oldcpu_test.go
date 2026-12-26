package core

import (
	"debug/buildinfo"
	"os"
	"path/filepath"
	"testing"
)

// TestCoresRunOnOldCPUs: an amd64 core built for GOAMD64=v3, mihomo's
// default download, stops at once on a CPU without AVX2, so every amd64
// package takes the v1 build (scripts/fetch-core.sh). It reads whichever
// of those cores have been fetched here.
func TestCoresRunOnOldCPUs(t *testing.T) {
	found := false
	for _, system := range []string{"darwin", "linux", "windows"} {
		p := filepath.Join("..", "..", "resources", system+"-amd64", "bin", binName(system))
		if _, err := os.Stat(p); err != nil {
			continue
		}
		found = true
		info, err := buildinfo.ReadFile(p)
		if err != nil {
			t.Errorf("%s: %v", system, err)
			continue
		}
		level := ""
		for _, s := range info.Settings {
			if s.Key == "GOAMD64" {
				level = s.Value
			}
		}
		if level != "v1" {
			t.Errorf("the %s amd64 core is built for GOAMD64=%q, not v1", system, level)
		}
	}
	if !found {
		t.Skip("no amd64 core; run scripts/fetch-core.sh with GOARCH=amd64")
	}
}
