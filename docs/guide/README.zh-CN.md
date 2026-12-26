# Bowel 文档

Bowel 是 macOS、Windows、Linux 和 Android 上的 [mihomo](https://github.com/MetaCubeX/mihomo)（Clash Meta）客户端。这里写的是怎么用它；[README](../../README.zh-CN.md) 是简短的版本，它的每一节都链接到这里看详细的说明。

这些页面也在网站上：[bowel.dev/docs/](https://bowel.dev/docs/)。English: [README.md](README.md).

## 使用指南

- [安装与开始使用](install.zh-CN.md)：各系统的安装方法、添加提供商、打开接管，以及各平台有哪些功能
- [提供商](providers.zh-CN.md)：添加订阅、节点链接、配置文件和二维码，改名、停用、排序、自动更新、分享、移除单个节点，用量和续费提醒，用一份配置自带的路由
- [路由组与节点](routes.zh-CN.md)：内置的路由组、手动或按速度选节点、测速站点、测下载、规则、测试一个地址、管理服务、规则集、规则顺序
- [首页、日志与菜单栏](activity.zh-CN.md)：首页卡片和出口地图、连接的筛选和断开、让一个网站改走别的路由组、内核日志、菜单栏面板和网速、全局快捷键、备份
- [接管、TUN 与出口锁定](takeover.zh-CN.md)：系统代理和 TUN、各系统上 TUN 要的授权、锁定一个路由组的出口
- [设置参考](settings.zh-CN.md)：设置窗口里每一项的作用、默认值和对应的 mihomo 配置键，以及 Android 上有哪些
- [组网与 VPN](headscale.zh-CN.md)：和 Tailscale、WireGuard、ZeroTier、EasyTier、公司 VPN 一起用，Android 内置的 Tailscale 节点接自建的 Headscale，把 WireGuard 当节点用
- [Android](android.zh-CN.md)：系统 VPN 和让它一直开着、快速设置开关、不走 Bowel 的 App、电视的界面和从手机设置、手机和平板上页面在哪里
- [链式代理（复合节点）](chain.zh-CN.md)：先经过入口节点、再从落地节点出去，比如经服务商连自己的家宽或 VPS；UDP、出问题时怎么看、自己写的 `dialer-proxy`
- [分享与链接](share.zh-CN.md)：分享提供商、Bowel 认得的订阅和节点链接、别的客户端的安装链接、`bowel://` 链接
- [已知限制](limits.zh-CN.md)：各平台缺少的功能和测试程度、TUN 的授权、导入的配置里哪些不用
- [常见问题](faq.zh-CN.md)：从别的 Clash 客户端换过来、支持的协议、路由组的顺序、节点 DNS、测速用的流量、关掉接管后上不了网、数据、许可证
- [出问题时](troubleshooting.zh-CN.md)：按 Bowel 显示的提示原文查它的意思和怎么办：订阅、内核、接管和 TUN、节点、升级、Android；看内核日志，提 issue 时附上什么
- [帮助与联系](support.zh-CN.md)：怎样联系我们，要写明什么
- [隐私政策](privacy.zh-CN.md)：哪些内容只留在你的设备上，Bowel 会连接谁

## 参考

- [命令行](../cli.zh-CN.md)：全屏的 `bowel tui`、`bowel bar`、每个路由组一个端口、`--json` 和退出码、`bowel daemon`
- [网关模式](../gateway.md)（英文）：让一台电脑做局域网里电视、游戏机和手机的网关，写给人也写给 Agent

## 写给开发者

这些留在仓库里：

- [工作原理和代码在哪](../architecture.md)（英文）
- [各系统有什么、各自试到了什么程度](../platform-parity.md)（英文）
- [哪些不走代理：局域网、Tailscale、VPN](../dev-network.md)（英文）
- [更新日志](../../CHANGELOG.md)

文档跟着它写的功能一起改，放在同一个 PR 里。要修正哪一页，点页面底部的链接到 GitHub 上的源文件。
