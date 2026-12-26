package i18n

// The strings of the global shortcut that shows and hides the window
// (#338), kept apart from the main tables so that work on other parts
// merges cleanly.

func init() { add(jaHotkey, hantHotkey) }

var jaHotkey = map[string]string{
	"显示或隐藏 Bowel":              "Bowel を表示または非表示",
	"无法使用快捷键 %s：%v":            "ショートカット %s を使えません：%v",
	"要带上 ⌘、⌃ 或 ⌥":              "⌘、⌃ または ⌥ と一緒に押してください",
	"要带上 Ctrl、Alt 或 %s":        "Ctrl、Alt または %s と一緒に押してください",
	"全局快捷键":                    "グローバルショートカット",
	"在任何地方按下它，显示或隐藏 Bowel 的窗口": "どこで押しても Bowel のウインドウを表示・非表示にします",
	"按下快捷键…":                   "キーを押してください…",
	"点击录制":                     "クリックして記録",
	"Esc 取消":                   "Esc でキャンセル",
	"清除快捷键":                    "ショートカットを消去",
}

var hantHotkey = map[string]string{
	"显示或隐藏 Bowel":              "顯示或隱藏 Bowel",
	"无法使用快捷键 %s：%v":            "無法使用快速鍵 %s：%v",
	"要带上 ⌘、⌃ 或 ⌥":              "要加上 ⌘、⌃ 或 ⌥",
	"要带上 Ctrl、Alt 或 %s":        "要加上 Ctrl、Alt 或 %s",
	"全局快捷键":                    "全域快速鍵",
	"在任何地方按下它，显示或隐藏 Bowel 的窗口": "在任何地方按下它，顯示或隱藏 Bowel 的視窗",
	"按下快捷键…":                   "按下快速鍵…",
	"点击录制":                     "按一下錄製",
	"Esc 取消":                   "Esc 取消",
	"清除快捷键":                    "清除快速鍵",
}
