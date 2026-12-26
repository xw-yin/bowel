package skinpack

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// TestBuiltinsAreReadWhenAsked: setting and listing the built-in packs reads
// none; asking for one reads that one, once.
func TestBuiltinsAreReadWhenAsked(t *testing.T) {
	regMu.Lock()
	was := builtins
	regMu.Unlock()
	defer func() {
		regMu.Lock()
		builtins = was
		regMu.Unlock()
	}()
	fsys := fstest.MapFS{}
	for _, id := range []string{"paper", "neon"} {
		b, err := os.ReadFile("../../skins/" + id + "/skin.json")
		if err != nil {
			t.Fatal(err)
		}
		fsys[id+"/skin.json"] = &fstest.MapFile{Data: b}
	}
	SetBuiltin(fsys, []string{"paper", "neon", "gone"})
	if want := []string{"paper", "neon", "gone"}; !slices.Equal(IDs(), want) || !slices.Equal(Builtin(), want) {
		t.Errorf("ids %v and %v, want %v", IDs(), Builtin(), want)
	}
	delete(fsys, "paper/skin.json") // not read yet: it is missing now
	if Get("paper") != nil {
		t.Error("paper was read before anything asked for it")
	}
	neon := Get("neon")
	if neon == nil || !neon.Builtin || neon.ID != "neon" {
		t.Fatalf("neon is %+v", neon)
	}
	delete(fsys, "neon/skin.json")
	if Get("neon") != neon {
		t.Error("neon was read again")
	}
	if all := All(); len(all) != 1 || all[0] != neon {
		t.Errorf("all are %d packs, want the one that can be read", len(all))
	}
}

// TestRepoPacks: every pack in the repository loads and passes its checks.
func TestRepoPacks(t *testing.T) {
	dirs, _ := filepath.Glob("../../skins/*/skin.json")
	if len(dirs) == 0 {
		t.Fatal("no packs")
	}
	for _, f := range dirs {
		dir := filepath.Dir(f)
		p, err := LoadDir(dir)
		if err != nil {
			t.Errorf("%s: %v", dir, err)
			continue
		}
		for _, fd := range p.Check() {
			if fd.Warn {
				t.Logf("%s: %s", p.ID, fd)
			} else {
				t.Errorf("%s: %s", p.ID, fd)
			}
		}
	}
	_ = os.Stderr
}

// TestHash: the spec's hash, pinned: the phone's engine must give the same
// values, bit for bit.
func TestHash(t *testing.T) {
	for _, c := range []struct {
		i    int
		want float32
	}{{0, .9161}, {1, .5642}, {2, .8296}, {7919, .8416}, {-5, .8292}, {123456, .3581}} {
		if got := Hash(c.i); got != c.want {
			t.Errorf("Hash(%d) = %v, want %v", c.i, got, c.want)
		}
	}
	for i := -1000; i < 100000; i++ {
		if h := Hash(i); h < 0 || h >= 1 {
			t.Fatalf("Hash(%d) = %v, out of [0, 1)", i, h)
		}
	}
}

// TestPositions: the strings a position or size may be.
func TestPositions(t *testing.T) {
	for s, want := range map[string]posExpr{
		"37%":        {pct: .37},
		"100% - 38":  {pct: 1, dips: -38},
		"100% + 6":   {pct: 1, dips: 6},
		"-5%":        {pct: -.05},
		"%max 50":    {pct: .5, side: 'M'},
		"%min 12.5":  {pct: .125, side: 'm'},
		" 50% -2.5 ": {pct: .5, dips: -2.5},
	} {
		got, err := parsePos(s)
		if err != nil || got != want {
			t.Errorf("%q: %+v, %v; want %+v", s, got, err, want)
		}
	}
	for _, s := range []string{"37", "abc", "50% * 2", "%max", "%max x"} {
		if _, err := parsePos(s); err == nil {
			t.Errorf("%q passes", s)
		}
	}
	// Against an area of 1000×400.
	p := &Pack{}
	d := &drawer{p: p, env: &Env{}, W: 1000, H: 400, unit: 2}
	for _, c := range []struct {
		v    any
		axis int
		want float32
	}{{"50%", 0, 500}, {"50%", 1, 200}, {"100% - 10", 0, 980}, {"%max 10", 1, 100}, {"%min 10", 0, 40}, {10.0, 0, 20}} {
		if got := d.length(c.v, c.axis); got != c.want {
			t.Errorf("length(%v, %d) = %v, want %v", c.v, c.axis, got, c.want)
		}
	}
}

// TestFindings: what is wrong with a pack is said at its JSON path.
func TestFindings(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bad")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "skin.json"), []byte(badPack), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range p.Check() {
		got = append(got, f.String())
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"light.ink: contrast on paper is",
		`surfaces.window.layers[0].items[0].kind: "blob" is not a kind`,
		`surfaces.window.layers[0].items[1].fill: "#zzzzzz" is not`,
		`surfaces.window.layers[0].items[2].symbol: no symbol "nope"`,
		`surfaces.window.layers[0].items[3].size[0]: "37" is not a number`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no finding %q among:\n%s", want, all)
		}
	}
	// Broken JSON says where.
	if err := os.WriteFile(filepath.Join(dir, "skin.json"), []byte("{\n  \"id\": \"bad\",\n  \"id\": 1\n}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDir(dir); err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Errorf("a duplicate key: %v", err)
	}
}

const badPack = `{"format":1,"id":"bad","version":"1.0.0","minApp":"0.4.0","author":"x","license":"MIT","names":{"zh":"坏","en":"Bad"},"accent":"#c4261f",
"light":{"paper":"#ffffff","paper2":"#eeeeee","card":"#ffffff","sheet":"#ffffff","ink":"#dddddd","ink2":"#222222","mute":"#555555","faint":"#cccccc","hair":"#000000@0.1","hair2":"#000000@0.05","hover":"#000000@0.03","signal":"#c4261f","good":"#1f6b43","warn":"#8a5a00","route":{"default":"#1f4b93","ai":"#6a4fa6","media":"#c4261f","dev":"#7a5a10","direct":"#555555"}},
"surfaces":{"window":{"layers":[{"id":"a","items":[
 {"kind":"blob"},
 {"kind":"rect","size":[10,10],"fill":"#zzzzzz"},
 {"kind":"use","symbol":"nope"},
 {"kind":"rect","size":["37","10"],"fill":"$ink"}
]}]}}}`
