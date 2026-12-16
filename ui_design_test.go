package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

const designPage = "docs/design/index.html"

// designVars are the custom properties the design page sets in the block
// its selector opens, within its <style id="tokens">.
func designVars(t *testing.T, page, selector string) map[string]string {
	t.Helper()
	_, css, ok := strings.Cut(page, `<style id="tokens">`)
	css, _, _ = strings.Cut(css, "</style>")
	_, css, ok2 := strings.Cut(css, selector+" {")
	css, _, ok3 := strings.Cut(css, "\n}")
	if !ok || !ok2 || !ok3 {
		t.Fatalf("%s: no tokens in %s", designPage, selector)
	}
	vars := map[string]string{}
	for _, m := range regexp.MustCompile(`--([\w-]+):\s*([^;]+);`).FindAllStringSubmatch(css, -1) {
		vars[m[1]] = m[2]
	}
	return vars
}

func readDesignPage(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(designPage)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestDesignTokens holds the design page and the constants to the same
// values, both ways: a token in one and not in the other fails too.
func TestDesignTokens(t *testing.T) {
	ms := func(d time.Duration) float64 { return float64(d.Milliseconds()) }
	want := map[string]float64{
		"text-display": textDisplay, "text-page": textPage, "text-title": textTitle, "text-section": textSection,
		"text-row": textRow, "text-body": textBody, "text-meta": textMeta, "text-label": textLabel,
		"phone-page": phoneTextPage, "phone-display": phoneTextDisplay, "phone-title": phoneTextTitle, "phone-head": phoneTextHead,
		"phone-row": phoneTextRow, "phone-body": phoneTextBody, "phone-note": phoneTextNote, "phone-meta": phoneTextMeta, "phone-label": phoneTextLabel,
		"lead-tight": leadTight, "lead-text": leadText, "lead-code": leadCode,
		"track-kicker": trackKicker, "track-label": trackLabel, "track-big": trackBig,
		"space-1": space1, "space-2": space2, "space-3": space3, "space-4": space4, "space-5": space5,
		"radius-mark": radiusMark, "radius-tag": radiusTag, "radius-inner": radiusInner, "radius-ctl": radiusCtl, "radius-box": radiusBox,
		"radius-card": radiusCard, "radius-panel": radiusPanel, "radius-large": radiusLarge, "radius-pill": float64(radiusPill),
		"ctl-s": ctlS, "ctl-m": ctlM, "ctl-l": ctlL, "ctl-touch": ctlTouch, "ctl-touch-face": ctlTouchFace, "ctl-chip": ctlChipH,
		"motion": ms(motion.Duration), "motion-short": ms(motionShort.Duration), "motion-color": ms(motionColor.Duration),
	}
	got := designVars(t, readDesignPage(t), ":root")
	for k, v := range want {
		s := strings.TrimSuffix(strings.TrimSuffix(got[k], "ms"), "px")
		if n, err := strconv.ParseFloat(s, 64); err != nil || n != v {
			t.Errorf("--%s is %q on the page, %v in the code", k, got[k], v)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("--%s is on the page but not in the code", k)
		}
	}
}

// TestDesignColors holds the design page's colors to the default skin's.
func TestDesignColors(t *testing.T) {
	page := readDesignPage(t)
	for name, p := range map[string]*pal{"light": &lightPal, "dark": &darkPal} {
		want := map[string]style.Color{
			"paper": p.paper, "paper2": p.paper2, "card": p.card, "sheet": p.sheet,
			"ink": p.ink, "ink2": p.ink2, "mute": p.mute, "faint": p.faint,
			"hair": p.hair, "hair2": p.hair2, "hover": p.hover,
			"signal": p.signal, "good": p.good, "warn": p.warn,
		}
		for id, c := range p.route {
			want["route-"+id] = c
		}
		got := designVars(t, page, `[data-theme="`+name+`"]`)
		for k, v := range want {
			c, err := style.ParseHex(got[k])
			if err != nil || c.R != v.R || c.G != v.G || c.B != v.B || c.A != v.A {
				t.Errorf("%s --%s is %q on the page, %02x%02x%02x%02x in the skin", name, k, got[k], v.R, v.G, v.B, v.A)
			}
		}
		for k := range got {
			if _, ok := want[k]; !ok {
				t.Errorf("%s --%s is on the page but not in the skin", name, k)
			}
		}
	}
}

// TestDesignLiterals keeps the interface on the tokens: a size, a corner,
// a line height or a shadow written out as a number fails, and so does a
// weight off the scale. A TV's text has a scale of its own (ui_tv_text.go)
// and is left out of the sizes.
func TestDesignLiterals(t *testing.T) {
	files, err := filepath.Glob("ui*.go")
	if err != nil {
		t.Fatal(err)
	}
	num := func(e ast.Expr) (string, bool) {
		if u, ok := e.(*ast.UnaryExpr); ok {
			e = u.X
		}
		b, ok := e.(*ast.BasicLit)
		if !ok || b.Kind != token.INT && b.Kind != token.FLOAT {
			return "", false
		}
		return b.Value, true
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "ui_design.go" {
			continue
		}
		tv := strings.HasPrefix(f, "ui_tv")
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if sel.Sel.Name == "measureSize" { // text measured at another size than it is drawn
				if v, ok := num(call.Args[0]); ok && !tv {
					t.Errorf("%s: measureSize(%s): use a token of ui_design.go (%s)", set.Position(call.Pos()), v, designPage)
				}
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "style" && pkg.Name != "s" {
				return true
			}
			arg := call.Args[0]
			bad := ""
			switch name := sel.Sel.Name; name {
			case "FontSize", "LineHeight", "LetterSpacing":
				if v, ok := num(arg); ok && !tv && v != "1" {
					bad = v
				}
			case "FontWeight":
				if v, ok := num(arg); ok && !slices.Contains([]string{"400", "500", "600", "700"}, v) && !(tv && v == "300") {
					bad = v
				}
			case "Radius":
				if in, ok := arg.(*ast.CallExpr); ok && len(in.Args) == 1 { // p.r(8)
					if r, ok := in.Fun.(*ast.SelectorExpr); ok && r.Sel.Name == "r" {
						arg = in.Args[0]
					}
				}
				if v, ok := num(arg); ok && v != "0" {
					bad = v
				}
			case "Shadow":
				lit, ok := arg.(*ast.CompositeLit)
				if !ok || tv { // a TV's focus casts its own
					break
				}
				for _, e := range lit.Elts { // a ring or a glow has no offset
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "Y" {
							bad = "BoxShadow"
						}
					}
				}
			}
			if bad != "" {
				t.Errorf("%s: %s(%s): use a token of ui_design.go (%s)", set.Position(call.Pos()), sel.Sel.Name, bad, designPage)
			}
			return true
		})
	}
}

// TestDesignSegments: a setting takes segments for up to three short
// options, in every language, and a menu past that.
func TestDesignSegments(t *testing.T) {
	for _, c := range []struct {
		labels []string
		want   bool
	}{
		{[]string{"跟随系统", "浅色", "深色"}, true},
		{[]string{"System", "Light", "Dark"}, true},
		{[]string{"一", "二", "三", "四"}, false},
		{[]string{"Ask me every time", "Ask for the risky ones", "Never ask"}, false},
	} {
		if got := segFits(c.labels); got != c.want {
			t.Errorf("segFits(%q) = %v", c.labels, got)
		}
	}
}
