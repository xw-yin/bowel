package skinpack

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/egoist/mygo/ui"
)

// faced checks the paper pack with one face on the board's cell of that
// name, as short cells show it.
func faced(t *testing.T, cell string) string {
	t.Helper()
	data, err := os.ReadFile("../../skins/paper/skin.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	m["minApp"] = "0.5.7"
	m["adorn"] = map[string]any{"cell": []any{map[string]any{
		"kind": "rect", "at": []any{0, 0}, "size": []any{20, 20}, "fill": "$ink", "cut": []any{0, 7, 0, 0},
		"when": map[string]any{"cell": cell, "on": false, "maxHeight": 200},
	}}}
	if data, err = json.Marshal(m); err != nil {
		t.Fatal(err)
	}
	p, err := Load(fstest.MapFS{"skin.json": {Data: data}})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range p.Check() {
		out = append(out, f.String())
	}
	return strings.Join(out, "\n")
}

// TestFaceConditions: the checker knows the board's cells, and says so of
// one there is none of.
func TestFaceConditions(t *testing.T) {
	if got := faced(t, "events"); strings.Contains(got, "adorn") {
		t.Errorf("a face of a cell: %s", got)
	}
	if got := faced(t, "nowhere"); !strings.Contains(got, "must be one of") {
		t.Errorf("an unknown cell passes: %q", got)
	}
}

// TestCuts: one length is every corner's, four are each its own, and none
// is longer than half the shorter side.
func TestCuts(t *testing.T) {
	p := &Pack{}
	d := p.newDrawer(nil, ui.Rect{W: 100, H: 40}, &Env{})
	if c := d.cuts(8.0, 20); c != [4]float32{8, 8, 8, 8} {
		t.Errorf("8: %v", c)
	}
	if c := d.cuts([]any{0.0, 14.0, 0.0, 60.0}, 20); c != [4]float32{0, 14, 0, 20} {
		t.Errorf("four: %v", c)
	}
}
