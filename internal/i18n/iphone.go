package i18n

// The strings iOS's ways added: taking over by the VPN alone, the camera
// reading a code itself, and the settings an iPhone has and has not. Kept
// apart from the main tables so that work on other parts merges cleanly.

func init() {
	for k, v := range jaIPhone {
		jaTable[k] = v
	}
	for k, v := range hantIPhone {
		hantTable[k] = v
	}
}

var jaIPhone = map[string]string{
	"接管时，Bowel 建立一条 VPN，所有应用的流量都经过它分流；第一次接管时，iOS 会问是否允许 Bowel 添加 VPN 配置。": "引き継ぎ中は Bowel が VPN を作成し、すべてのアプリの通信をそこで振り分けます。初回の引き継ぎ時に、iOS が Bowel による VPN 構成の追加を許可するか確認します。",
	"把二维码放进框里，读到后会填入添加栏。没有画面的话，在系统设置里允许 Bowel 使用相机":                       "QR コードを枠内に収めてください。読み取ると追加欄に入力されます。映像が出ないときは、システムの設定で Bowel にカメラを許可してください",
	"Bowel 自己的偏好：语言":                    "Bowel 自身の設定：言語",
	"VPN 靠它承载所有应用的流量":                   "VPN はこれですべてのアプリの通信を運びます",
	"断线后自动接管":                           "切断後に自動で引き継ぐ",
	"网络恢复或切换后自动重连，下次开启 VPN 时生效":         "ネットワークが戻るか切り替わると自動で再接続します。次に VPN をオンにしたときから有効です",
	"iPhone 和 iPad 上，网络恢复或切换后 VPN 自动重连": "iPhone と iPad で、ネットワークが戻るか切り替わると VPN が自動で再接続します",
}

var hantIPhone = map[string]string{
	"接管时，Bowel 建立一条 VPN，所有应用的流量都经过它分流；第一次接管时，iOS 会问是否允许 Bowel 添加 VPN 配置。": "接管時，Bowel 建立一條 VPN，所有 App 的流量都經過它分流；第一次接管時，iOS 會詢問是否允許 Bowel 加入 VPN 設定。",
	"把二维码放进框里，读到后会填入添加栏。没有画面的话，在系统设置里允许 Bowel 使用相机":                       "把 QR 碼放進框裡，讀到後會填入新增欄。沒有畫面的話，在系統設定裡允許 Bowel 使用相機",
	"Bowel 自己的偏好：语言":                    "Bowel 自己的偏好：語言",
	"VPN 靠它承载所有应用的流量":                   "VPN 靠它承載所有 App 的流量",
	"断线后自动接管":                           "斷線後自動接管",
	"网络恢复或切换后自动重连，下次开启 VPN 时生效":         "網路恢復或切換後自動重連，下次開啟 VPN 時生效",
	"iPhone 和 iPad 上，网络恢复或切换后 VPN 自动重连": "iPhone 和 iPad 上，網路恢復或切換後 VPN 自動重連",
}
