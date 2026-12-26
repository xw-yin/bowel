#!/usr/bin/env bash
# Makes the App Store's pictures, build/store/screenshots/<language>/<device>/:
# the app's screens (TestStoreShots, off screen, with demo data), each under
# a line of words (store-card.html), as JPEG, which has no alpha channel for
# App Store Connect to refuse. Needs Google Chrome and sips.
#
#   scripts/store-shots.sh [language…]     zh zh-Hant en ja
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CHROME="${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}"
OUT="$ROOT/build/store/screenshots"
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
cd "$ROOT"
[ $# -gt 0 ] || set -- zh zh-Hant en ja
for lang in "$@"; do
  BOWEL_STORE_SHOTS="$TMP/app" BOWEL_STORE_SHOTS_LANG="$lang" CGO_ENABLED=0 go test -count=1 -run '^TestStoreShots$' . >/dev/null
  for device in iphone ipad; do
    size=1206,2622; [ "$device" = iphone ] || size=2064,2752
    mkdir -p "$OUT/$lang/$device"
    for png in "$TMP/app/$lang/$device"/*.png; do
      scene="$(basename "$png" .png)"
      "$CHROME" --headless --hide-scrollbars --allow-file-access-from-files --user-data-dir="$TMP/chrome" --force-device-scale-factor=1 --window-size="$size" \
        --screenshot="$TMP/card.png" "file://$ROOT/scripts/store-card.html?$lang&$device&$scene&file://$png" >/dev/null 2>&1
      sips -s format jpeg -s formatOptions 92 "$TMP/card.png" --out "$OUT/$lang/$device/$scene.jpg" >/dev/null
    done
  done
done
sips -g pixelWidth -g pixelHeight -g hasAlpha "$OUT"/*/*/*.jpg | awk '/^\//{n++} /pixelWidth/{w=$2} /pixelHeight/{h=$2} /hasAlpha/{print w "×" h " alpha=" $2}' | sort | uniq -c
