package i18n

// The strings of rules for GeoSite and GeoIP lists, and of rules pasted as
// mihomo writes them, kept apart from the main tables so that work on
// other parts merges cleanly.

func init() {
	for k, v := range jaGeoRules {
		jaTable[k] = v
	}
	for k, v := range hantGeoRules {
		hantTable[k] = v
	}
}

var jaGeoRules = map[string]string{
	"匹配时解析域名": "照合時に名前解決する",
	"连接只带域名、没有 IP 时（TUN 的 fake-ip、代理端口），先查 DNS 拿到 IP 再匹配；不勾选时这样的连接直接交给下一条规则。勾选后，前面规则没认出的每个域名都要多查一次 DNS。": "接続にドメインだけがあり IP がないとき（TUN の fake-ip、プロキシのポート）は、DNS で IP を調べてから照合します。チェックしないと、そうした接続を次のルールに回します。チェックすると、前のルールに当てはまらなかったドメインごとに DNS の問い合わせが 1 回増えます。",
	"只用于 IP 和 GeoIP 规则：连接只带域名时先查 DNS 再按 IP 匹配，不加时这样的连接交给下一条规则（no-resolve）":                               "IP と GeoIP のルールのみ：接続にドメインだけがあるときは DNS で調べてから IP で照合します。付けないと、そうした接続は次のルールに回ります（no-resolve）",
	"没有这条规则":             "そのルールはありません",
	"GeoSite 域名库":        "GeoSite リスト",
	"GeoIP 地址库":          "GeoIP リスト",
	"GeoSite 列表 %s 里的域名": "GeoSite リスト %s のドメイン",
	"GeoIP 列表 %s 里的地址":   "GeoIP リスト %s のアドレス",
	"先写列表的名字":            "まずリストの名前を入力してください",
	"%s 规则不能在这里添加，可以写进规则集文件，再导入规则集": "%s ルールはここでは追加できません。ルールセットのファイルに書いて、ルールセットとしてインポートしてください",
	"不是 %s 列表的名字: %s":             "%s リストの名前ではありません: %s",
	"%s 数据里没有叫 %s 的列表，是不是：%s":     "%s データに %s というリストはありません。もしかして：%s",
	"%s 数据里没有叫 %s 的列表":            "%s データに %s というリストはありません",
	"youtube、netflix 或 google@cn": "youtube、netflix、google@cn など",
	"CN、private 或 telegram":       "CN、private、telegram など",
	"数据里没有这个列表，未生效":               "データにこのリストがないため無効です",
	"粘贴链接也可以，会自动提取域名；mihomo 的规则写法也认，如 GEOSITE,youtube。": "リンクを貼り付けるとドメインを自動で取り出します。GEOSITE,youtube のような mihomo のルールの書き方も使えます。",
	"写 GeoSite 列表的名字，列表里的域名都走这个路由组。":                    "GeoSite リストの名前を入力します。リスト内のドメインはこのルートグループを通ります。",
	"写 GeoIP 列表的名字，列表里的地址都走这个路由组。":                      "GeoIP リストの名前を入力します。リスト内のアドレスはこのルートグループを通ります。",
	"写 GeoSite 列表的名字，列表里的域名都走这个路由组。列表来自「设置 › GeoData」。": "GeoSite リストの名前を入力します。リスト内のドメインはこのルートグループを通ります。リストは「設定 › GeoData」のものです。",
	"写 GeoIP 列表的名字，列表里的地址都走这个路由组。列表来自「设置 › GeoData」。":   "GeoIP リストの名前を入力します。リスト内のアドレスはこのルートグループを通ります。リストは「設定 › GeoData」のものです。",
}

var hantGeoRules = map[string]string{
	"匹配时解析域名": "比對時解析網域",
	"连接只带域名、没有 IP 时（TUN 的 fake-ip、代理端口），先查 DNS 拿到 IP 再匹配；不勾选时这样的连接直接交给下一条规则。勾选后，前面规则没认出的每个域名都要多查一次 DNS。": "連線只帶網域、沒有 IP 時（TUN 的 fake-ip、代理連接埠），先查 DNS 取得 IP 再比對；不勾選時這樣的連線直接交給下一條規則。勾選後，前面規則沒認出的每個網域都要多查一次 DNS。",
	"只用于 IP 和 GeoIP 规则：连接只带域名时先查 DNS 再按 IP 匹配，不加时这样的连接交给下一条规则（no-resolve）":                               "只用於 IP 和 GeoIP 規則：連線只帶網域時先查 DNS 再依 IP 比對，不加時這樣的連線交給下一條規則（no-resolve）",
	"没有这条规则":             "沒有這條規則",
	"GeoSite 域名库":        "GeoSite 網域庫",
	"GeoIP 地址库":          "GeoIP 位址庫",
	"GeoSite 列表 %s 里的域名": "GeoSite 清單 %s 裡的網域",
	"GeoIP 列表 %s 里的地址":   "GeoIP 清單 %s 裡的位址",
	"先写列表的名字":            "先寫清單的名稱",
	"%s 规则不能在这里添加，可以写进规则集文件，再导入规则集": "%s 規則不能在這裡新增，可以寫進規則集檔案，再匯入規則集",
	"不是 %s 列表的名字: %s":             "不是 %s 清單的名稱: %s",
	"%s 数据里没有叫 %s 的列表，是不是：%s":     "%s 資料裡沒有叫 %s 的清單，是不是：%s",
	"%s 数据里没有叫 %s 的列表":            "%s 資料裡沒有叫 %s 的清單",
	"youtube、netflix 或 google@cn": "youtube、netflix 或 google@cn",
	"CN、private 或 telegram":       "CN、private 或 telegram",
	"数据里没有这个列表，未生效":               "資料裡沒有這個清單，未生效",
	"粘贴链接也可以，会自动提取域名；mihomo 的规则写法也认，如 GEOSITE,youtube。": "貼上連結也可以，會自動擷取網域；mihomo 的規則寫法也認得，如 GEOSITE,youtube。",
	"写 GeoSite 列表的名字，列表里的域名都走这个路由组。":                    "寫 GeoSite 清單的名稱，清單裡的網域都走這個路由組。",
	"写 GeoIP 列表的名字，列表里的地址都走这个路由组。":                      "寫 GeoIP 清單的名稱，清單裡的位址都走這個路由組。",
	"写 GeoSite 列表的名字，列表里的域名都走这个路由组。列表来自「设置 › GeoData」。": "寫 GeoSite 清單的名稱，清單裡的網域都走這個路由組。清單來自「設定 › GeoData」。",
	"写 GeoIP 列表的名字，列表里的地址都走这个路由组。列表来自「设置 › GeoData」。":   "寫 GeoIP 清單的名稱，清單裡的位址都走這個路由組。清單來自「設定 › GeoData」。",
}
