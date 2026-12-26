package cli

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

func TestParseKeys(t *testing.T) {
	got := parseKeys([]byte("j\x1b[A\x1b[B\x1b[5~\x1b[Z\r\t\x7f\x03香\x1b"))
	want := []string{"rune:j", "up", "down", "pgup", "backtab", "enter", "tab", "backspace", "ctrl-c", "rune:香", "esc"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i, k := range got {
		s := k.name
		if k.name == "rune" {
			s += ":" + string(k.r)
		}
		if s != want[i] {
			t.Errorf("key %d: %s, want %s", i, s, want[i])
		}
	}
}

func TestClip(t *testing.T) {
	if got := clip("abcdef", 4); got != "abc…" {
		t.Errorf("%q", got)
	}
	if got := clip("香港节点", 5); got != "香港…" || visWidth(got) > 5 {
		t.Errorf("%q", got)
	}
	colored := "\x1b[32mgreen text\x1b[0m"
	if got := clip(colored, 6); visWidth(got) != 6 || !strings.HasSuffix(got, "\x1b[0m") || stripANSI(got) != "green…" {
		t.Errorf("%q", got)
	}
	if got := clip(colored, 40); got != colored {
		t.Errorf("%q", got)
	}
}

// screen is a tui on a fake bowel, in English, 100 by 24.
func screen(t *testing.T) (*tui, *[]string) {
	t.Helper()
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("zh") })
	mode := "rule"
	language := "en"
	socket, calls := fake(t, map[string]func(map[string]any) (any, error){
		"get_status": func(map[string]any) (any, error) {
			st := map[string]any{}
			for k, v := range statusJSON {
				st[k] = v
			}
			st["mode"] = mode
			return st, nil
		},
		"set_mode": func(a map[string]any) (any, error) { mode = a["mode"].(string); return "ok", nil },
		"list_nodes": func(map[string]any) (any, error) {
			return map[string]any{"current": "hk1", "providers": map[string]string{"p1": "Sub"}, "nodes": []any{
				map[string]any{"name": "hk1", "label": "🇭🇰 香港 01", "provider": "p1", "type": "ss", "delayMs": 45},
				map[string]any{"name": "jp", "label": "JP-Tokyo-02", "provider": "p1", "type": "vmess", "delayMs": 800},
			}}, nil
		},
		"select_node": func(map[string]any) (any, error) { return "ok", nil },
		"list_connections": func(map[string]any) (any, error) {
			return map[string]any{"total": 1, "connections": []any{map[string]any{"id": "c1", "app": "curl", "host": "example.com", "port": 443,
				"route": "g1", "routeName": "🎞Netflix", "rule": "RuleSet", "payload": "netflix", "ruleName": "RuleSet(Netflix)",
				"node": "香港 01", "status": "active", "start": time.Unix(1700000000, 0)}}}, nil
		},
		"tail_logs": func(a map[string]any) (any, error) {
			if a["after"].(float64) > 0 {
				return map[string]any{"logs": []any{}, "last": 2}, nil
			}
			return map[string]any{"last": 2, "logs": []any{
				map[string]any{"seq": 1, "level": "info", "text": "started", "time": time.Unix(1700000000, 0)},
				map[string]any{"seq": 2, "level": "error", "text": "dial failed", "time": time.Unix(1700000001, 0)},
			}}, nil
		},
		"list_rules": func(map[string]any) (any, error) {
			return map[string]any{"rules": []any{map[string]any{"kind": "suffix", "value": "example.org", "route": "direct", "matches": "example.org and subdomains"}}}, nil
		},
		"remove_rule":    func(map[string]any) (any, error) { return map[string]any{}, nil },
		"add_rule":       func(map[string]any) (any, error) { return map[string]any{}, nil },
		"list_providers": func(map[string]any) (any, error) { return map[string]any{"providers": []any{}}, nil },
		"provider_add":   func(map[string]any) (any, error) { return map[string]any{}, nil },
		"set_takeover":   func(map[string]any) (any, error) { return map[string]any{}, nil },
		"set_gateway":    func(map[string]any) (any, error) { return map[string]any{}, nil },
		"get_settings": func(map[string]any) (any, error) {
			return map[string]any{"settings": map[string]any{"language": language, "logLevel": "info", "mixedPort": 7899, "allowLan": false, "mcpPolicy": "ask", "mode": "rule"},
				"editable": []string{"mixedPort", "logLevel", "allowLan"}, "choices": map[string][]string{"language": i18n.Languages, "logLevel": {"debug", "info"}, "mcpPolicy": {"ask", "allow", "deny"}}}, nil
		},
		"update_settings": func(a map[string]any) (any, error) {
			if changes, ok := a["changes"].(map[string]any); ok {
				if v, ok := changes["language"].(string); ok {
					language = v
				}
			}
			return map[string]any{"changed": []string{"x"}}, nil
		},
	})
	c := &Ctx{env: Env{Socket: socket, Getenv: func(string) string { return "" }}, flags: map[string]string{}}
	t.Cleanup(func() {
		if c.cl != nil {
			c.cl.close()
		}
	})
	ui := &tui{c: c, w: 100, h: 24}
	ui.poll(true)
	return ui, calls
}

