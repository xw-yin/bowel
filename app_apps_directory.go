package main

import (
	"cmp"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/oboo/moho/internal/routes"
)

// appsInDirectory returns executable applications below dir, once each and
// sorted by the name used in an app rule. It is intentionally path-agnostic:
// Windows users get .exe files, while Unix users get executable files.
func appsInDirectory(dir string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() != filepath.Base(dir) && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		name := routes.AppOf(path)
		if name == "" || strings.EqualFold(name, ownApp) || seen[strings.ToLower(name)] {
			return nil
		}
		if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(name), ".exe") {
			return nil
		}
		if runtime.GOOS != "windows" {
			info, statErr := d.Info()
			if statErr != nil || info.Mode()&0o111 == 0 {
				return nil
			}
		}
		seen[strings.ToLower(name)] = true
		out = append(out, name)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return out, nil
}
