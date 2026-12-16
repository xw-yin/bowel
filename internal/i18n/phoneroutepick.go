package i18n

// The strings of switching a route group's node directly from the phone's
// groups list, kept apart from the main tables so work merges cleanly.

func init() {
	for k, v := range jaPhoneRoutePick {
		jaTable[k] = v
	}
	for k, v := range hantPhoneRoutePick {
		hantTable[k] = v
	}
}

var jaPhoneRoutePick = map[string]string{
	"策略与规则": "ポリシーとルール",
	"当前：%s": "現在：%s",
	"切换节点":  "ノードを切り替え",
}

var hantPhoneRoutePick = map[string]string{
	"策略与规则": "策略與規則",
	"当前：%s": "目前：%s",
	"切换节点":  "切換節點",
}