func keys(ui *tui, s string) {
	for _, k := range parseKeys([]byte(s)) {
		ui.handle(k)
	}
}

func text(ui *tui) string { return strings.Join(ui.view(), "\n") }

func footerText(ui *tui) string {
	text, _ := ui.footer()
	return text
}

// TestTUIPages: each page shows what bowel answered, in a screen of the
// terminal's size.
func TestTUIPages(t *testing.T) {
	ui, _ := screen(t)
	lines := ui.view()
	if len(lines) != ui.h {
		t.Fatalf("%d lines for %d rows", len(lines), ui.h)
	}
	for i, l := range lines {
		if visWidth(l) > ui.w {
			t.Errorf("line %d is %d wide: %q", i, visWidth(l), l)
		}
	}
	for _, want := range []string{"Bowel", "● Node down", "1 Overview", "6 Settings", "●  Takeover", "●  System proxy", "○  TUN", "Allow LAN",
		"No subscription yet", "Press a to add one", "🇭🇰 香港 01 (Auto)", "[⏎] Toggle / choose node   [a] Add subscription   [m] Mode   [?] Help   [q] Quit"} {
		if !strings.Contains(text(ui), want) {
			t.Errorf("the overview lacks %q:\n%s", want, text(ui))
		}
	}
	keys(ui, "2")
	if s := text(ui); !strings.Contains(s, "curl") || !strings.Contains(s, "example.com:443") || !strings.Contains(s, "[/] Filter") ||
		!strings.Contains(s, "RuleSet(Netflix)") || !strings.Contains(s, "🎞Netflix") || strings.Contains(s, "g1") {
		t.Errorf("connections:\n%s", s)
	}
	keys(ui, "\t")
	if s := text(ui); !strings.Contains(s, "dial failed") || !strings.Contains(s, "started") || !strings.Contains(s, "Level: all") {
		t.Errorf("logs:\n%s", s)
	}
	keys(ui, "vv") // info, then warning and worse
	if s := text(ui); strings.Contains(s, "started") || !strings.Contains(s, "dial failed") || !strings.Contains(s, "Level: warning") {
		t.Errorf("logs by level:\n%s", s)
	}
	keys(ui, "4")
	if s := text(ui); !strings.Contains(s, "example.org") || !strings.Contains(s, "[a] Add   [d] Remove") {
		t.Errorf("rules:\n%s", s)
	}
	keys(ui, "5")
	if s := text(ui); !strings.Contains(s, "No Providers yet") || !strings.Contains(s, "[a] Add   [?] Help   [q] Quit") || strings.Contains(s, "Update") {
		t.Errorf("providers:\n%s", s)
	}
	keys(ui, "6")
	if s := text(ui); !strings.Contains(s, "Allow LAN connections") || !strings.Contains(s, "Log level") ||
		!strings.Contains(s, "When an agent makes a change") || !strings.Contains(s, "false") ||
		!strings.Contains(s, "debug | info") || strings.Contains(s, "\n mode ") {
		t.Errorf("settings:\n%s", s)
	}
	keys(ui, "5?")
	if s := text(ui); !strings.Contains(s, "Keys") || !strings.Contains(s, "asks Y/n first") ||
		!strings.Contains(s, "Providers         [a] Add   [u] Update   [U] Update all   [e] On/off   [d] Remove") || !strings.Contains(s, "Choosing a node   [⏎] Use this node") {
		t.Errorf("help:\n%s", s)
	}
	keys(ui, "x\x1b[Z") // any key leaves the help; back a page
	if ui.help || ui.tab != tabRules {
		t.Errorf("after help: help %v, tab %d", ui.help, ui.tab)
	}
	// A narrow terminal keeps whole hints, help and quit among them.
	ui.tab, ui.w = tabHome, 60
	if bar := ui.view()[ui.h-1]; visWidth(bar) > 60 || strings.Contains(bar, "…") || !strings.Contains(bar, "[q] Quit") || !strings.Contains(bar, "[⏎]") {
		t.Errorf("a narrow key bar: %q", bar)
	}
	ui.tab = tabRules
	// Small terminals say so instead of drawing nonsense.
	ui.w, ui.h = 10, 5
	if s := text(ui); !strings.Contains(s, "too small") {
		t.Errorf("a small window: %q", s)
	}
	// Colors only when they are on.
	ui.w, ui.h = 100, 24
	if strings.Contains(text(ui), "\x1b[") {
		t.Errorf("colors that are off")
	}
	ui.c.color = true
	keys(ui, "1")
	// The name is on the theme color: the nearest of 256, or the color
	// itself where the terminal has them all; without one it is bold.
	ui.set.Settings = map[string]json.RawMessage{"accent": json.RawMessage(`"#DDFB4C"`)}
	if h := ui.view()[0]; !strings.Contains(h, "\x1b[1;30;48;5;191m Bowel \x1b[0m") {
		t.Errorf("the name: %q", h)
	}
	ui.c.env.Getenv = func(k string) string { return map[string]string{"COLORTERM": "truecolor"}[k] }
	if h := ui.view()[0]; !strings.Contains(h, "\x1b[1;30;48;2;221;251;76m Bowel \x1b[0m") {
		t.Errorf("the name in true color: %q", h)
	}
	ui.set.Settings["accent"] = json.RawMessage(`"ink"`)
	if h := ui.view()[0]; !strings.Contains(h, "\x1b[1mBowel\x1b[0m") {
		t.Errorf("the name without a theme color: %q", h)
	}
	if s := text(ui); !strings.Contains(s, "\x1b[33m● Node down") || !strings.Contains(s, "\x1b[1m▌\x1b[0m\x1b[7m●") ||
		!strings.Contains(s, "\x1b[38;5;243m") ||
		strings.Contains(s, "\x1b[90m") || strings.Contains(s, "48;5;237") || strings.Contains(s, "48;5;240") {
		t.Errorf("no colors or no chosen row:\n%q", s)
	}
}

