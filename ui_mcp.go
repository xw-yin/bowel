package main

// 设置 > MCP: what agents may do, how to connect one, and what they did.

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// shellQuote quotes s for a shell when it needs it.
func shellQuote(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t'\"\\$`!*?[](){};&|<>#~") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// mcpClaudeCommand is the command that registers bowel with Claude Code.
func mcpClaudeCommand(exe string) string {
	return "claude mcp add --scope user bowel -- " + shellQuote(exe) + " mcp"
}

// mcpJSON is bowel's entry for clients configured with a JSON file
// (Claude Desktop, Cursor, …).
func mcpJSON(exe string) string {
	type server struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	}
	b, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]server{"bowel": {exe, []string{"mcp"}}}}, "", "  ")
	return string(b)
}

func (u *UI) mcpSection(p *pal, _ settings.Settings) {
	sectionNote(p, i18n.T("让 Claude Code 等 agent 通过 MCP 读取并修改 Bowel 的配置", "Let agents such as Claude Code read and change Bowel's configuration over MCP"))
	optGroup(p, "", func() {
		optRow(p, i18n.T("agent 变更时", "When an agent makes a change"), i18n.T("读取总是允许；修改时先问你、直接允许，或一律拒绝", "Reading is always allowed; a change asks you first, goes through, or is refused"), func() {
			names := []string{i18n.T("询问", "Ask"), i18n.T("始终允许", "Always allow"), i18n.T("不允许", "Don't allow")}
			u.optSegment(p, "mcppolicy", i18n.T("agent 变更时", "When an agent makes a change"), names, func() int {
				s := u.shownSettings()
				return max(0, slices.Index(settings.MCPPolicies, s.Policy()))
			}, func(i int) {
				v := settings.MCPPolicies[i]
				u.setOpt(func(s *settings.Settings) { s.MCPPolicy = v })
			})
		})
	})
	optGroup(p, i18n.T("接入 agent", "Connect an agent"), func() {
		exe := mcpCommand()
		u.mcpSnippet(p, "mcpClaude", "Claude Code", i18n.T("在终端运行这条命令", "Run this command in a terminal"), mcpClaudeCommand(exe))
		u.mcpSnippet(p, "mcpJSON", i18n.T("其他客户端", "Other clients"), i18n.T("加到客户端的 MCP 配置里（stdio）；Bowel 没开时会自己打开", "Add this to the client's MCP config (stdio); Bowel opens itself when it isn't running"), mcpJSON(exe))
		if searching() {
			return
		}
		// The server's state and the agents' changes are the app's, outside
		// the snapshot: made anew as it says they changed (settingsRedraw).
		ui.Column().Style(style.Padding(11, 0), style.BorderColor(p.hair2), ruleB(p)).Children(func() {
			ui.DynamicOn(u.set.outside.Get, func(int) { kv(p, u.mcpRows()) })
		})
	})
	if searching() {
		return
	}

	optGroup(p, i18n.T("最近的 agent 变更", "Recent agent changes"), func() {
		ui.Column().Children(func() {
			ui.DynamicOn(u.set.outside.Get, func(int) { u.mcpChanges(p) })
		})
	})
}

// mcpRows are the MCP server's state, as kv lists them.
func (u *UI) mcpRows() [][2]string {
	state := i18n.T("运行中", "Running")
	if e := mcpErr.Load(); e == nil {
		state = "—"
	} else if *e != "" {
		state = i18n.T("未运行", "Stopped") + " · " + firstLine(*e)
	}
	sock := "—"
	if u.app != nil {
		sock = mcpSocket(u.app.dataDir)
	}
	rows := [][2]string{{i18n.T("服务", "Server"), state}, {i18n.T("套接字", "Socket"), sock}}
	// Only when BOWEL_MCP_HTTP turned it on: most never will.
	if h := mcpHTTP.Load(); h != nil {
		v := h.URL
		if h.Error != "" {
			v = i18n.T("未运行", "Stopped") + " · " + firstLine(h.Error)
		}
		rows = append(rows, [2]string{"HTTP", v})
	}
	return rows
}

// mcpChanges lists what the agents changed lately, newest first.
func (u *UI) mcpChanges(p *pal) {
	list := agentChanges()
	if len(list) == 0 {
		ui.Text(i18n.T("还没有", "None yet")).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.Padding(8, 0))
		return
	}
	for i, ch := range list {
		ui.Row().Key("chg"+strconv.Itoa(i)).Style(style.Gap(10), style.Padding(7, 0), style.Align(style.Center), style.BorderColor(p.hair2), ruleB(p)).Children(func() {
			ui.Text(ch.At.Format("15:04:05")).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.Font("SF Mono, Menlo"), style.NoShrink(true))
			word, col := i18n.T("已应用", "Applied"), p.good
			switch ch.Outcome {
			case "denied":
				word, col = i18n.T("被拒绝", "Denied"), p.warn
			case "failed":
				word, col = i18n.T("失败", "Failed"), p.signal
			}
			if ch.Outcome == "failed" && p.console {
				failTag(p, word, 10.5)
			} else {
				ui.Text(word).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(col), style.NoShrink(true))
			}
			line := ch.Client + " · " + ch.What.String()
			if ch.Error != "" {
				line += " · " + firstLine(ch.Error)
			}
			ui.Text(line).Style(style.FontSize(textMeta), style.TextColor(p.ink), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).Tooltip(line)
		})
	}
}

// cmdSnippet is a command to paste into a terminal: one line that
// scrolls sideways, all of it selected at a click, and copied with the
// button beside it.
func (u *UI) cmdSnippet(p *pal, key, title, desc, text string) {
	c := ui.Current()
	optWide(p, title, desc, func() {
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
			in := ui.TextInput(ui.NewSignal(text)).ReadOnly(true)
			in.Key(key+"-line").Label(title).
				Style(style.FontSize(textMeta), style.Font("SF Mono, Menlo"), style.TextColor(p.ink2), style.Padding(7, 10), style.Radius(p.r(ctlR)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair), style.Grow(1), style.Basis(0), style.MinWidth(0))
			// Focused, it selects the whole command, ready to copy: by a
			// press, once the press is over, which would put the caret
			// where it let go.
			all := func() { in.SetTextSelection(0, len([]rune(text))) }
			pressing, armed := false, false
			in.OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					pressing = true
				case ui.PointerRelease, ui.PointerCancel:
					pressing = false
					if armed {
						armed = false
						all()
					}
				}
			})
			in.OnFocus(func(on bool) {
				armed = false
				if on {
					c.After(0, func() {
						if pressing {
							armed = true
						} else {
							all()
						}
					})
				}
			})
			btn(p, i18n.T("复制", "Copy")).Key(key + "-copy").Style(style.NoShrink(true)).OnClick(func() {
				c.WriteClipboard(text)
				u.settingsToast(i18n.T("已复制", "Copied ") + title)
			})
		})
	})
}

func (u *UI) mcpSnippet(p *pal, key, title, desc, text string) {
	c := ui.Current()
	optWide(p, title, desc, func() {
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8), style.Align(style.Start)).Children(func() {
			ui.Text(text).Style(style.FontSize(textMeta), style.Font("SF Mono, Menlo"), style.TextColor(p.ink2), style.Padding(7, 10), style.Radius(p.r(ctlR)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair), style.Grow(1), style.Basis(0), style.MinWidth(0)).Selectable()
			btn(p, i18n.T("复制", "Copy")).Key(key + "-copy").OnClick(func() {
				c.WriteClipboard(text)
				u.settingsToast(i18n.T("已复制", "Copied ") + title)
			})
		})
	})
}
