package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/droidvpn"
	"github.com/oboo/moho/internal/routes"
)

// TestRoutesPickApp: with 应用 chosen, the field is a dropdown of the
// applications running and those with connections, these first; presses
// pick several, 添加 adds a rule for each, and what is typed in its box
// narrows the list.
func TestRoutesPickApp(t *testing.T) {
	withAppRules(t, true)
	u := routesFixture(t)
	u.selectGroup("ai")
	u.routes.svc.Set(routes.MineID("ai"))
	u.routes.kind.Set(routes.KindApp)
	icon := image.NewNRGBA(image.Rect(0, 0, 36, 36))
	for i := range icon.Pix {
		icon.Pix[i] = 0xc0
	}
	icon.Set(0, 0, color.Black)
	u.routes.picker = appPicker{
		apps: []appChoice{
			{Name: "Claude.app", Bundle: "/Applications/Claude.app", Conns: 3},
			{Name: "Telegram.exe"},
			{Name: "Zed.app", Bundle: "/Applications/Zed.app"},
		},
		at:    time.Now(),
		icons: map[string]*ui.Bitmap{"/Applications/Claude.app": ui.NewBitmap(icon)},
	}
	claude := displayApp("Claude.app")
	tt := ui.NewTester(u.view, 1060, 2200)
	tt.Advance(time.Second)
	if !hasTextPart(tt, "在下拉里选一个或几个正在运行的应用") {
		t.Errorf("the hint doesn't point at the dropdown: %q", tt.Texts())
	}
	if tt.HasText("有连接的应用") {
		t.Errorf("the apps show before the dropdown opens: %q", tt.Texts())
	}
	if err := tt.Click("选择应用"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	for _, s := range []string{"有连接的应用", "正在运行的应用", claude, "Telegram.exe", displayApp("Zed.app")} {
		if !tt.HasText(s) {
			t.Errorf("no %q: %q", s, tt.Texts())
		}
	}
	shot(t, tt, "routes-pick-app")
	// By the option's own label: the group has a service called Claude too.
	if err := tt.Click("Claude.app，3 个连接"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Telegram.exe"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !slices.Equal(u.routes.apps.Peek(), []string{"Claude.app", "Telegram.exe"}) || !hasTextPart(tt, "添加后：Claude.app、Telegram.exe · 应用") {
		t.Fatalf("after two presses: apps %q, %q", u.routes.apps.Peek(), tt.Texts())
	}
	// The dropdown stays open for more.
	if !tt.HasText(displayApp("Zed.app")) {
		t.Errorf("the dropdown shut after a pick: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	got := u.shownSettings().Rules
	want := []routes.UserRule{{Kind: routes.KindApp, Value: "Claude.app", Route: "ai"}, {Kind: routes.KindApp, Value: "Telegram.exe", Route: "ai"}}
	if !slices.Equal(got, want) {
		t.Fatalf("rules after 添加: %+v", got)
	}
	if len(u.routes.apps.Peek()) != 0 {
		t.Errorf("the picks stay after adding: %q", u.routes.apps)
	}

	// Typing narrows the list; a name no app has is still welcome.
	tt.Advance(100 * time.Millisecond)
	if err := tt.Click("选择应用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	typeInto(t, tt, "新规则", "tele")
	if !tt.HasText("Telegram.exe") || tt.HasText(displayApp("Zed.app")) || tt.HasText("有连接的应用") {
		t.Errorf("typed tele: %q", tt.Texts())
	}
	u.routes.rule.Set("")
	tt.Frame()
	typeInto(t, tt, "新规则", "zz")
	if !hasTextPart(tt, "没有名字含「zz」的应用在运行") || !tt.HasText("使用「zz」") {
		t.Errorf("typed zz: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestPickable: what is typed narrows the applications, without regard to
// case; the name of one shows them all.
func TestPickable(t *testing.T) {
	apps := []appChoice{{Name: "Claude.app"}, {Name: "Telegram.exe"}, {Name: "telegram-desktop"}}
	for typed, want := range map[string]int{"": 3, "TELE": 2, "claude.app": 3, "qq": 0, " clau ": 1} {
		if got := pickable(apps, typed); len(got) != want {
			t.Errorf("%q: %d apps, want %d", typed, len(got), want)
		}
	}
}

// TestRoutesPickAppNone: where there is nothing to pick (no process list
// and no connections), the hint doesn't point at a list below.
func TestRoutesPickAppNone(t *testing.T) {
	withAppRules(t, true)
	u := routesFixture(t)
	u.selectGroup("ai")
	u.routes.svc.Set(routes.MineID("ai"))
	u.routes.kind.Set(routes.KindApp)
	u.routes.picker = appPicker{at: time.Now()}
	tt := ui.NewTester(u.view, 1060, 2200)
	tt.Advance(time.Second)
	if hasTextPart(tt, "在下面点一个正在运行的应用") || !hasTextPart(tt, "写应用或进程的名字") {
		t.Errorf("hint with nothing to pick: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestRoutesAppNoteSafari: a rule for Safari says, before it is added, that
// it leaves Safari's pages out, and offers the WebKit process, which says
// what else it takes.
func TestRoutesAppNoteSafari(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("bundles and the WebKit process are macOS's")
	}
	withAppRules(t, true)
	u := routesFixture(t)
	u.selectGroup("ai")
	u.routes.svc.Set(routes.MineID("ai"))
	u.routes.kind.Set(routes.KindApp)
	u.routes.picker = appPicker{at: time.Now(), apps: []appChoice{{Name: "Safari.app", Bundle: "/Applications/Safari.app"}, {Name: "Zed.app", Bundle: "/Applications/Zed.app"}}}
	tt := ui.NewTester(u.view, 1060, 2200)
	tt.Advance(time.Second)
	if hasTextPart(tt, "WebKit") {
		t.Fatalf("a note before anything is chosen: %q", tt.Texts())
	}
	if err := tt.Click("选择应用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Zed.app"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if hasTextPart(tt, "WebKit") {
		t.Fatalf("a note for an app that connects for itself: %q", tt.Texts())
	}
	if err := tt.Click("Safari.app"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyEscape) // the dropdown shut, to see the note under it
	tt.Advance(time.Second)
	if !hasTextPart(tt, "这条规则管不到网页") {
		t.Fatalf("no word that Safari's rule misses its pages: %q", tt.Texts())
	}
	shot(t, tt, "routes-app-note-safari")
	if err := tt.Click("改用 WebKit 网络进程"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !slices.Equal(u.routes.apps.Peek(), []string{"Zed.app", routes.WebKitProcess}) {
		t.Fatalf("picked %q, want Zed and the WebKit process in Safari's place", u.routes.apps)
	}
	if !hasTextPart(tt, "这条规则会把它们一起管到") || tt.HasText("改用 WebKit 网络进程") {
		t.Errorf("the WebKit process's rule doesn't say what it takes: %q", tt.Texts())
	}
	shot(t, tt, "routes-app-note-webkit")
	noUntracked(t, tt)
}

// TestActivityWebKitMenu: a page in Safari is the WebKit process's
// connection, so 让它走… offers a rule for that process, never one for
// Safari.app that would not match, and says what else the rule takes.
func TestActivityWebKitMenu(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the WebKit process is macOS's")
	}
	withAppRules(t, true)
	u := actUI(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if err := tt.Click("www.bilibili.com:443"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("让它走…"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	m := tt.Menu()
	if !slices.Contains(m, "让 "+routes.WebKitProcess+" 的所有连接走…") || !slices.Contains(m, "Safari 和内嵌网页的应用都算在内") {
		t.Fatalf("the menu doesn't offer the WebKit process with its note: %q", m)
	}
	if slices.ContainsFunc(m, func(s string) bool { return strings.Contains(s, "Safari.app") }) {
		t.Errorf("the menu offers a rule for Safari.app: %q", m)
	}
	shot(t, tt, "activity-route-menu-webkit")
	noUntracked(t, tt)
}

func TestPhoneAppSearch(t *testing.T) {
	withAppRules(t, true)
	old := unaskedFocus
	unaskedFocus = false
	t.Cleanup(func() { unaskedFocus = old })
	u, tt := phoneFixture(t)
	u.phoneAddRuleTo("ai")
	u.routes.kind.Set(routes.KindApp)
	apps := appChoices(nil, []string{"org.example.web"},
		droidvpn.App{Package: "org.example.web", Name: "Browser"},
		droidvpn.App{Package: "org.example.notes", Name: "Notes"})
	u.routes.picker = appPicker{at: time.Now(), apps: apps}
	phoneSettle(tt)
	for _, label := range []string{"选择应用", "新规则"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %s", label)
		}
		at := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
		tt.FingerDown(at)
		tt.Advance(80 * time.Millisecond)
		tt.FingerUp(at)
		phoneSettle(tt)
	}
	tt.SetInsets(32, 0, 300, 0)
	phoneSettle(tt)
	if on, _ := tt.TextInputActive(); !on {
		t.Fatal("app search lost focus with keyboard up")
	}
	if !tt.HasText("Browser") || !tt.HasText("Notes") {
		t.Fatal("missing launcher labels")
	}
	tt.Type("BRO")
	phoneSettle(tt)
	if !tt.HasText("org.example.web") || tt.HasText("Notes") {
		t.Fatal("search did not filter apps")
	}
	if err := tt.Click("Browser · org.example.web，1 个连接"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	tt.SetInsets(32, 0, 16, 0)
	phoneSettle(tt)
	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	got := u.shownSettings().Rules
	if len(got) != 1 || got[0].Mihomo() != "PROCESS-NAME,org.example.web" {
		t.Fatalf("saved rules: %+v", got)
	}
}

// TestAndroidAppIcons: an app on Android's launcher has its package's icon
// in the picker, read once; one only known by its connections, or whose
// icon can't be read, keeps its initial (#551).
func TestAndroidAppIcons(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 54, 54))
	for i := range img.Pix {
		img.Pix[i] = 0xc0
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	var asked []string
	old := androidAppIcon
	t.Cleanup(func() { androidAppIcon = old })
	androidAppIcon = func(pkg string, px int) []byte {
		asked = append(asked, pkg)
		if pkg == "com.example.broken" {
			return nil
		}
		return buf.Bytes()
	}
	apps := []appChoice{
		{Name: "com.android.vending", Label: "Play Store"},
		{Name: "com.example.broken", Label: "Broken"},
		{Name: "com.example.service", Conns: 2},
	}
	tried := map[string]bool{}
	icons := appIcons(apps, tried)
	if len(icons) != 1 || icons["com.android.vending"] == nil {
		t.Fatalf("icons of %v", icons)
	}
	if again := appIcons(apps, tried); len(again) != 0 || !slices.Equal(asked, []string{"com.android.vending", "com.example.broken"}) {
		t.Errorf("read %q, then %v", asked, again)
	}

	withAppRules(t, true)
	u := routesFixture(t)
	u.appsListed(apps, tried, icons)
	if pk := &u.routes.picker; pk.icons[apps[0].iconKey()] == nil || pk.icons[apps[1].iconKey()] != nil || pk.icons[apps[2].iconKey()] != nil {
		t.Errorf("picker has %v", pk.icons)
	}
}