// TestTUISettingTextsCoverEditableSettings: the table follows the JSON shape
// of Settings, including the embedded core.Options and fields omitted when
// empty, rather than the keys a particular saved file happens to have.
func TestTUISettingTextsCoverEditableSettings(t *testing.T) {
	var keys []string
	var walk func(reflect.Type)
	walk = func(typ reflect.Type) {
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if f.Anonymous {
				walk(f.Type)
				continue
			}
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name != "" && name != "-" {
				keys = append(keys, name)
			}
		}
	}
	walk(reflect.TypeOf(settings.Settings{}))

	// app_mcp.go's backend list, kept here because the CLI is a client of
	// the tool and cannot import the app package.
	notEditable := map[string]bool{
		"mcpPolicy": true, "rules": true, "mode": true, "systemProxy": true,
		"tun": true, "paused": true, "importedRouting": true,
	}
	want := map[string]bool{}
	for _, key := range keys {
		if !notEditable[key] {
			want[key] = true
		}
	}
	want["mcpPolicy"] = true // the TUI offers the policy even though update_settings excludes it
	for key := range want {
		s, ok := settingTexts[key]
		if !ok {
			t.Errorf("no setting text for %s", key)
			continue
		}
		if s.name.zh == "" || s.name.en == "" || s.about.zh == "" || s.about.en == "" {
			t.Errorf("incomplete setting text for %s: %+v", key, s)
		}
	}
	for key := range settingTexts {
		if !want[key] {
			t.Errorf("setting text for non-editable key %s", key)
		}
	}
}

// TestTUISettingsTableAndFooter keeps the localized row name separate from
// the raw key and description shown only for the selected row.
func TestTUISettingsTableAndFooter(t *testing.T) {
	ui, _ := screen(t)
	ui.tab = tabSettings
	body := strings.Join(ui.pageLines(ui.h-6), "\n")
	for _, want := range []string{"Allow LAN connections", "Log level", "When an agent makes a change", "Mixed port", "false", "debug | info", "ask | allow | deny"} {
		if !strings.Contains(body, want) {
			t.Errorf("the settings table lacks %q:\n%s", want, body)
		}
	}
	for _, raw := range []string{"allowLan", "logLevel", "mcpPolicy", "mixedPort", "Devices on the same network"} {
		if strings.Contains(body, raw) {
			t.Errorf("the settings table shows %q:\n%s", raw, body)
		}
	}
	if got, want := strings.TrimSpace(footerText(ui)), "allowLan · Devices on the same network can use Bowel as their proxy"; got != want {
		t.Errorf("selected detail = %q, want %q", got, want)
	}

	keys(ui, "j")
	if ui.sel[tabSettings] != 1 {
		t.Fatalf("selection = %d, want 1", ui.sel[tabSettings])
	}
	if got, want := strings.TrimSpace(footerText(ui)), "logLevel · How detailed the core's log on the Log page is"; got != want {
		t.Errorf("after moving: %q, want %q", got, want)
	}
	keys(ui, "j")
	if got, want := strings.TrimSpace(footerText(ui)), "mcpPolicy · Reading is always allowed; a change asks you first, goes through, or is refused"; got != want {
		t.Errorf("after moving again: %q, want %q", got, want)
	}
	keys(ui, "k")
	if got, want := strings.TrimSpace(footerText(ui)), "logLevel · How detailed the core's log on the Log page is"; got != want {
		t.Errorf("after moving back: %q, want %q", got, want)
	}
}

