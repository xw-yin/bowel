package i18n

// The strings of what Windows and macOS refuse of the system proxy, kept apart from
// the main tables so that work on other parts merges cleanly.

func init() { add(jaSysproxy, hantSysproxy) }

var jaSysproxy = map[string]string{
	"这台 Mac 要求输入管理员密码才能更改系统范围的设置。授权一次后，Bowel 和你账户下的其他程序都能不输密码更改系统代理和 DNS 服务器，别的设置不受影响；也可以到「系统设置 › 隐私与安全性 › 高级…」里关掉第一个选项。": "この Mac はシステム全体の設定を変更するのに管理者パスワードを求めます。一度認証すると、Bowel とこのアカウントのほかのプログラムが、パスワードなしでシステムプロキシと DNS サーバーを変更できるようになります（ほかの設定には影響しません）。または「システム設定 › プライバシーとセキュリティ › 詳細…」で最初の項目をオフにしてください。",
	"Bowel 需要授权：此后你账户下的程序可以不输密码更改系统代理和 DNS 服务器（只需一次）": "Bowel に認証が必要です：以後、このアカウントのプログラムはパスワードなしでシステムプロキシと DNS サーバーを変更できます（一度だけ）",
	"授权后仍然无法更改系统代理和 DNS":                                          "認証後もシステムプロキシと DNS を変更できません",
	"被拒绝的内容在日志和 bowel status --json 的 takeover.written 里。":        "拒否された内容は、ログと bowel status --json の takeover.written にあります。",
	"Windows 不接受代理地址 ProxyServer=%q（flags=%#x，不写「不走代理」的列表也一样）：%w": "Windows がプロキシのアドレス ProxyServer=%q を受け付けません（flags=%#x、「プロキシ除外」のリストを書かなくても同じ）：%w",
	"Windows 不接受这次写入的代理设置（%s）：%w":                                 "Windows が今回書き込んだプロキシ設定（%s）を受け付けません：%w",
	"Windows 没有接受「不走代理」的列表（ProxyOverride），已改用只含本机和局域网的列表":         "Windows が「プロキシ除外」のリスト（ProxyOverride）を受け付けなかったため、このコンピューターとローカルネットワークだけのリストに切り替えました",
	"Windows 没有接受「不走代理」的列表（ProxyOverride），系统里原有的列表没有改动":           "Windows が「プロキシ除外」のリスト（ProxyOverride）を受け付けなかったため、システムに元からあるリストはそのままです",
}

var hantSysproxy = map[string]string{
	"这台 Mac 要求输入管理员密码才能更改系统范围的设置。授权一次后，Bowel 和你账户下的其他程序都能不输密码更改系统代理和 DNS 服务器，别的设置不受影响；也可以到「系统设置 › 隐私与安全性 › 高级…」里关掉第一个选项。": "這台 Mac 要求輸入管理者密碼才能更改系統範圍的設定。授權一次後，Bowel 和你帳號下的其他程式都能不輸密碼更改系統代理和 DNS 伺服器，別的設定不受影響；也可以到「系統設定 › 隱私權與安全性 › 進階⋯」裡關掉第一個選項。",
	"Bowel 需要授权：此后你账户下的程序可以不输密码更改系统代理和 DNS 服务器（只需一次）": "Bowel 需要授權：此後你帳號下的程式可以不輸密碼更改系統代理和 DNS 伺服器（只需一次）",
	"授权后仍然无法更改系统代理和 DNS":                                          "授權後仍然無法更改系統代理和 DNS",
	"被拒绝的内容在日志和 bowel status --json 的 takeover.written 里。":        "被拒絕的內容在日誌和 bowel status --json 的 takeover.written 裡。",
	"Windows 不接受代理地址 ProxyServer=%q（flags=%#x，不写「不走代理」的列表也一样）：%w": "Windows 不接受代理位址 ProxyServer=%q（flags=%#x，不寫「不走代理」的清單也一樣）：%w",
	"Windows 不接受这次写入的代理设置（%s）：%w":                                 "Windows 不接受這次寫入的代理設定（%s）：%w",
	"Windows 没有接受「不走代理」的列表（ProxyOverride），已改用只含本机和局域网的列表":         "Windows 沒有接受「不走代理」的清單（ProxyOverride），已改用只含本機和區域網路的清單",
	"Windows 没有接受「不走代理」的列表（ProxyOverride），系统里原有的列表没有改动":           "Windows 沒有接受「不走代理」的清單（ProxyOverride），系統裡原有的清單沒有改動",
}
