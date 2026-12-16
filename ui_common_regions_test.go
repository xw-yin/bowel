package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

func TestRegionMenuLabel(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	for lang, want := range map[string]string{"zh": "NG · 尼日利亚", "zh-Hant": "NG · 奈及利亞", "en": "NG · Nigeria", "ja": "NG · ナイジェリア"} {
		i18n.Set(lang)
		if got := regionMenuLabel("NG"); got != want {
			t.Errorf("%s: %q, want %q", lang, got, want)
		}
	}
	if got := regionMenuLabel("ZZ"); got != "ZZ" {
		t.Errorf("unknown code: %q", got)
	}
}

func TestRegionLists(t *testing.T) {
	counts := map[string]int{"HK": 9, "JP": 8, "SG": 7, "US": 6, "KR": 5, "GB": 4, "PH": 3, "DE": 3}
	for _, tt := range []struct {
		name         string
		saved, keep  []string
		common, rest []string
	}{
		{"most nodes first, ties by code", nil, nil, []string{"HK", "JP", "SG", "US", "KR", "GB"}, []string{"DE", "PH"}},
		{"the user's order", []string{"US", "HK"}, nil, []string{"US", "HK"}, []string{"DE", "GB", "JP", "KR", "PH", "SG"}},
		{"a common region with no node waits", []string{"ZZ", "HK"}, nil, []string{"HK"}, []string{"DE", "GB", "JP", "KR", "PH", "SG", "US"}},
		{"unless it's kept", []string{"ZZ", "HK"}, []string{"ZZ"}, []string{"ZZ", "HK"}, []string{"DE", "GB", "JP", "KR", "PH", "SG", "US"}},
		{"a chosen one with no node stays", []string{"HK"}, []string{"YY"}, []string{"HK"}, []string{"DE", "GB", "JP", "KR", "PH", "SG", "US", "YY"}},
		{"listed twice", []string{"HK", "HK"}, nil, []string{"HK"}, []string{"DE", "GB", "JP", "KR", "PH", "SG", "US"}},
	} {
		common, rest := regionLists(tt.saved, tt.keep, counts)
		if !slices.Equal(common, tt.common) || !slices.Equal(rest, tt.rest) {
			t.Errorf("%s: common %v, rest %v", tt.name, common, rest)
		}
	}
	// A few regions fold nothing away.
	common, rest := regionLists(nil, nil, map[string]int{"HK": 1, "JP": 1})
	if len(common) != 2 || len(rest) != 0 {
		t.Errorf("few: common %v, rest %v", common, rest)
	}
}

// regionsFixture has nine regions, more nodes the earlier in the list.
func regionsFixture(tt *testing.T) (*UI, *ui.Tester) {
	tt.Helper()
	u := routesFixture(tt)
	u.snap.Update(func(s *Snapshot) { s.Nodes = nil })
	for i, cc := range []string{"HK", "JP", "SG", "US", "KR", "GB", "PH", "DE", "FR"} {
		for n := 0; n < 9-i; n++ {
			name := fmt.Sprintf("%s %d", cc, n)
			u.snap.Update(func(s *Snapshot) {
				s.Nodes = append(s.Nodes, NodeView{Name: name, Display: name, Provider: "a", Tested: true,
					Where: Located{Place: &Place{Country: cc}, Source: "name"}})
			})
		}
	}
	u.selectGroup("ai")
	u.cellTab().Set("") // the group's strategy
	te := ui.NewTester(u.view, 1600, 760)
	te.Advance(time.Second)
	return u, te
}

func clickRegion(t *testing.T, te *ui.Tester, label string) {
	t.Helper()
	if err := te.Click(label); err != nil {
		t.Fatalf("%v: %q", err, te.Texts())
	}
	te.Advance(100 * time.Millisecond)
}

func wantChips(t *testing.T, te *ui.Tester, shown, hidden []string) {
	t.Helper()
	for _, s := range shown {
		if !te.HasText(s) {
			t.Errorf("no %q: %q", s, te.Texts())
		}
	}
	for _, s := range hidden {
		if te.HasText(s) {
			t.Errorf("%q shows: %q", s, te.Texts())
		}
	}
}

// menuOf opens the dropdown showing button and returns its items, closing
// it again.
func menuOf(t *testing.T, te *ui.Tester, button string) []string {
	t.Helper()
	clickRegion(t, te, button)
	m := te.Menu()
	te.CloseMenu() // the system's menu: Escape would go to the window
	te.Advance(100 * time.Millisecond)
	return m
}