func TestTUISettingsFallbacks(t *testing.T) {
	ui, _ := screen(t)
	ui.tab = tabSettings
	ui.setKeys = []string{"futureSetting"}
	ui.set.Settings = map[string]json.RawMessage{"futureSetting": json.RawMessage(`"raw"`)}
	ui.set.Choices = nil
	ui.sel[tabSettings] = 0
	body := strings.Join(ui.pageLines(ui.h-6), "\n")
	if !strings.Contains(body, "futureSetting") || !strings.Contains(body, "raw") {
		t.Errorf("an unknown key is not shown raw:\n%s", body)
	}
	if got := strings.TrimSpace(footerText(ui)); got != "futureSetting" {
		t.Errorf("unknown detail = %q", got)
	}
	ui.editSetting()
	if ui.input == nil || ui.input.label != "futureSetting" {
		t.Errorf("unknown editor label = %+v", ui.input)
	}

	ui.input = nil
	ui.setKeys = nil
	if got := footerText(ui); got != "" {
		t.Errorf("empty settings footer = %q", got)
	}
	ui.editSetting() // no row: nothing to edit
	ui.setKeys = []string{"mixedPort"}
	ui.sel[tabSettings] = 2
	if got := footerText(ui); got != "" {
		t.Errorf("out-of-range footer = %q", got)
	}
}

func TestTUISettingsFooterPriority(t *testing.T) {
	ui, _ := screen(t)
	ui.tab = tabSettings
	detail := ui.selectedSettingDetail()
	tests := []struct {
		name  string
		set   func()
		want  string
		empty bool
	}{
		{"help", func() { ui.help = true }, "", true},
		{"chooser", func() { ui.choose = &chooser{} }, "", true},
		{"picker", func() { ui.pick = &picker{} }, "", true},
		{"input", func() { ui.input = &prompt{label: "Typing"} }, "Typing", false},
		{"confirmation", func() { ui.confirm = &ask{msg: "Confirm"} }, "Confirm", false},
		{"busy", func() { ui.busy = "Working" }, "Working", false},
		{"success", func() { ui.msg, ui.msgErr, ui.msgAt = "Done", false, time.Now() }, "Done", false},
		{"error", func() { ui.msg, ui.msgErr, ui.msgAt = "Failed", true, time.Now() }, "Failed", false},
		{"old message", func() { ui.msg, ui.msgErr, ui.msgAt = "Old", false, time.Now().Add(-7*time.Second) }, detail, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ui.help, ui.choose, ui.pick, ui.input, ui.confirm, ui.busy = false, nil, nil, nil, nil, ""
			ui.msg, ui.msgErr, ui.msgAt = "", false, time.Time{}
			tc.set()
			got, isDetail := ui.footer()
			got = strings.TrimSpace(got)
			if tc.empty && got != "" || !tc.empty && !strings.Contains(got, tc.want) {
				t.Errorf("footer = %q, want %q (empty %v)", got, tc.want, tc.empty)
			}
			if !tc.empty && strings.Contains(got, detail) && tc.want != detail {
				t.Errorf("footer showed the setting detail below a %s message: %q", tc.name, got)
			}
			if wantDetail := tc.name == "old message"; isDetail != wantDetail {
				t.Errorf("footer detail flag = %v, want %v", isDetail, wantDetail)
			}
		})
	}
	ui.help, ui.choose, ui.pick, ui.input, ui.confirm, ui.busy = false, nil, nil, nil, nil, ""
	ui.msg, ui.msgErr, ui.msgAt = "", false, time.Time{}
	ui.tab = tabHome
	if got := footerText(ui); got != "" {
		t.Errorf("non-settings footer = %q", got)
	}
}

func TestTUISettingsDetailDivider(t *testing.T) {
	ui, _ := screen(t)
	ui.tab = tabSettings
	lines := ui.view()
	if len(lines) != ui.h {
		t.Fatalf("settings view has %d lines, want %d", len(lines), ui.h)
	}
	divider := lines[3]
	if lines[ui.h-3] != divider || !strings.Contains(lines[ui.h-2], "allowLan ·") {
		t.Errorf("the selected-setting detail has no matching divider:\n%s", strings.Join(lines, "\n"))
	}
	if got := strings.Count(strings.Join(lines, "\n"), divider); got != 2 {
		t.Errorf("the settings view has %d dividers, want 2", got)
	}

	for _, tc := range []struct {
		name string
		set  func()
	}{
		{"other tab", func() { ui.tab = tabHome }},
		{"help", func() { ui.help = true }},
		{"chooser", func() { ui.choose = &chooser{} }},
		{"picker", func() { ui.pick = &picker{} }},
		{"input", func() { ui.input = &prompt{label: "Typing"} }},
		{"confirmation", func() { ui.confirm = &ask{msg: "Confirm"} }},
		{"busy", func() { ui.busy = "Working" }},
		{"success message", func() { ui.msg, ui.msgErr, ui.msgAt = "Done", false, time.Now() }},
		{"error message", func() { ui.msg, ui.msgErr, ui.msgAt = "Failed", true, time.Now() }},
		{"empty settings", func() { ui.setKeys = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ui.tab = tabSettings
			ui.help, ui.choose, ui.pick, ui.input, ui.confirm, ui.busy = false, nil, nil, nil, nil, ""
			ui.msg, ui.msgErr, ui.msgAt = "", false, time.Time{}
			ui.setKeys = []string{"allowLan", "logLevel", "mcpPolicy", "mixedPort"}
			tc.set()
			lines := ui.view()
			if len(lines) != ui.h {
				t.Errorf("view has %d lines, want %d", len(lines), ui.h)
			}
			if got := strings.Count(strings.Join(lines, "\n"), lines[3]); got != 1 {
				t.Errorf("view has %d dividers, want only the tabs/body divider", got)
			}
		})
	}
}

