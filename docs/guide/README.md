# Bowel docs

Bowel is a [mihomo](https://github.com/MetaCubeX/mihomo) (Clash Meta) client for macOS, Windows, Linux and Android. These pages say how to use it; the [README](../../README.md) is the short version, and each of its sections links here for the rest.

They are also on the website, at [bowel.dev/en/docs/](https://bowel.dev/en/docs/). 中文版见 [README.zh-CN.md](README.zh-CN.md)。

## Guide

- [Install and get started](install.md): installing on each system, adding a provider, turning on takeover, and what each platform has
- [Providers](providers.md): adding subscriptions, node links, config files and QR codes; renaming, disabling, ordering, auto-update, sharing, removing one node; usage and renewal reminders; using a config's own routing
- [Route groups and nodes](routes.md): the built-in groups, choosing a node by hand or by speed, test sites, the download test, rules, testing an address, managing services, rule sets, rule order
- [Home, Log and the menu bar](activity.md): the home cards and the exit map, filtering and closing connections, sending a site by another group, the core log, the menu bar panel and speed, the global shortcut, backup
- [Takeover, TUN and the exit lock](takeover.md): the system proxy and TUN, what TUN asks for on each system, locking a group's exit
- [Settings reference](settings.md): what each setting in the Settings window does, its default and its mihomo key, and which ones Android has
- [Mesh networks and VPNs](headscale.md): using Bowel alongside Tailscale, WireGuard, ZeroTier, EasyTier and company VPNs, Android's built-in Tailscale node on a self-hosted Headscale, and WireGuard as a node
- [Android](android.md): the system VPN and keeping it running, the Quick Settings tile, apps that skip Bowel, the TV's window and setting it up from a phone, where things are on a phone and a tablet
- [Proxy chains (composite nodes)](chain.md): going in by an entry node and out by a landing node, such as a subscription's node in front of your own home line or VPS; UDP, what a broken chain says, `dialer-proxy` in your own config
- [Sharing and links](share.md): sharing a provider, the subscription and node links Bowel understands, other clients' install links, `bowel://` links
- [Known limits](limits.md): what each platform lacks, how far each is tested, TUN's authorization, what an imported config doesn't bring
- [Questions](faq.md): moving from another Clash client, protocols, the order of route groups, DNS for nodes, the traffic tests use, no network after takeover goes off, data, the license
- [When something goes wrong](troubleshooting.md): what each message Bowel shows means and what to do, by its exact words: subscriptions, the core, takeover and TUN, nodes, updates, Android; reading the core log, and what to attach to an issue
- [Support](support.md): how to reach us, and what to say
- [Privacy policy](privacy.md): what stays on your device, and whom Bowel connects to

## Reference

- [Command line](../cli.md): the full-screen `bowel tui`, `bowel bar`, a port per route group, `--json` and exit codes, `bowel daemon`
- [Gateway mode](../gateway.md): one computer as the gateway of the LAN's TVs, consoles and phones, for people and agents

## For developers

These stay in the repository:

- [How it works and where the code is](../architecture.md)
- [What each system has, and how far each has been tried](../platform-parity.md)
- [What stays off the proxy: the LAN, Tailscale, VPNs](../dev-network.md)
- [Changelog](../../CHANGELOG.md), in Chinese

A page here changes with the feature it describes, in the same pull request. To fix one, follow the link at its foot to the file on GitHub.
