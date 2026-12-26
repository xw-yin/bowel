# The iOS VPN tunnel's license

Bowel is licensed under the [PolyForm Noncommercial License 1.0.0](LICENSE). The VPN tunnel of the iOS app is not: Oboo Cheng (the licensor) licenses it under the **GNU General Public License, version 3 only** (`GPL-3.0-only`).

## What is under the GPL

- `mobile/bridge/`: the Go package that runs the mihomo core.
- `mobile/ios/PacketTunnel/`: the Network Extension that iOS starts, and its entitlements.
- `mobile/ios/build-tunnel.sh`: the script that builds the two into `PacketTunnel.appex`.

The full text of the license is in [mobile/bridge/LICENSE](mobile/bridge/LICENSE) and, the same, in [mobile/ios/PacketTunnel/LICENSE](mobile/ios/PacketTunnel/LICENSE).

Everything else stays under the PolyForm Noncommercial License 1.0.0, unless it says otherwise. That includes the iOS app itself and `internal/iosvpn`, the app's side of the VPN.

## Why

On the other platforms Bowel runs mihomo, which is under GPL-3.0, as a separate program and does not link it. An iOS app may start no program of its own, so there the core runs as a library inside a Network Extension. That extension links mihomo, so it is under the GPL as a whole.

## How the tunnel and the app are separate

- The tunnel is an executable of its own, `PlugIns/PacketTunnel.appex`, which iOS runs in a process of its own. The app links neither the tunnel nor mihomo.
- The app starts and stops the tunnel through iOS's own VPN interface (`NETunnelProviderManager`). It leaves the core's `config.yaml` in a folder the two share, and talks to the core's controller over a unix socket there.
- Neither uses the other's code. A test, `internal/iosvpn/license_test.go`, keeps it that way.

## What this allows

- **The tunnel.** Anyone may use, change, share and sell it, for commercial purposes too, on the terms of the GPL.
- **The rest of Bowel.** The tunnel's license gives no right to it. Commercial use needs a commercial license, as before.
- **Building the tunnel.** `build-tunnel.sh` reads three files that are not under the GPL: `mygo.json`, `mobile/ios/Bowel.entitlements` and `internal/iosvpn/swift/Sources/Iosvpn/Iosvpn.swift`. Anyone may also copy, change and share those three in order to build the tunnel or a changed version of it, for any purpose.

## Source code

The source of the tunnel in a version of the iOS app is in this repository, under that version's tag. mihomo's is at [MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo), under the version that `mobile/bridge/go.mod` names.