func TestTUISettingsDetailDividerHeight(t *testing.T) {
	for _, tc := range []struct {
		height      int
		wantDivider bool
	}{
		{8, false},
		{9, true},
	} {
		t.Run(fmt.Sprintf("%d lines", tc.height), func(t *testing.T) {
			ui, _ := screen(t)
			ui.tab, ui.h = tabSettings, tc.height
			ui.sel[tabSettings] = 2 // mcpPolicy, so the one-row body must scroll to it
			lines := ui.view()
			if len(lines) != tc.height {
				t.Fatalf("view has %d lines, want %d", len(lines), tc.height)
			}
			body := strings.Join(lines[4:tc.height-2], "\n")
			if !strings.Contains(body, "Setting") || !strings.Contains(body, "When an agent makes a change") {
				t.Errorf("the table header or selected row is missing:\n%s", body)
			}
			if !strings.Contains(lines[tc.height-2], "mcpPolicy ·") {
				t.Errorf("the selected-setting detail is missing: %q", lines[tc.height-2])
			}
			divider := lines[3]
			wantCount := 1
			if tc.wantDivider {
				wantCount = 2
				if lines[tc.height-3] != divider {
					t.Errorf("the detail divider is missing:\n%s", strings.Join(lines, "\n"))
				}
			} else if lines[tc.height-3] == divider {
				t.Errorf("the 8-line view spent a body line on the divider:\n%s", strings.Join(lines, "\n"))
			}
			if got := strings.Count(strings.Join(lines, "\n"), divider); got != wantCount {
				t.Errorf("view has %d dividers, want %d", got, wantCount)
			}
		})
	}
}

func TestTUISettingsNarrowChinese(t *testing.T) {
	ui, _ := screen(t)
	i18n.Set("zh-Hant")
	ui.tab, ui.w = tabSettings, 36
	for i, line := range ui.view() {
		if got := visWidth(line); got > ui.w {
			t.Errorf("line %d is %d columns wide: %q", i, got, line)
		}
	}
	body := strings.Join(ui.pageLines(ui.h-6), "\n")
	for _, want := range []string{"允許", "…", "false", "debug | inf", "ask | allow"} {
		if !strings.Contains(body, want) {
			t.Errorf("the narrow settings table lacks %q:\n%s", want, body)
		}
	}
}

func TestTUISettingsColumnBudgets(t *testing.T) {
	longValue := "https://example.com/" + strings.Repeat("long-path/", 20)
	raw, _ := json.Marshal(longValue)
	for _, tc := range []struct {
		name    string
		width   int
		want    []string
		notWant []string
	}{
		{
			name:  "80 columns",
			width: 80,
			want:  []string{"Skin", "Log level", "Test URL", "Allow LAN connections", "paper | broadsheet", "https://example."},
			notWant: []string{
				longValue,
			},
		},
		{
			name:  "36 columns",
			width: 36,
			want:  []string{"Allow LAN", "https", "paper | bro"},
			notWant: []string{
				longValue,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ui, calls := screen(t)
			ui.tab, ui.w = tabSettings, tc.width
			ui.setKeys = []string{"skin", "logLevel", "testUrl", "allowLan"}
			ui.set.Settings = map[string]json.RawMessage{
				"skin":     json.RawMessage(`"paper"`),
				"logLevel": json.RawMessage(`"info"`),
				"testUrl":  raw,
				"allowLan": json.RawMessage(`false`),
			}
			ui.set.Choices = map[string][]string{"skin": {"paper", "broadsheet", "neon"}, "logLevel": {"debug", "info"}}
			ui.sel[tabSettings] = 0
			body := strings.Join(ui.pageLines(ui.h-6), "\n")
			for _, want := range tc.want {
				if !strings.Contains(body, want) {
					t.Errorf("the %d-column table lacks %q:\n%s", tc.width, want, body)
				}
			}
			for _, unwanted := range tc.notWant {
				if strings.Contains(body, unwanted) {
					t.Errorf("the %d-column table shows the full long value", tc.width)
				}
			}
			for i, line := range ui.view() {
				if got := visWidth(line); got > tc.width {
					t.Errorf("line %d is %d columns wide: %q", i, got, line)
				}
			}
			if got := plain(ui.set.Settings["testUrl"]); got != longValue {
				t.Errorf("rendering changed the raw value: %q", got)
			}
			if tc.width == 80 {
				ui.sel[tabSettings] = 2 // testUrl
				ui.editSetting()
				if ui.input == nil || string(ui.input.buf) != longValue {
					t.Fatalf("the editor did not receive the full raw value: %+v", ui.input)
				}
				keys(ui, "\r")
				wantCall := `update_settings {"changes":{"testUrl":` + string(raw) + `}}`
				if !slices.Contains(*calls, wantCall) {
					t.Errorf("the submission did not use the full raw value: %v", *calls)
				}
			}
		})
	}
}

