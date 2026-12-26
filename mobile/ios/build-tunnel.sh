#!/bin/bash
# Copyright (c) 2026 Oboo Cheng
# SPDX-License-Identifier: GPL-3.0-only
#
# Builds the iOS app's packet tunnel, the Network Extension the core runs in
# (an iOS app may start no program of its own): mobile/bridge/tunnel, bound
# with gomobile as Tunnel.framework, and PacketTunnel/PacketTunnelProvider.swift,
# into build/tunnel/<kind>/PacketTunnel.appex, which the release names in
# mygo.json's ios.extensions (.github/workflows/release.yml). Its identifier is
# the app's and ".tunnel".
#
# What the two must be signed with is in the repository, as the Flutter app's
# Xcode project had it: mobile/ios/Bowel.entitlements for the app and
# mobile/ios/PacketTunnel/PacketTunnel.entitlements for the tunnel (Network
# Extension packet-tunnel-provider, App Group group.com.willingforce.bowel). Signing
# for the App Store claims these and no more of what the provisioning profiles
# allow (build-app-store.sh); the tunnel built here carries its own in an
# ad hoc signature, so that the unsigned .ipa says what it needs to whoever
# signs it, and a simulator's build has its App Group.
#
# Usage: mobile/ios/build-tunnel.sh [device|simulator]
# VERSION and BUILD_NUMBER, when set, are the app's (default: mygo.json's version).
set -euo pipefail
cd "$(dirname "$0")/../.."
root=$PWD
kind=${1:-device}
case $kind in
# One slice each: gomobile's plain "ios" target adds the simulator's too.
device) sdk=iphoneos target=ios/arm64 triple=arm64-apple-ios ;;
simulator) sdk=iphonesimulator target=iossimulator/arm64 triple=arm64-apple-ios ;;
*)
  echo "usage: $0 [device|simulator]" >&2
  exit 2
  ;;
esac
conf() { python3 -I -c 'import json, sys; c = json.load(open(sys.argv[1])); i = c.get("ios", {}); print({"min": i.get("minimumSystemVersion", "17.0"), "version": c["version"], "id": i.get("identifier") or c["identifier"]}[sys.argv[2]])' mygo.json "$1"; }
min=$(conf min)
version=${VERSION:-$(conf version)}
build=${BUILD_NUMBER:-$version}
id="$(conf id).tunnel"
[ "$kind" = simulator ] && triple="$triple$min-simulator" || triple="$triple$min"
out=$root/build/tunnel/$kind
mkdir -p "$out"

# The App Group is written in four places, which must agree: the two
# entitlements, and the Swift of the tunnel and of the app's VPN module.
app_ent=mobile/ios/Bowel.entitlements
tunnel_ent=mobile/ios/PacketTunnel/PacketTunnel.entitlements
# (PlistBuddy: plutil's key paths split these keys at their dots.)
ent() { /usr/libexec/PlistBuddy -c "Print :$2:0" "$1"; }
group=$(ent "$tunnel_ent" com.apple.security.application-groups)
for f in "$app_ent" "$tunnel_ent"; do
  plutil -lint -s "$f"
  [ "$(ent "$f" com.apple.security.application-groups)" = "$group" ] ||
    { echo "$f: its App Group is not $group" >&2; exit 1; }
  [ "$(ent "$f" com.apple.developer.networking.networkextension)" = packet-tunnel-provider ] ||
    { echo "$f: no packet-tunnel-provider" >&2; exit 1; }
done
for f in mobile/ios/PacketTunnel/PacketTunnelProvider.swift internal/iosvpn/swift/Sources/Iosvpn/Iosvpn.swift; do
  grep -q "let groupID = \"$group\"" "$f" || { echo "$f: its groupID is not $group, the entitlements'" >&2; exit 1; }
done

# gomobile at the version mobile/bridge pins, kept in build/. It runs go from
# temporary folders, where auto-switching picks an older toolchain: pin the
# one the module resolves to.
gobin=$root/build/gomobile
goroot=$(cd mobile/bridge && go env GOROOT)
export PATH="$goroot/bin:$gobin:$PATH" GOTOOLCHAIN=local
if [ ! -x "$gobin/gomobile" ] || [ ! -x "$gobin/gobind" ]; then
  v=$(cd mobile/bridge && go list -m -f '{{.Version}}' golang.org/x/mobile)
  GOBIN=$gobin go install "golang.org/x/mobile/cmd/gomobile@$v" "golang.org/x/mobile/cmd/gobind@$v"
fi
rm -rf "$out/Tunnel.xcframework"
(cd mobile/bridge && gomobile bind -target="$target" -iosversion="$min" -trimpath -ldflags="-s -w" -tags with_gvisor -o "$out/Tunnel.xcframework" ./tunnel)
fw=$(find "$out/Tunnel.xcframework" -maxdepth 2 -name Tunnel.framework | head -1)

appex=$out/PacketTunnel.appex
rm -rf "$appex"
mkdir -p "$appex"
xcrun --sdk "$sdk" swiftc -target "$triple" -sdk "$(xcrun --sdk "$sdk" --show-sdk-path)" -O \
  -module-name PacketTunnel -parse-as-library -application-extension \
  -F "$(dirname "$fw")" -framework Tunnel -framework NetworkExtension -lresolv \
  -Xlinker -e -Xlinker _NSExtensionMain -Xlinker -dead_strip \
  mobile/ios/PacketTunnel/PacketTunnelProvider.swift -o "$appex/PacketTunnel"
platform=iPhoneOS
[ "$kind" = simulator ] && platform=iPhoneSimulator
cat >"$appex/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key><string>en</string>
	<key>CFBundleDisplayName</key><string>Bowel</string>
	<key>CFBundleExecutable</key><string>PacketTunnel</string>
	<key>CFBundleIdentifier</key><string>$id</string>
	<key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
	<key>CFBundleName</key><string>PacketTunnel</string>
	<key>CFBundlePackageType</key><string>XPC!</string>
	<key>CFBundleShortVersionString</key><string>$version</string>
	<key>CFBundleVersion</key><string>$build</string>
	<key>CFBundleSupportedPlatforms</key><array><string>$platform</string></array>
	<key>DTPlatformName</key><string>$sdk</string>
	<key>MinimumOSVersion</key><string>$min</string>
	<key>UIDeviceFamily</key><array><integer>1</integer><integer>2</integer></array>
	<key>NSExtension</key>
	<dict>
		<key>NSExtensionPointIdentifier</key><string>com.apple.networkextension.packet-tunnel</string>
		<key>NSExtensionPrincipalClass</key><string>PacketTunnel.PacketTunnelProvider</string>
	</dict>
</dict>
</plist>
EOF
plutil -lint -s "$appex/Info.plist"
codesign --force --sign - --entitlements "$tunnel_ent" --generate-entitlement-der "$appex"
echo "$appex ($id $version/$build, $(du -sh "$appex" | cut -f1))"
