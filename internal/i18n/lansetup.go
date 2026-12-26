package i18n

// The strings of 谁在用's two cards (允许局域网连接, and 网关模式 with its
// 让新设备自动接入 dialog), kept apart from the main tables so that work on
// other parts merges cleanly.

func init() { add(jaLanSetup, hantLanSetup) }

var jaLanSetup = map[string]string{
	"本地端口 %d · 现在只有这台 Mac 能用":          "ローカルポート %d · 今はこの Mac だけが使えます",
	"端口 %d · HTTP 和 SOCKS5 用同一个端口":     "ポート %d · HTTP と SOCKS5 は同じポート",
	"网关和 DNS 都填":                       "ゲートウェイと DNS はどちらも",
	"地址由 DHCP 分配，可能会变：建议改成固定地址":        "アドレスは DHCP で割り当てられ、変わることがあります：固定にしてください",
	"这台 Mac 用 Wi‑Fi 上网，设备速度受 Wi‑Fi 影响": "この Mac は Wi‑Fi 接続です：デバイスの速度は Wi‑Fi しだいです",
	"新设备自动接入 · 已开":                     "新しいデバイスを自動で接続 · オン",
	"详情":                               "詳細",
	"新设备自动接入":                          "新しいデバイスを自動で接続",
	"让新设备自动接入 ›":                       "新しいデバイスを自動で接続 ›",
	"让新设备自动接入":                         "新しいデバイスを自動で接続",
	"由 Bowel 给局域网分配地址：新设备连上 Wi‑Fi 就走 Bowel，不用一台台设置网关。": "Bowel が LAN のアドレスを割り当てます：新しいデバイスは Wi‑Fi につなぐだけで Bowel を通り、1 台ずつゲートウェイを設定する必要はありません。",
}

var hantLanSetup = map[string]string{
	"本地端口 %d · 现在只有这台 Mac 能用":          "本機連接埠 %d · 現在只有這台 Mac 能用",
	"端口 %d · HTTP 和 SOCKS5 用同一个端口":     "連接埠 %d · HTTP 和 SOCKS5 用同一個連接埠",
	"网关和 DNS 都填":                       "閘道和 DNS 都填",
	"地址由 DHCP 分配，可能会变：建议改成固定地址":        "位址由 DHCP 分配，可能會變：建議改成固定位址",
	"这台 Mac 用 Wi‑Fi 上网，设备速度受 Wi‑Fi 影响": "這台 Mac 用 Wi‑Fi 上網，裝置速度受 Wi‑Fi 影響",
	"新设备自动接入 · 已开":                     "新裝置自動接入 · 已開",
	"详情":                               "詳情",
	"新设备自动接入":                          "新裝置自動接入",
	"让新设备自动接入 ›":                       "讓新裝置自動接入 ›",
	"让新设备自动接入":                         "讓新裝置自動接入",
	"由 Bowel 给局域网分配地址：新设备连上 Wi‑Fi 就走 Bowel，不用一台台设置网关。": "由 Bowel 給區域網路分配位址：新裝置連上 Wi‑Fi 就走 Bowel，不用一台台設定閘道。",
}