func TestTUISettingDescriptions(t *testing.T) {
	defer i18n.Set("zh")
	for _, tc := range []struct {
		lang, key, want string
	}{
		{"zh", "defaultNameservers", "用于解析上游 DNS 服务器域名的 IP 地址"},
		{"zh", "useHosts", "优先查询自定义 Hosts 记录"},
		{"en", "defaultNameservers", "IP addresses used to resolve the upstream DNS servers’ names"},
		{"en", "useHosts", "Look up custom Hosts records first"},
		{"ja", "defaultNameservers", "上流 DNS サーバーのドメイン名を解決する IP アドレス"},
		{"ja", "useHosts", "カスタム Hosts レコードを先に検索"},
		{"zh-Hant", "defaultNameservers", "用於解析上游 DNS 伺服器網域的 IP 位址"},
		{"zh-Hant", "useHosts", "優先查詢自訂 Hosts 記錄"},
	} {
		i18n.Set(tc.lang)
		if got := settingAbout(tc.key); got != tc.want {
			t.Errorf("%s %s description = %q, want %q", tc.lang, tc.key, got, tc.want)
		}
	}
}

func TestTUISettingsNoColor(t *testing.T) {
	ui, _ := screen(t)
	ui.tab = tabSettings
	ui.c.color = false
	ui.c.env.Getenv = func(key string) string {
		if key == "NO_COLOR" {
			return "1"
		}
		return ""
	}
	s := text(ui)
	if strings.Contains(s, "\x1b[") {
		t.Errorf("NO_COLOR still has escape sequences:\n%q", s)
	}
	if !strings.Contains(s, "Allow LAN connections") || !strings.Contains(s, "false") || !strings.Contains(s, "debug | info") {
		t.Errorf("NO_COLOR lost the settings text:\n%s", s)
	}
}

func TestTUISettingsLiveLanguageSwitch(t *testing.T) {
	ui, calls := screen(t)
	ui.tab = tabSettings
	ui.setKeys = []string{"language"}
	ui.sel[tabSettings] = 0
	keys(ui, "\r")
	if ui.choose == nil || ui.choose.title != "Language (language)" {
		t.Fatalf("the language chooser: %+v\n%s", ui.choose, text(ui))
	}
	if !slices.Equal(ui.choose.options, i18n.Languages) || !strings.Contains(strings.Join(ui.choose.labels, "\n"), "繁體中文") ||
		!strings.Contains(strings.Join(ui.choose.labels, "\n"), "zh-Hant") {
		t.Errorf("the language chooser changed its raw options: %+v", ui.choose)
	}
	keys(ui, "k\r") // English -> Traditional Chinese
	if i18n.Lang() != "zh-Hant" {
		t.Errorf("language = %s, want zh-Hant", i18n.Lang())
	}
	if !slices.Contains(*calls, `update_settings {"changes":{"language":"zh-Hant"}}`) {
		t.Errorf("the language update did not use the raw key and value: %v", *calls)
	}
	if got := footerText(ui); !strings.Contains(got, "✓ language → zh-Hant") {
		t.Errorf("the recent success did not keep footer priority: %q", got)
	}
	ui.msg = "" // after the message, the selected row's detail returns
	// The fake tool has reloaded the page; show its language row in the new
	// interface language without another round trip.
	ui.setKeys = []string{"language"}
	ui.sel[tabSettings] = 0
	body := strings.Join(ui.pageLines(ui.h-6), "\n")
	if !strings.Contains(body, "語言") {
		t.Errorf("the table did not switch language live:\n%s", body)
	}
	if got, want := strings.TrimSpace(footerText(ui)), "language · 介面使用的語言"; got != want {
		t.Errorf("detail after the language switch = %q, want %q", got, want)
	}
}

func TestTUISettingEditorsKeepRawValues(t *testing.T) {
	ui, calls := screen(t)
	ui.tab = tabSettings
	keys(ui, "\r")
	if ui.confirm == nil || ui.confirm.msg != "Change Allow LAN connections to true?" {
		t.Fatalf("the boolean confirmation: %+v\n%s", ui.confirm, text(ui))
	}
	keys(ui, "y")
	if !slices.Contains(*calls, `update_settings {"changes":{"allowLan":true}}`) {
		t.Errorf("the boolean update: %v", *calls)
	}

	keys(ui, "j\r")
	if ui.choose == nil || !slices.Equal(ui.choose.options, []string{"debug", "info"}) ||
		!slices.Equal(ui.choose.labels, []string{"debug", "info"}) {
		t.Fatalf("the enum chooser localized its raw options: %+v", ui.choose)
	}
	keys(ui, "k\r")
	if !slices.Contains(*calls, `update_settings {"changes":{"logLevel":"debug"}}`) {
		t.Errorf("the enum update: %v", *calls)
	}

	keys(ui, "jj\r")
	if ui.input == nil || ui.input.label != "Mixed port" || string(ui.input.buf) != "7899" {
		t.Fatalf("the typed editor: %+v", ui.input)
	}
	keys(ui, "\x7f\x7f\x7f\x7f7800\r")
	if !slices.Contains(*calls, `update_settings {"changes":{"mixedPort":7800}}`) {
		t.Errorf("the typed update: %v", *calls)
	}
}

