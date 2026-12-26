package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// notShown are Chinese literals that are names, not words for people:
// they stay Chinese in every language.
// The phone's word swap (ui_phone_settings.go phoneWords) is data too: it
// replaces words already translated.
var notShown = []string{"·自动", "电脑", "手机", "電腦", "手機"}

// skipFiles hold Chinese that is data or is translated elsewhere
// (geo.Display has its own tables); provider/info.go has the words
// subscriptions use, which are matched, not shown; demo_fixture.go is
// the demo state the screenshots show, data like a user's own, and
// ui_design_page.go the developers' page of components, in Chinese only.
var skipFiles = []string{"demo_fixture.go", "ui_design_page.go", "internal/geo/data.go", "internal/geo/names.go", "internal/i18n/", "internal/provider/info.go"}

// TestTablesCoverSource: every Chinese string literal in the program has
// Japanese and Traditional Chinese.
func TestTablesCoverSource(t *testing.T) {
	root, _ := filepath.Abs("../..")
	fset := token.NewFileSet()
	missing := map[string][]string{}
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(root, path)
		// skipFiles are written with '/', and Rel answers with '\\' on Windows:
		// without this, nothing there is skipped and geo/data.go alone reports
		// every one of its place names.
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") || d.Name() == "prototype" || d.Name() == "third_party" || d.Name() == "resources" || d.Name() == "scripts" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			slices.ContainsFunc(skipFiles, func(s string) bool { return strings.HasPrefix(rel, s) }) {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Error(err)
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			l, ok := n.(*ast.BasicLit)
			if !ok || l.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(l.Value)
			if err != nil || !hasHan(s) || slices.Contains(notShown, s) {
				return true
			}
			where := fset.Position(l.Pos()).String()
			where = strings.TrimPrefix(where, root+"/")
			if _, ok := japanese.words()[s]; !ok {
				missing["ja"] = append(missing["ja"], where+" "+strconv.Quote(s))
			}
			if _, ok := traditional.words()[s]; !ok {
				missing["zh-Hant"] = append(missing["zh-Hant"], where+" "+strconv.Quote(s))
			}
			return true
		})
		return nil
	})
	for lang, m := range missing {
		t.Errorf("%d strings lack %s (add them to its table):\n%s", len(m), lang, strings.Join(m, "\n"))
	}
}

var verb = regexp.MustCompile(`%(?:\[\d+\])?[-+# 0]*\d*(?:\.\d+)?[a-zA-Z%]|\{n\}`)

// verbs are s's format verbs, without their indexes, sorted.
func verbs(s string) []string {
	v := verb.FindAllString(s, -1)
	for i := range v {
		v[i] = regexp.MustCompile(`\[\d+\]`).ReplaceAllString(v[i], "")
	}
	slices.Sort(v)
	return v
}

// TestTablesKeepVerbs: a translation formats the same arguments as its
// Chinese.
func TestTablesKeepVerbs(t *testing.T) {
	for name, table := range map[string]map[string]string{"ja": japanese.words(), "zh-Hant": traditional.words()} {
		for zh, s := range table {
			if s == "" {
				t.Errorf("%s: %q is empty", name, zh)
			}
			if !slices.Equal(verbs(zh), verbs(s)) {
				t.Errorf("%s: %q formats %v, %q %v", name, zh, verbs(zh), s, verbs(s))
			}
		}
	}
}

func TestLanguages(t *testing.T) {
	defer Set("zh")
	for _, l := range Languages {
		if !Known(l) || Names[l] == "" {
			t.Errorf("%s has no name", l)
		}
		Set(l)
		if Lang() != l {
			t.Errorf("Set(%s) gives %s", l, Lang())
		}
	}
	Set("fr")
	if Lang() != "zh" {
		t.Errorf("an unknown language gives %s", Lang())
	}
	Set("ja")
	if got := T("没有这条", "Not there"); got != "Not there" {
		t.Errorf("Japanese without a translation is %q, want English", got)
	}
	Set("zh-Hant")
	if got := T("没有这条", "Not there"); got != "没有这条" {
		t.Errorf("Traditional without a translation is %q, want Simplified", got)
	}
}

func hasHan(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}

// TestTablesWaitForTheirLanguage: a run in Chinese or English does not put
// the other languages' tables together, half a megabyte it has no use for.
func TestTablesWaitForTheirLanguage(t *testing.T) {
	defer Set("zh")
	japanese.all.Store(nil)
	traditional.all.Store(nil)
	for _, l := range []string{"zh", "en"} {
		Set(l)
		T("总控", "Control")
	}
	if japanese.all.Load() != nil || traditional.all.Load() != nil {
		t.Error("the tables are made for Chinese and English")
	}
	Set("ja")
	if got := T("总控", "Control"); got != "コントロール" {
		t.Errorf("Japanese is %q", got)
	}
	if japanese.all.Load() == nil || traditional.all.Load() != nil {
		t.Error("Japanese makes other tables than its own")
	}
}
