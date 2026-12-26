# Privacy policy

This policy covers the Bowel apps and bowel.dev. Bowel is operated by Willingforce LLC, a limited liability company in New Mexico, USA ("we").

**We don't collect your data.** Bowel has no account, no analytics, no advertising and no crash reports sent to us. We run no proxy or VPN servers: your traffic goes to the nodes you add, never to us.

**We don't sell, use or disclose to third parties any data that goes through the VPN, for any purpose.** We never receive it.

## What stays on your device

- Your subscriptions, nodes, route groups and settings.
- Traffic totals for today and this month, the IP addresses and places found for your nodes and for your own connection, and the core's log.
- The list of recent connections. It is kept in memory only, and is gone when Bowel quits.

On a phone or a tablet, deleting the app deletes them. On a computer, delete Bowel's data folder too.

What you export, share or back up goes only where you send it: a file, a link, another device, or the WebDAV server you enter. If you connect an AI agent to Bowel on a computer, what it reads goes where that agent sends it. If you back up your device, for example to iCloud, the system may include Bowel's data.

## Whom Bowel connects to

To do its work, Bowel connects to services that others run. Each sees the IP address the request comes from, which is your own or your node's, and handles it under its own policy.

| Who | When | What they get |
|---|---|---|
| Your providers, and the addresses of rule sets and service packs you add | When you add them, and when they update | The address you added, and the name and version of the proxy core |
| Your nodes | While Bowel is on | The traffic your rules send to them |
| DNS servers | While Bowel is on | The names your apps look up. Unless you change them, these are the public servers of Tencent (`doh.pub`, `119.29.29.29`) and Alibaba (`dns.alidns.com`, `223.5.5.5`), and for some route groups those of Cloudflare and Google. You can change them under Settings › DNS |
| Cloudflare | While Bowel is running, and when you test a node | Requests that measure a node's delay and speed, and that tell where a connection leaves from. One of them goes out directly, to show your own location |
| Services with a route group of their own, such as OpenAI | When a node is tested for them | A test request, with nothing about you in it |
| jsDelivr | About once a month, and when you update the rule data | Requests for public databases of IP addresses and domains |
| bowel.dev, on GitHub Pages | When Settings › Appearance shows the skin gallery (on a TV, when you open Settings), and when you open the pack gallery; when you download a skin, or import a configuration whose skin this device doesn't have; and once a day if you use a pack from the gallery | Requests for the lists, preview pictures and files |
| GitHub | On desktop and Android, to look for a new version. On iOS the App Store does this | A request for the latest release |

## Your local network

Bowel shows itself to other devices on the same network, so that two of them can pass a configuration on. They see the device's name, which you can change, and a random number that tells this copy of Bowel apart. Nothing is handed over until you send it, and nothing is taken until you accept it. This never leaves your network. On iOS you can turn it off in the system's settings, under Local Network.

## The camera

Bowel uses the camera only to read QR codes, when you ask it to. Pictures are read on the device and not kept.

## Buying Bowel

Purchases in the App Store are handled by Apple. We get sales reports, which don't say who you are, and never your payment details.

## When you write to us

If you email us or open an issue, we use what you send to answer you, and nothing else. Issues on GitHub are public: take subscription links and passwords out of logs first. To have an email deleted, ask us.

## Children

Bowel isn't directed at children, and we don't knowingly collect data from anyone.

## Changes

When this policy changes, the new version appears on this page. Its earlier versions are in the [history of this file](https://github.com/21stware/bowel/commits/main/docs/guide/privacy.md).

## Contact

Willingforce LLC, [support@willingforce.com](mailto:support@willingforce.com)
