#!/bin/sh
# Renders the gallery's previews of skin packs into <out>/previews/<id>/,
# as internal/skingallery.PreviewNames names them: the covers app-light.png
# and app-dark.png (the app's main window wearing the pack), app-map-*.png
# (the same with the map open), and the texture-only window-*, map-* and
# card-*.png. thumb-light-<lang>.png and thumb-dark-<lang>.png are the covers
# small and in each language, for the app's list of skins.
#
#   scripts/skin-previews.sh <out> [id ...]     # no ids: every pack in skins/
#
# With internal/skinpack in the tree, `bowel skin render` draws each pack
# with the real engine (docs/skin-format.md, "Tooling"). Until then the app
# draws the packs it already has built in (christmas, paper) through its own
# UI (TestSkinPreviews), as app-light/app-dark only, and the others get no
# preview: the gallery shows their accent instead.
#
# SKIN_PREVIEW_CACHE=<dir> keeps each pack's previews with their key, the
# pack's files and the engine that draws them (`bowel skin key`), and renders
# only packs whose key changed; the rest are copied from the cache.
# SKIN_PREVIEW_FORCE="id ..." renders those even when their key is cached.
# SKIN_PREVIEW_ONLY_RENDERED=1 leaves cached packs out of <out>. Either way
# <out>/rendered.txt lists the packs rendered this time.
set -eu
out=${1:?usage: skin-previews.sh <out> [id ...]}
shift
mkdir -p "$out"
ids=$*
if [ -z "$ids" ]; then
  ids=$(for f in skins/*/skin.json; do basename "$(dirname "$f")"; done)
fi
for id in $ids ${SKIN_PREVIEW_FORCE:-}; do
  case $id in
    *[!a-z0-9-]* | "") echo "skin-previews: $id is not a skin id" >&2; exit 1 ;;
  esac
done
cache=${SKIN_PREVIEW_CACHE:-}
: > "$out/rendered.txt"

engine=yes
[ -d internal/skinpack ] || engine=
bin=${TMPDIR:-/tmp}/bowel-skin-previews
if [ -n "$engine" ]; then
  CGO_ENABLED=0 go build -o "$bin" .
else
  echo "skin-previews: internal/skinpack is not in this tree; drawing the built-in packs with the app" >&2
  # No `bowel skin key` yet: the app's own code, everything but skins/,
  # stands in for the engine version.
  ui=$(git ls-tree HEAD | grep -v '	skins$' | git mktree 2>/dev/null || echo none)
fi

# key <id>: what the previews of a pack depend on.
key() {
  if [ -n "$engine" ]; then
    # And which previews there are of each: t1, with the thumbnails.
    echo "$("$bin" skin key "skins/$1")-t1"
  else
    sum=$(cd "skins/$1" && find . -type f ! -name '.*' | LC_ALL=C sort | while read -r f; do
      printf '%s\n' "$f"; shasum -a 256 < "$f"
    done | shasum -a 256 | cut -c1-64)
    echo "$sum-u$ui"
  fi
}

# render <id> <dir>: every preview of a pack into dir.
render() {
  mkdir -p "$2"
  if [ -n "$engine" ]; then
    for surface in app app-map window map card; do
      for look in light dark; do
        # A light-only or dark-only pack, or one without a map, has no
        # such preview: render says so and the loop goes on.
        "$bin" skin render "skins/$1" --surface "$surface" --appearance "$look" \
          -o "$2/$surface-$look.png" || echo "skin-previews: no $surface-$look of $1"
      done
    done
    # 1280x800 at 0.4 is 512x320: a card of the list on a 2x screen.
    for look in light dark; do
      for lang in zh zh-Hant en ja; do
        "$bin" skin render "skins/$1" --surface app --appearance "$look" --lang "$lang" --scale 0.4 \
          -o "$2/thumb-$look-$lang.png" > /dev/null || echo "skin-previews: no thumb-$look-$lang of $1"
      done
    done
  else
    tmp=$(mktemp -d)
    BOWEL_SKIN_PREVIEWS="$tmp" BOWEL_SKIN_PREVIEW_IDS="$1" CGO_ENABLED=0 \
      go test -count=1 -run '^TestSkinPreviews$' -v . | grep -E 'wrote|not drawn' || true
    if [ -d "$tmp/previews/$1" ]; then cp "$tmp/previews/$1"/*.png "$2/" 2>/dev/null || true; fi
    rm -rf "$tmp"
  fi
}

for id in $ids; do
  [ -f "skins/$id/skin.json" ] || continue
  k=$(key "$id")
  forced=
  case " ${SKIN_PREVIEW_FORCE:-} " in *" $id "*) forced=yes ;; esac
  if [ -n "$cache" ] && [ -z "$forced" ] && [ "$(cat "$cache/$id/key" 2>/dev/null)" = "$k" ]; then
    echo "skin-previews: $id unchanged ($k), from the cache"
    if [ -z "${SKIN_PREVIEW_ONLY_RENDERED:-}" ]; then
      mkdir -p "$out/previews/$id"
      cp "$cache/$id"/*.png "$out/previews/$id/" 2>/dev/null || true
    fi
    continue
  fi
  echo "skin-previews: rendering $id ($k)"
  rm -rf "$out/previews/$id"
  render "$id" "$out/previews/$id"
  rmdir "$out/previews/$id" 2>/dev/null || echo "$id" >> "$out/rendered.txt"
  if [ -n "$cache" ]; then
    rm -rf "$cache/$id"
    mkdir -p "$cache/$id"
    cp "$out/previews/$id"/*.png "$cache/$id/" 2>/dev/null || true
    echo "$k" > "$cache/$id/key"
  fi
done
find "$out" -name '*.png' | sort