// After a pause the switches are off, even though the entries stay saved.
// The first click must ask to turn the entry on and send that request.
func TestTUIPausedEntryResumes(t *testing.T) {
	for _, tc := range []struct {
		name, arg string
		row       int
	}{
		{"System proxy", "systemProxy", 1},
		{"TUN", "tun", 2},
	} {
		t.Run(tc.arg, func(t *testing.T) {
			ui, calls := screen(t)
			ui.st.Takeover.On = false
			ui.st.Takeover.System.Wanted = true
			ui.st.Takeover.Tun.Wanted = true
			ui.sel[tabHome] = tc.row
			if ui.toggles()[tc.row].on {
				t.Error("paused entry's switch is on")
			}
			keys(ui, "\r")
			if ui.confirm == nil || !strings.Contains(text(ui), "Turn "+tc.name+" on?") {
				t.Fatalf("first click does not offer to resume:\n%s", text(ui))
			}
			keys(ui, "y")
			want := `set_takeover {"` + tc.arg + `":true}`
			for _, call := range *calls {
				if call == want {
					return
				}
			}
			t.Fatalf("no resume request %q: %v", want, *calls)
		})
	}
}

// TestTUIChanges: a change asks first and goes only on y; choosing a node,
// adding and removing a rule call the tools the commands call.
func TestTUIChanges(t *testing.T) {
	ui, calls := screen(t)
	called := func(want string) bool {
		for _, c := range *calls {
			if strings.HasPrefix(c, want) {
				return true
			}
		}
		return false
	}
	// The mode is taken from a list: the one in use is marked, Esc leaves
	// it as it is.
	keys(ui, "m")
	if ui.choose == nil || !strings.Contains(text(ui), "Proxy mode") || !strings.Contains(text(ui), "●  Rule") || !strings.Contains(text(ui), "[⏎] Choose") {
		t.Fatalf("m did not open the list:\n%s", text(ui))
	}
	keys(ui, "\x1b")
	if called("set_mode") || ui.choose != nil {
		t.Errorf("Esc let the mode change")
	}
	keys(ui, "m\r") // the one in use: nothing to do
	if called("set_mode") {
		t.Errorf("choosing the mode in use called the tool")
	}
	keys(ui, "mj\r")
	if !called(`set_mode {"mode":"global"}`) || ui.st.Mode != "global" || !strings.Contains(text(ui), "✓ The proxy mode is Global") {
		t.Errorf("the mode: %v\n%s", *calls, text(ui))
	}

	// The switches: Enter or Space asks, and y turns the one in front.
	keys(ui, "\r")
	if ui.confirm == nil || !strings.Contains(text(ui), "Turn Takeover off?  Y / n") {
		t.Fatalf("Enter on a switch did not ask:\n%s", text(ui))
	}
	keys(ui, "nj y")
	if called(`set_takeover {"enabled"`) || !strings.Contains(text(ui), "System proxy is off") || !called(`set_takeover {"systemProxy":false}`) || !strings.Contains(text(ui), "✓ System proxy is off") {
		t.Errorf("the system proxy switch: %v\n%s", *calls, text(ui))
	}
	keys(ui, "j\r\r") // TUN, which is off; Enter is yes
	if !called(`set_takeover {"tun":true}`) {
		t.Errorf("the TUN switch: %v", *calls)
	}
	keys(ui, "j yj y")
	if !called(`set_gateway {"enabled":true}`) || !called(`update_settings {"changes":{"allowLan":true}}`) {
		t.Errorf("the gateway and LAN switches: %v", *calls)
	}
	// A subscription is added from the overview too.
	keys(ui, "ahttps://example.com/sub\r")
	if !called(`provider_add {"source":"https://example.com/sub"}`) {
		t.Errorf("provider_add: %v", *calls)
	}

	// The first route's nodes: the one in use is marked, Enter takes one.
	keys(ui, "j\r")
	if ui.pick == nil || !strings.Contains(text(ui), "Choose a node for 其他流量") || !strings.Contains(text(ui), "45 ms") {
		t.Fatalf("the picker:\n%s", text(ui))
	}
	keys(ui, "j\r")
	if ui.pick != nil || !called(`select_node {"node":"jp","route":"default"}`) {
		t.Errorf("choosing a node: %v", *calls)
	}
	// A direct route has none to choose.
	keys(ui, "j\r")
	if ui.pick != nil || !strings.Contains(text(ui), "uses no node") {
		t.Errorf("a direct route:\n%s", text(ui))
	}

	// Rules: typed in, and removed after a y.
	keys(ui, "4a")
	if ui.input == nil {
		t.Fatal("a did not open the line")
	}
	keys(ui, "q x.com ai zx\x7f\r") // q is a letter here, not quit; four words are no rule
	if ui.quit {
		t.Errorf("q quit while typing")
	}
	if called("add_rule") {
		t.Errorf("four words went through as a rule: %v", *calls)
	}
	if !strings.Contains(text(ui), "Write it as: target route") {
		t.Errorf("no hint for a bad rule:\n%s", text(ui))
	}
	keys(ui, "aopenai.com ai\r")
	if !called(`add_rule {"route":"ai","target":"openai.com"}`) {
		t.Errorf("add_rule: %v", *calls)
	}
	keys(ui, "aTelegram.exe ai app\r") // a third word is the kind
	if !called(`add_rule {"kind":"app","route":"ai","target":"Telegram.exe"}`) {
		t.Errorf("add_rule for an app: %v", *calls)
	}
	keys(ui, "d")
	if ui.confirm == nil || !strings.Contains(text(ui), "Remove the rule for example.org?") {
		t.Fatalf("d did not ask:\n%s", text(ui))
	}
	keys(ui, "y")
	if !called(`remove_rule {"kind":"suffix","target":"example.org"}`) {
		t.Errorf("remove_rule: %v", *calls)
	}
	// Settings: a choice is taken from a list, a number is typed.
	*calls = nil
	keys(ui, "6j\r")
	if ui.choose == nil || ui.choose.title != "Log level (logLevel)" || !strings.Contains(text(ui), "●  info") || !strings.Contains(text(ui), "debug") {
		t.Fatalf("a choice did not open its list:\n%s", text(ui))
	}
	keys(ui, "k\rjj\r")
	if !called(`update_settings {"changes":{"logLevel":"debug"}}`) || ui.input == nil || string(ui.input.buf) != "7899" {
		t.Fatalf("settings: %v, input %+v", *calls, ui.input)
	}
	keys(ui, "\x7f\x7f00\r")
	if !called(`update_settings {"changes":{"mixedPort":7800}}`) {
		t.Errorf("a typed setting: %v", *calls)
	}
	// A filter is typed, kept, and cleared by Esc.
	keys(ui, "2/git\r")
	if ui.filter != "git" || !called(`list_connections {"filter":"git","limit":200}`) || !strings.Contains(text(ui), "Filter: git") {
		t.Errorf("the filter: %q %v", ui.filter, *calls)
	}
	keys(ui, "\x1b")
	if ui.filter != "" {
		t.Errorf("Esc kept the filter")
	}
	keys(ui, "q")
	if !ui.quit {
		t.Errorf("q did not quit")
	}
}

