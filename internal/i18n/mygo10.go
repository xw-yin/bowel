package i18n

// The strings the move to MyGo 1.0 added: the names a screen reader gives
// the TV's groups of choices (its tabs, its strategies, how to take what a
// nearby Bowel sends), and the start of a rule's note that says what it
// will add, which its color is chosen by. Kept apart from the main tables
// so that work on other parts merges cleanly.

func init() {
	for k, v := range jaMygo10 {
		jaTable[k] = v
	}
	for k, v := range hantMygo10 {
		hantTable[k] = v
	}
}

var jaMygo10 = map[string]string{
	"添加后":  "追加後", // as "添加后：%s · %s" starts
	"接收方式": "受け取り方",
	"页面":   "ページ",
	"策略":   "ポリシー",
}

var hantMygo10 = map[string]string{
	"添加后":  "加入後", // as "添加后：%s · %s" starts
	"接收方式": "接收方式",
	"页面":   "頁面",
	"策略":   "策略",
}