// TestRegionMenu: the 地区 menu leads with the common regions, then the
// rest by code; a region chosen from the rest stays where it is, ticked.
func TestRegionMenu(t *testing.T) {
	u, te := regionsFixture(t)
	want := []string{"全部地区", "-", "HK · 香港", "JP · 日本", "SG · 新加坡", "US · 美国", "KR · 韩国", "GB · 英国", "-", "DE · 德国", "FR · 法国", "PH · 菲律宾", "-", "调整常用地区…"}
	chooseScope(t, te, "地区", "PH · 菲律宾") // not set, it is in ＋ 筛选
	if q := u.policy("ai"); !slices.Equal(q.Regions, []string{"PH"}) {
		t.Errorf("regions: %v", q.Regions)
	}
	if m := menuOf(t, te, "地区 PH"); !slices.Equal(m, want) {
		t.Errorf("with PH chosen: %q", m)
	}
	clickRegion(t, te, "地区 PH")
	shot(t, te, "regions-menu")
	if err := te.ChooseMenuItem("HK · 香港"); err != nil {
		t.Fatal(err)
	}
	te.Advance(100 * time.Millisecond)
	wantChips(t, te, []string{"PH、HK"}, nil)
	clickRegion(t, te, "地区 PH、HK")
	if err := te.ChooseMenuItem("全部地区"); err != nil {
		t.Fatal(err)
	}
	te.Advance(100 * time.Millisecond)
	if q := u.policy("ai"); len(q.Regions) != 0 {
		t.Errorf("after 全部地区: %v", q.Regions)
	}
}

// TestCommonRegionsEdit: editing the list keeps what groups have chosen, and
// a subscription's new regions land in the rest.
func TestCommonRegionsEdit(t *testing.T) {
	u, te := regionsFixture(t)
	chooseScope(t, te, "地区", "HK · 香港") // the group's range
	clickRegion(t, te, "地区 HK")
	if err := te.ChooseMenuItem("调整常用地区…"); err != nil {
		t.Fatal(err)
	}
	te.Advance(100 * time.Millisecond)
	wantChips(t, te, []string{"点选常用地区", "完成"}, []string{"恢复默认"})
	shot(t, te, "regions-edit")

	clickRegion(t, te, "HK 9") // out of the common list
	if got := u.shownSettings().CommonRegions; !slices.Equal(got, []string{"JP", "SG", "US", "KR", "GB"}) {
		t.Errorf("after removing: %v", got)
	}
	clickRegion(t, te, "FR 1")
	if err := te.Click("FR 前移"); err != nil {
		t.Fatalf("%v: %q", err, te.Texts())
	}
	te.Advance(100 * time.Millisecond)
	if got := u.shownSettings().CommonRegions; !slices.Equal(got, []string{"JP", "SG", "US", "KR", "FR", "GB"}) {
		t.Errorf("after moving: %v", got)
	}
	if q := u.policy("ai"); !slices.Equal(q.Regions, []string{"HK"}) {
		t.Errorf("the group's range changed: %v", q.Regions)
	}
	clickRegion(t, te, "完成")
	want := []string{"全部地区", "-", "JP · 日本", "SG · 新加坡", "US · 美国", "KR · 韩国", "FR · 法国", "GB · 英国", "-", "DE · 德国", "HK · 香港", "PH · 菲律宾", "-", "调整常用地区…"}
	if m := menuOf(t, te, "地区 HK"); !slices.Equal(m, want) {
		t.Errorf("after editing: %q, want %q", m, want)
	}

	// The subscription brings a region nobody listed.
	u.snap.Update(func(s *Snapshot) {
		s.Nodes = append(s.Nodes, NodeView{Name: "BR 0", Display: "BR 0", Provider: "a", Tested: true,
			Where: Located{Place: &Place{Country: "BR"}, Source: "name"}})
	})
	te.Frame()
	if m := menuOf(t, te, "地区 HK"); !slices.Contains(m[slices.Index(m, "GB · 英国"):], "BR · 巴西") {
		t.Errorf("BR isn't among the rest: %q", m)
	}

	clickRegion(t, te, "地区 HK")
	if err := te.ChooseMenuItem("调整常用地区…"); err != nil {
		t.Fatal(err)
	}
	te.Advance(100 * time.Millisecond)
	clickRegion(t, te, "恢复默认")
	if got := u.shownSettings().CommonRegions; got != nil {
		t.Errorf("after reset: %v", got)
	}
}

// TestCommonRegionsSaved: settings from before the list have none, and the
// list changing never reloads the core.
func TestCommonRegionsSaved(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"language":"zh"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := settings.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := st.Get()
	if old.CommonRegions != nil {
		t.Errorf("old settings: %v", old.CommonRegions)
	}
	if _, err := st.Update(func(s *settings.Settings) { s.CommonRegions = []string{"US", "HK"} }); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	var saved struct {
		CommonRegions []string `json:"commonRegions"`
	}
	if err := json.Unmarshal(b, &saved); err != nil || !slices.Equal(saved.CommonRegions, []string{"US", "HK"}) {
		t.Errorf("saved %v (%v)", saved.CommonRegions, err)
	}
	next := st.Get()
	if !appOnly(old, next) {
		t.Error("the common regions reload the core")
	}
	c := next.Clone()
	c.CommonRegions[0] = "ZZ"
	if next.CommonRegions[0] != "US" {
		t.Error("Clone shares the list")
	}
}
