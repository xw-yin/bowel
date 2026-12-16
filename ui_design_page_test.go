package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestDesignPage draws every component of the design page, light and dark.
func TestDesignPage(t *testing.T) {
	for _, dark := range []bool{false, true} {
		u := designUI()
		tt := ui.NewTesterWith(u.designView, 1180, 820, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		n := 0
		for _, g := range designParts {
			for _, part := range g.parts {
				n++
				if err := tt.Click(part.name); err != nil {
					t.Fatal(err)
				}
				tt.Advance(time.Second)
				if !tt.HasText(part.code) {
					t.Errorf("%s does not show", part.name)
				}
				shot(t, tt, fmt.Sprintf("design-%02d-%v", n, dark))
			}
		}
	}
}

// TestDesignPageNames: the functions and files the page names are there.
func TestDesignPageNames(t *testing.T) {
	files, _ := filepath.Glob("ui*.go")
	var all strings.Builder
	for _, f := range files {
		if f == "ui_design_page.go" || strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	src := all.String()
	for _, name := range designFuncs() {
		if name == "…" {
			continue
		}
		name = name[strings.LastIndexByte(name, '.')+1:]
		if !regexp.MustCompile(`(?m)^(func (\([^)]*\) )?|\t|type )` + name + `\b`).MatchString(src) {
			t.Errorf("no %s in the app", name)
		}
	}
	for _, g := range designParts {
		for _, part := range g.parts {
			for _, f := range strings.Split(part.file, " · ") {
				if _, err := os.Stat(f); err != nil {
					t.Error(err)
				}
			}
		}
	}
}
