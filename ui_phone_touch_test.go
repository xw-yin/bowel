package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// phoneShots saves tt's frame as name in BOWEL_PHONE_SHOTS, if it names a
// directory.
func phoneShots(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("BOWEL_PHONE_SHOTS")
	if dir == "" {
		return
	}
	os.MkdirAll(dir, 0o755)
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, tt.Image())
}

// fingerTall fails t if what labeled label in tt is less than a finger
// (ctlTouch) tall.
func fingerTall(t *testing.T, tt *ui.Tester, what, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Errorf("%s: nothing labeled %q: %q", what, label, tt.Texts())
		return
	}
	if r.H < ctlTouch-0.5 {
		t.Errorf("%s (%q) is %v tall, under %d", what, label, r.H, ctlTouch)
	}
}

// TestPhoneTouchTargets: on a phone every chip and small button takes a
// finger (ctlTouch), whatever face it shows: the home's mode and issue
// chips, the route group chips, the activity's errors chip, the search's ×
// and a condition's chip and ×. BOWEL_PHONE_SHOTS names a directory for
// the frames, at 390×844.
func TestPhoneTouchTargets(t *testing.T) {
	// The home: the mode chip and an issue chip.
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Issue = &Issue{Level: "error", Text: "内核没有启动", Short: "内核出错"} })
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.SetInsets(32, 0, 16, 0)
	phoneSettle(tt)
	phoneShots(t, tt, "phone-home")
	for _, m := range []string{"rule", "global", "direct"} {
		fingerTall(t, tt, "mode "+m, panelModeName(m))
	}
	if items := ui.Untrack(u.stateItems); len(items) > 0 {
		label := items[0].short
		if len(items) > 1 {
			label += " +" + itoa(len(items)-1)
		}
		fingerTall(t, tt, "issue chip", "查看状态 · "+label)
	} else {
		t.Error("no issue to show")
	}

	// The routes cell open: its group chips.
	u.phoneOpenCell("routes", "ai")
	phoneSettle(tt)
	phoneShots(t, tt, "phone-routes")
	fingerTall(t, tt, "group chip", "全部")
	fingerTall(t, tt, "back", "返回主控")
	fingerTall(t, tt, "collapse", "收起")
	noUntracked(t, tt)

	// The activity: the errors chip, a search with its ×, a condition.
	ua := actUI(t)
	ua.act.errSeen.Set(0)
	ua.act.q.Set("goo")
	ua.act.conds.Set([]actCond{{Field: "net", Values: []string{"UDP"}}})
	ta := ui.NewTester(ua.view, phoneW, phoneH)
	ta.SetInsets(32, 0, 16, 0)
	phoneSettle(ta)
	phoneShots(t, ta, "phone-activity")
	if ua.act.newErrors() > 0 {
		fingerTall(t, ta, "errors chip", "打开日志，只看错误")
	}
	fingerTall(t, ta, "search ×", "清空搜索")
	for _, s := range ta.Texts() {
		if strings.HasPrefix(s, "去掉 ") {
			fingerTall(t, ta, "condition ×", s)
			return
		}
	}
	t.Errorf("no condition chip: %q", ta.Texts())
}

// TestPhoneFilterTouchTargets: the filter sheet's 只看 / 排除 and 清除这一项
// take a finger, whatever face they show.
func TestPhoneFilterTouchTargets(t *testing.T) {
	open := ui.NewSignal(true)
	tt := phonePart(func(p *pal) {
		phoneFilterSheet(p, open, func() phoneFilterSpec {
			return phoneFilterSpec{
				Title: "筛选提供商",
				Dims: []phoneFilterDim{
					{ID: "st", Title: "状态", Single: true, Default: "all", Opts: []phoneFilterOpt{
						{ID: "all", Label: "全部", Count: 9}, {ID: "up", Label: "可用", Count: 6}, {ID: "down", Label: "不可用", Count: 3}}},
					{ID: "kind", Title: "类型", Exclude: true, Opts: []phoneFilterOpt{
						{ID: "ss", Label: "Shadowsocks", Count: 4}, {ID: "vmess", Label: "VMess", Count: 3}, {ID: "hy2", Label: "Hysteria2", Count: 2}}},
				},
				Cur:   phoneFilterPicks{"kind": {Values: []string{"vmess"}}},
				Count: func(pk phoneFilterPicks) int { return 6 },
				Unit:  " 个",
				Apply: func(phoneFilterPicks) {},
			}
		})
	})
	phoneShots(t, tt, "phone-filter")
	fingerTall(t, tt, "只看选中的", "只看选中的")
	fingerTall(t, tt, "排除选中的", "排除选中的")
	fingerTall(t, tt, "清除这一项", "清除 类型")
	noUntracked(t, tt)
}
