package i18n

// The strings of the switch that blocks STUN, kept apart so that work on
// other parts merges cleanly.

func init() { add(jaSTUN, hantSTUN) }

var jaSTUN = map[string]string{
	"禁用 STUN": "STUN をブロック",
	"拦下网页用来探测出口地址的 STUN 请求": "Web ページが出口アドレスを調べる STUN リクエストを止めます",
	"需要 TUN":     "TUN が必要",
	"生效中（仅规则模式）": "有効（ルールモードのみ）",
	"拦常见的 STUN 域名和 UDP 端口，局域网、tailnet 除外；443 端口的 STUN 和 TCP 的 TURN 拦不到，当网关时只拦本机": "よく使われる STUN のドメインと UDP ポートをブロックします（LAN と tailnet は除く）。443 番の STUN や TCP の TURN は止められません。ゲートウェイ時はこの PC だけが対象です",
}

var hantSTUN = map[string]string{
	"禁用 STUN": "禁用 STUN",
	"拦下网页用来探测出口地址的 STUN 请求": "攔下網頁用來探測出口位址的 STUN 請求",
	"需要 TUN":     "需要 TUN",
	"生效中（仅规则模式）": "生效中（僅規則模式）",
	"拦常见的 STUN 域名和 UDP 端口，局域网、tailnet 除外；443 端口的 STUN 和 TCP 的 TURN 拦不到，当网关时只拦本机": "攔常見的 STUN 網域和 UDP 連接埠，區域網路、tailnet 除外；443 連接埠的 STUN 和 TCP 的 TURN 攔不到，當閘道時只攔本機",
}
