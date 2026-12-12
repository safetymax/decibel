#!/usr/bin/env bash
# Render the desktop formats, selectable variants and tray states. Run after tools/brand.mjs.
set -euo pipefail
cd "$(dirname "$0")/.."
dest=desktop/src-tauri/icons
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
(cd client && pnpm exec tauri icon ../brand/app-icon.svg -o "$tmp/native")
for f in "$dest"/*.{png,ico,icns}; do
  cp "$tmp/native/${f##*/}" "$f"
done
for variant in dusk dawn mono coral; do
  (cd client && pnpm exec tauri icon "public/app-icons/$variant.svg" -o "$tmp/$variant" -p 256)
  cp "$tmp/$variant/256x256.png" "$dest/variants/$variant.png"
done
(cd client && pnpm exec tauri icon ../brand/app-icon.svg -o "$tmp/brand" -p 32 -p 128 -p 256 -p 512)
for size in 32 128 256 512; do
  cp "$tmp/brand/${size}x$size.png" "brand/app-icon-$size.png"
done
python3 tools/gen-tray-icons.py
