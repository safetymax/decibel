#!/usr/bin/env bash
# Build, sign and (only with --publish, after Max's OK) upload a desktop release.
#   tools/release-desktop.sh 0.1.2 "What changed"            -> builds into dist/desktop/0.1.2/, uploads nothing
#   tools/release-desktop.sh 0.1.2 "What changed" --publish  -> also creates the GitHub release in <owner>/decibel-releases
#   tools/release-desktop.sh 0.2.0 "What changed" --prerelease -> uploads as a pre-release: downloadable for testing,
#      but installed apps don't auto-update to it (they only follow the latest full release)
# Needs: gh (logged in) or DECIBEL_GH_OWNER=<github user>; the signing key in ~/.decibel-signing/decibel.key.
# Windows is built too when clang/nsis/lld/llvm are installed (tools/build-desktop-windows.sh).
set -euo pipefail
cd "$(dirname "$0")/.."
VER=${1:?version, e.g. 0.1.2}
NOTES=${2:-"Decibel $VER"}
PUBLISH=${3:-}
export PATH="$HOME/.cargo/bin:$PATH"

OWNER=${DECIBEL_GH_OWNER:-$(gh api user -q .login 2>/dev/null || true)}
[ -n "$OWNER" ] || { echo "Set DECIBEL_GH_OWNER or log in with: gh auth login"; exit 1; }
REPO="$OWNER/decibel-releases"
BASE="https://github.com/$REPO/releases"

# 1. Version everywhere the app reads it.
python3 - "$VER" <<'PY'
import json, re, sys
v = sys.argv[1]
p = 'desktop/src-tauri/tauri.conf.json'; d = json.load(open(p)); d['version'] = v
json.dump(d, open(p, 'w'), indent=2); open(p, 'a').write('\n')
p = 'desktop/src-tauri/Cargo.toml'; s = open(p).read()
open(p, 'w').write(re.sub(r'(?m)^version = "[^"]+"', f'version = "{v}"', s, count=1))
PY

# 2. Signed builds that check $BASE for updates.
export TAURI_SIGNING_PRIVATE_KEY="$(cat "$HOME/.decibel-signing/decibel.key")"
export TAURI_SIGNING_PRIVATE_KEY_PASSWORD=""
export DECIBEL_RELEASES_PAGE="$BASE/latest"
CFG="{\"plugins\":{\"updater\":{\"endpoints\":[\"$BASE/latest/download/latest.json\"]}}}"
tools/build-desktop.sh --config "$CFG"
WIN=0
if command -v clang >/dev/null && command -v makensis >/dev/null; then
  # A failed Windows build stops the release: never publish half of it.
  tools/build-desktop-windows.sh --config "$CFG" || { echo "Windows build failed: not publishing."; exit 1; }
  WIN=1
fi

# 3. Collect files + latest.json.
OUT="dist/desktop/$VER"; rm -rf "$OUT"; mkdir -p "$OUT"
B=desktop/src-tauri/target
cp "$B/release/bundle/appimage/Decibel_${VER}_amd64.AppImage"{,.sig} "$OUT/"
cp "$B/release/bundle/deb/Decibel_${VER}_amd64.deb" "$OUT/"
[ $WIN = 1 ] && cp "$B/x86_64-pc-windows-msvc/release/bundle/nsis/Decibel_${VER}_x64-setup.exe"{,.sig} "$OUT/"
python3 - "$OUT" "$VER" "$NOTES" "$BASE" "$WIN" <<'PY'
import json, os, sys, datetime
out, ver, notes, base, win = sys.argv[1:]
dl = f"{base}/download/v{ver}"
plat = {"linux-x86_64": {"signature": open(f"{out}/Decibel_{ver}_amd64.AppImage.sig").read(), "url": f"{dl}/Decibel_{ver}_amd64.AppImage"}}
if win == "1":
    plat["windows-x86_64"] = {"signature": open(f"{out}/Decibel_{ver}_x64-setup.exe.sig").read(), "url": f"{dl}/Decibel_{ver}_x64-setup.exe"}
json.dump({"version": ver, "notes": notes, "pub_date": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"), "platforms": plat},
          open(f"{out}/latest.json", "w"), indent=2)
PY
echo "Built $OUT:"; ls -1 "$OUT"

# 4. Upload only when asked (Max's OK per release).
if [ "$PUBLISH" = "--publish" ] || [ "$PUBLISH" = "--prerelease" ]; then
  PRE=""; [ "$PUBLISH" = "--prerelease" ] && PRE="--prerelease"
  # A transient API error made `repo view` fail once (0.3.1): retry before ever trying to create it.
  gh repo view "$REPO" >/dev/null 2>&1 || { sleep 5; gh repo view "$REPO" >/dev/null 2>&1; } || gh repo create "$REPO" --public --add-readme --description "Decibel desktop app releases (installers + update manifest)"
  # GitHub page body = the app's changelog entry (Dev News app channels show it); falls back to the short notes.
  BODY=$(node "$(dirname "$0")/release-notes.mjs" "$VER" 2>/dev/null || true)
  gh release create "v$VER" "$OUT"/* --repo "$REPO" --title "Decibel $VER${PRE:+ (test build)}" --notes "${BODY:-$NOTES}" $PRE
  echo "Published: $BASE/tag/v$VER"
  # The website lists the newest downloads: rebuild + upload it (Max 2026-11-25: always automatic).
  if [ -f "$HOME/.decibel-site/strato.env" ] && [ "${PUBLISH:-}" != "--prerelease" ]; then
    "$(dirname "$0")/deploy-site.sh" --publish >/dev/null 2>&1 && echo "Website updated: https://decibelchat.de/download/" || echo "WARNING: website update failed; run tools/deploy-site.sh --publish"
  fi
else
  echo "Not published. To upload (after Max's OK): $0 $VER \"$NOTES\" --publish"
fi
