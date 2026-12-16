package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/routes"
	"gopkg.in/yaml.v3"
)

func TestAppsInDirectoryFindsExecutablesRecursively(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"B.exe", "nested/A.EXE", "nested/readme.txt", ".hidden.exe"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o755)
		if filepath.Base(path) == "readme.txt" {
			mode = 0o644
		}
		if err := os.WriteFile(path, nil, mode); err != nil {
			t.Fatal(err)
		}
	}
	got, err := appsInDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"A.EXE", "B.exe"}) {
		t.Fatalf("appsInDirectory = %q, want sorted executable names", got)
	}
}

func TestExternalControllerUsesConfiguredAddress(t *testing.T) {
	// A long path forces the TCP fallback even on Unix.
	for _, dir := range []string{"core", strings.Repeat("d", 101)} {
		m, err := core.New("/nonexistent/mihomo", filepath.Join(t.TempDir(), dir))
		if err != nil {
			t.Fatal(err)
		}
		socket, _ := m.ControllerFields()["external-controller-unix"].(string)
		opt := core.Options{ExtController: "127.0.0.1:9090", ExtSecret: "secret"}
		m.SetExternalController(opt.ExtController, opt.ExtSecret)
		data, err := core.BuildConfig(core.Input{
			Routes: routes.Template(), Mode: "rule", Controller: m.ControllerFields(), Options: opt,
		})
		if err != nil {
			t.Fatal(err)
		}
		var cfg map[string]any
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			t.Fatal(err)
		}
		if cfg["external-controller"] != opt.ExtController || cfg["secret"] != opt.ExtSecret {
			t.Errorf("dashboard controller missing or incorrect (unix socket: %t)", socket != "")
		}
		if socket != "" && cfg["external-controller-unix"] != socket {
			t.Error("dashboard controller displaced the internal socket")
		}
	}
}
