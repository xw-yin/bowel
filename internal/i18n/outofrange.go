package i18n

// The strings about the nodes a 自动最快 range leaves out (#377), kept apart
// from the main tables so that work on other parts merges cleanly.

func init() { add(jaOutOfRange, hantOutOfRange) }

var jaOutOfRange = map[string]string{
	"范围外还有 %d 个节点：%s":      "範囲外のノードがあと %d 件：%s",
	"搜到的节点里有 %d 个不在范围内：%s": "検索で見つかったノードのうち %d 件は範囲外：%s",
	"「%s」不在范围内：%s":         "「%s」は範囲外：%s",
	"地区 %d":                "地域 %d",
	"来源 %d":                "ソース %d",
	"未勾选 %d":               "未選択 %d",
	"没有勾选":                 "未選択",
	"已排除":                  "除外",
}

var hantOutOfRange = map[string]string{
	"范围外还有 %d 个节点：%s":      "範圍外還有 %d 個節點：%s",
	"搜到的节点里有 %d 个不在范围内：%s": "搜到的節點裡有 %d 個不在範圍內：%s",
	"「%s」不在范围内：%s":         "「%s」不在範圍內：%s",
	"地区 %d":                "地區 %d",
	"来源 %d":                "來源 %d",
	"未勾选 %d":               "未勾選 %d",
	"没有勾选":                 "沒有勾選",
	"已排除":                  "已排除",
}
