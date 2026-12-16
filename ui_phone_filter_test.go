package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestPhoneFilterSheet: the shared filter sheet on its own — one section
// open at a time, a checkbox row a tap, 排除, the count of the draft, 重置,
// and 确定 handing the picks over; dragged away, nothing is applied.
func TestPhoneFilterSheet(t *testing.T) {
	open := ui.NewSignal(true)
	applied := phoneFilterPicks{"st": {Values: []string{"up"}}}
	var counted phoneFilterPicks
	view := func() {
		p := windowPal(palette())
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper)).Children(func() {
			// The spec is read as the sheet opens: Cur is what was applied then.
			phoneFilterSheet(p, open, func() phoneFilterSpec {
				return phoneFilterSpec{
					Title: "筛选提供商",
					Dims: []phoneFilterDim{
						{ID: "st", Title: "状态", Single: true, Default: "all", Opts: []phoneFilterOpt{
							{ID: "all", Label: "全部", Count: 9}, {ID: "up", Label: "可用", Count: 6}, {ID: "down", Label: "不可用", Count: 3}}},
						{ID: "kind", Title: "类型", Exclude: true, Opts: []phoneFilterOpt{
							{ID: "ss", Label: "Shadowsocks", Count: 4}, {ID: "vmess", Label: "VMess", Count: 3}, {ID: "hy2", Label: "Hysteria2", Count: 2}}},
					},
					Cur:   applied,
					Count: func(pk phoneFilterPicks) int { counted = pk; return 6 - len(pk["kind"].Values) },
					Unit:  " 个",
					Apply: func(pk phoneFilterPicks) { applied = pk },
				}
			})
		})
	}
	tt := ui.NewTester(view, 360, 780)
	phoneSettle(tt)
	// 状态 has a choice, so it is the one open; 类型 is closed.
	for _, want := range []string{"状态", "可用", "不可用", "类型 · 全部", "确定（6 个）"} {
		if !hasTextPart(tt, want) {
			t.Errorf("lacks %q: %q", want, tt.Texts())
		}
	}
	if hasTextPart(tt, "VMess") {
		t.Errorf("类型 is open with 状态: %q", tt.Texts())
	}
	// Rows are 44 tall at least.
	if r, ok := tt.Find("不可用"); !ok || r.H < 1 {
		t.Fatalf("no row 不可用")
	}
	if err := tt.Click("类型 · 全部"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if hasTextPart(tt, "不可用") || !hasTextPart(tt, "VMess") {
		t.Errorf("类型 did not open alone: %q", tt.Texts())
	}
	// The sheet keeps the height it opened at (mobile.Sheet's detents hold
	// while it is up): 类型 is taller than 状态, and its last row scrolls in.
	if r, ok := tt.Find("VMess"); ok {
		tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y}, 0, 200)
		phoneSettle(tt)
	}
	for _, s := range []string{"VMess", "Hysteria2"} {
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
	}
	tt.Frame()
	if !hasTextPart(tt, "已选 2") || !hasTextPart(tt, "确定（4 个）") || !slices.Equal(counted["kind"].Values, []string{"vmess", "hy2"}) {
		t.Errorf("two chosen: %q counted %v", tt.Texts(), counted)
	}
	if r, ok := tt.Find("VMess"); ok {
		if row, ok2 := tt.Find("Shadowsocks"); ok2 && row.Y-r.Y < 0 && r.Y-row.Y < 44 {
			t.Errorf("rows closer than 44: %v %v", row, r)
		}
	}
	if err := tt.Click("排除选中的"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !hasTextPart(tt, "排除 2") {
		t.Errorf("排除: %q", tt.Texts())
	}
	phoneSettle(tt)
	shot(t, tt, "phone-filter-sheet")
	if err := tt.Click("确定"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if open.Peek() || !applied["kind"].Exclude || len(applied["kind"].Values) != 2 || applied.One("st", "all") != "up" {
		t.Errorf("确定: open %v applied %v", open.Peek(), applied)
	}
	// Opened again, the draft starts from what is applied; 重置 empties
	// it; closed without 确定, nothing is applied.
	open.Set(true)
	phoneSettle(tt)
	if !hasTextPart(tt, "排除 2") {
		t.Errorf("reopened without the applied picks: %q", tt.Texts())
	}
	if err := tt.Click("重置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !hasTextPart(tt, "状态 · 全部") && !hasTextPart(tt, "全部") {
		t.Errorf("重置: %q", tt.Texts())
	}
	open.Set(false)
	phoneSettle(tt)
	if len(applied["kind"].Values) != 2 {
		t.Errorf("closing applied the reset: %v", applied)
	}
	noUntracked(t, tt)
}

// TestPhoneFilterSheetFits: the sheet is as tall as what it holds as it
// opens — the providers' one section of five states well under the
// window, the activity's sections taller — and it never passes
// phoneSheetMax. A section opened or closed while it is up scrolls in it:
// MyGo's sheet keeps its height while it shows (phoneFilterSheet).
func TestPhoneFilterSheetFits(t *testing.T) {
	const W, H = 390, 800
	open := ui.NewSignal(true)
	sel := ui.NewSignalFunc(map[string]bool{}, nil)
	opts := []provOpt{{key: "ok", word: "可用", count: 12}, {key: "slow", word: "慢", count: 3}, {key: "down", word: "不可用", count: 2}, {key: "unk", word: "未测", count: 5}, {key: "off", word: "已停用", count: 1}}
	view := func() {
		p := windowPal(palette())
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper)).Children(func() {
			provMultiSheet(p, "status", open, sel, func() []provOpt { return opts })
		})
	}
	tt := ui.NewTester(view, W, H)
	phoneSettle(tt)
	shot(t, tt, "phone-filter-fit-providers")
	title, ok := tt.Find("筛选节点")
	if !ok {
		t.Fatalf("no sheet: %q", tt.Texts())
	}
	// Grabber, title, a head, five rows, the foot: about 17+46+52+5*44+10+12+64.
	sheetH := H - (title.Y - 20)
	if sheetH > 480 || sheetH < 380 {
		t.Errorf("the providers' sheet is %v tall, want it to fit its five rows (about 430)", sheetH)
	}
	reset, _ := tt.Find("重置")
	if reset.Y+reset.H > H {
		t.Errorf("重置 at %v is under the window", reset)
	}

	// The activity's, with 状态 open, under the most it may be.
	u := actUI(t)
	at := ui.NewTester(u.view, W, H)
	phoneSettle(at)
	if err := at.Click("筛选"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(at)
	top := func() float32 { r, _ := at.Find("状态 · 活跃"); return r.Y }
	shot(t, at, "phone-filter-fit-activity")
	y0 := top()
	if y0 < 40 {
		t.Errorf("the activity's sheet is at %v, the most it may be", y0)
	}
	// 状态 closed, every section closed: the sheet stays where it is.
	if err := at.Click("状态 · 活跃"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(at)
	if y1 := top(); y1 != y0 {
		t.Errorf("a section closed moved the sheet: %v then %v", y0, y1)
	}
	shot(t, at, "phone-filter-fit-activity-net")
	noUntracked(t, tt)
	noUntracked(t, at)
}