// TestTUIPolicy: letting agents do more is typed out, as on the command
// line, and goes as confirmed; a stricter policy is taken from the list.
func TestTUIPolicy(t *testing.T) {
	ui, calls := screen(t)
	sent := func(want string) bool { return slices.Contains(*calls, want) }
	keys(ui, "6jj\r") // allowLan, logLevel, mcpPolicy
	if ui.choose == nil || ui.choose.title != "When an agent makes a change (mcpPolicy)" ||
		!slices.Equal(ui.choose.options, []string{"ask", "allow", "deny"}) {
		t.Fatalf("not the policy's list:\n%s", text(ui))
	}
	keys(ui, "j\r") // allow
	if ui.input == nil || !strings.Contains(text(ui), "without asking you. Type allow to confirm") {
		t.Fatalf("allow was not asked for:\n%s", text(ui))
	}
	keys(ui, "y\r")
	if slices.ContainsFunc(*calls, func(c string) bool { return strings.HasPrefix(c, "update_settings") }) || !strings.Contains(text(ui), "Cancelled: mcpPolicy stays ask") {
		t.Errorf("y let it through: %v\n%s", *calls, text(ui))
	}
	keys(ui, "\rj\rallow\r")
	if !sent(`update_settings {"changes":{"mcpPolicy":"allow"},"confirmed":true}`) {
		t.Errorf("typed allow: %v", *calls)
	}
	keys(ui, "\rjj\r") // deny: nothing to type
	if ui.input != nil || !sent(`update_settings {"changes":{"mcpPolicy":"deny"}}`) {
		t.Errorf("deny: %v", *calls)
	}
}

func TestLooser(t *testing.T) {
	for _, c := range []struct {
		from, to string
		want     bool
	}{{"ask", "allow", true}, {"deny", "ask", true}, {"deny", "allow", true}, {"", "allow", true},
		{"allow", "ask", false}, {"ask", "deny", false}, {"ask", "ask", false}, {"", "ask", false}, {"ask", "everything", false}} {
		if got := looser(c.from, c.to); got != c.want {
			t.Errorf("looser(%q, %q) = %v", c.from, c.to, got)
		}
	}
}

// TestTUIGone: when bowel goes away the screen says so, and comes back
// when it does.
func TestTUIGone(t *testing.T) {
	ui, _ := screen(t)
	good := ui.c.env.Socket
	ui.c.env.Socket = good + ".gone"
	ui.c.cl.close()
	ui.c.cl = nil
	ui.poll(false)
	if ui.err == nil || !strings.Contains(text(ui), "Bowel isn't running") {
		t.Fatalf("no word of it:\n%s", text(ui))
	}
	ui.c.env.Socket = good
	ui.poll(false)
	if ui.err != nil || !strings.Contains(text(ui), "Node down") {
		t.Errorf("it did not come back: %v", ui.err)
	}
}
