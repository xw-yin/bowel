package main

import (
	"archive/zip"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// resources/ios reaches the top of iOS bundles, where iOS looks for an
// en.lproj, and no other app.
func TestIOSResources(t *testing.T) {
	t.Parallel()
	c := resourceProject(t, `{}`)
	writeFiles(t, c.root, map[string]string{
		"resources/ios/en.lproj/InfoPlist.strings": `"NSCameraUsageDescription" = "Scans.";`,
	})
	for goos, want := range map[string]bool{"ios": true, "android": false, "darwin": false, "linux": false} {
		list, err := c.resources(goos, "arm64")
		if err != nil {
			t.Fatal(err)
		}
		has := func(name string) bool {
			return slices.ContainsFunc(list, func(r resource) bool { return r.name == name || strings.HasPrefix(r.name, name+"/") })
		}
		if has("en.lproj") != want || has("ios") {
			t.Errorf("%s: en.lproj %v, want %v; ios %v, want none", goos, has("en.lproj"), want, has("ios"))
		}
	}
}

// An .ipa holds Payload alone: macOS's extended attributes add nothing.
func TestPackIPAWithoutAttributes(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("needs ditto")
	}
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"App.app/Info.plist": "plist", "App.app/en.lproj/InfoPlist.strings": "strings"})
	bundle := filepath.Join(dir, "App.app")
	if out, err := exec.Command("xattr", "-w", "com.example.note", "x", filepath.Join(bundle, "Info.plist")).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	ipa := filepath.Join(dir, "App.ipa")
	if err := packIPA(filepath.Join(dir, "work"), bundle, ipa); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(ipa)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var names []string
	for _, f := range z.File {
		names = append(names, f.Name)
		if !strings.HasPrefix(f.Name, "Payload/") || strings.Contains(f.Name, "/._") {
			t.Errorf("the .ipa holds %s", f.Name)
		}
	}
	if !slices.Contains(names, "Payload/App.app/Info.plist") {
		t.Errorf("no Info.plist among %q", names)
	}
}
