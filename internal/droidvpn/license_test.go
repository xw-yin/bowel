package droidvpn_test

import (
	"bytes"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// mobile/android/build.sh builds mobile/android/owner into mihomo, so that
// code is under GPL-3.0 as mihomo is. The app is not: it must not use the
// package, nor the package anything of the app's.
func TestOwnerIsUnderTheCoresLicense(t *testing.T) {
	const (
		root   = "../../"
		owner  = "mobile/android/owner"
		module = "github.com/oboo/moho"
		spdx   = "SPDX-License-Identifier: GPL-3.0-only"
	)
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	licensed := func(path string) {
		t.Helper()
		lines := bytes.SplitN(read(path), []byte("\n"), 6)
		if head := bytes.Join(lines[:min(5, len(lines))], []byte("\n")); !bytes.Contains(head, []byte(spdx)) {
			t.Errorf("%s: its first lines have no %q", path, spdx)
		}
	}

	if !bytes.Contains(read(root+owner+"/LICENSE"), []byte("Version 3, 29 June 2007")) {
		t.Error(owner + "/LICENSE is not the GPL, version 3")
	}
	licensed(root + "mobile/android/build.sh")
	err := filepath.WalkDir(root+owner, func(path string, d fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".go" {
			return err
		}
		licensed(path)
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, i := range f.Imports {
			if p, _ := strconv.Unquote(i.Path.Value); strings.HasPrefix(p, module) && p != module+"/"+owner {
				t.Errorf("%s imports %s, which is not under the GPL", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}
	for _, f := range []string{"go.mod", "go.sum"} {
		if bytes.Contains(read(root+f), []byte(module+"/"+owner+" ")) {
			t.Errorf("%s names %s: the app must not link what is under the GPL", f, owner)
		}
	}
}
