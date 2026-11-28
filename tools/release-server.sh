#!/usr/bin/env bash
# Build a Decibel Server release: binaries for Linux (x86-64, ARM64), Windows (console + background
# build) and macOS, a signed latest-server.json, the Windows installer and install.sh.
# Usage: tools/release-server.sh <version> "notes" [--publish]
#   Without --publish: only builds into dist/server/<version>/.
#   --publish: GitHub release server-v<version> in safetymax/decibel-releases (NOT marked latest, so
#   the desktop app's updater keeps pointing at the app) + updates the fixed `server-latest` release
#   (latest-server.json, install.sh, Decibel-Server-Setup.exe).
# Env: DECIBEL_RELEASE_BASE overrides the download base in the manifest (local tests).
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$HOME/.local/go/bin:$PATH"
VER="${1:?usage: tools/release-server.sh <version> \"notes\" [--publish]}"
NOTES="${2:-Decibel Server $VER}"
PUBLISH=0; [ "${3:-}" = "--publish" ] && PUBLISH=1
REPO=safetymax/decibel-releases
KEY="$HOME/.decibel-signing/server-release.key"
[ -f "$KEY" ] || { echo "missing $KEY (the server release key; restore it from your backup)"; exit 1; }
BASE="${DECIBEL_RELEASE_BASE:-https://github.com/$REPO/releases/download/server-v$VER}"
OUT="dist/server/$VER"
rm -rf "$OUT"; mkdir -p "$OUT/win"

echo "$VER" > server/VERSION
echo "== web client (embedded for 'decibel client')"
pnpm -C client build >/dev/null
find server/cmd/decibel/dist -mindepth 1 ! -name index.html -delete 2>/dev/null || true
cp -r client/dist/. server/cmd/decibel/dist/
trap 'git checkout -q -- server/cmd/decibel/dist/index.html 2>/dev/null || true' EXIT

build() { # os arch name [tags] [extra ldflags]
  echo "== $3"
  (cd server && GOOS="$1" GOARCH="$2" CGO_ENABLED=0 go build -trimpath -tags "${4:-}" -ldflags "-s -w -X main.Version=$VER ${5:-}" -o "../$OUT/$3" ./cmd/decibel)
}
build linux amd64 "decibel-server-$VER-linux-amd64"
build linux arm64 "decibel-server-$VER-linux-arm64"
build windows amd64 "decibel-server-$VER-windows-amd64.exe"
build windows amd64 "decibel-server-$VER-windows-amd64-gui.exe" windowsgui "-H windowsgui"
build darwin arm64 "decibel-server-$VER-darwin-arm64"
build darwin amd64 "decibel-server-$VER-darwin-amd64"

echo "== manifest"
python3 -I - "$VER" "$NOTES" "$OUT" "$BASE" <<'PY'
import sys, os, json, hashlib, datetime
ver, notes, out, base = sys.argv[1:5]
files = {}
for f in sorted(os.listdir(out)):
    if not f.startswith("decibel-server-"): continue
    plat = f[len(f"decibel-server-{ver}-"):].removesuffix(".exe")
    b = open(os.path.join(out, f), "rb").read()
    files[plat] = {"url": f"{base}/{f}", "sha256": hashlib.sha256(b).hexdigest(), "size": len(b)}
m = {"version": ver, "date": datetime.date.today().isoformat(), "notes": notes, "files": files}
json.dump(m, open(os.path.join(out, "manifest.json"), "w"), indent=2)
print("  platforms:", ", ".join(files))
PY
(cd server && go run ./cmd/releasetool sign "$KEY" "../$OUT/manifest.json" "../$OUT/latest-server.json")
rm "$OUT/manifest.json"

echo "== Windows installer"
cp "$OUT/decibel-server-$VER-windows-amd64-gui.exe" "$OUT/win/Decibel Server.exe"
cp "$OUT/decibel-server-$VER-windows-amd64.exe" "$OUT/win/decibel.exe"
cp desktop/src-tauri/icons/icon.ico "$OUT/win/icon.ico"
cp tools/server-install/side.bmp "$OUT/win/side.bmp"
sed 's/$/\r/' tools/server-install/HOST-NOTICE.txt > "$OUT/win/HOST-NOTICE.txt"
sed 's/$/\r/' LICENSE > "$OUT/win/LICENSE.txt"
makensis -V2 -DVERSION="$VER" -DSRC="$(pwd)/$OUT/win" -DOUT="$(pwd)/$OUT/Decibel-Server-Setup.exe" tools/server-install/windows.nsi
rm -rf "$OUT/win"
# install.sh carries its own copy of the host notice; it must match the file.
sh -c '. /dev/stdin; host_notice' < <(sed -n "/^host_notice() {/,/^}/p" tools/server-install/install.sh) | cmp -s - tools/server-install/HOST-NOTICE.txt \
  || { echo "install.sh host notice differs from tools/server-install/HOST-NOTICE.txt"; exit 1; }
cp tools/server-install/install.sh "$OUT/install.sh"
(cd "$OUT" && sha256sum decibel-server-* Decibel-Server-Setup.exe install.sh > SHA256SUMS)
ls -la "$OUT"

if [ "$PUBLISH" = 1 ]; then
  echo "== publishing server-v$VER (not marked latest)"
  BODY="$NOTES

**Install on Windows:** download \`Decibel-Server-Setup.exe\` from the [newest server release](https://github.com/$REPO/releases/tag/server-latest) and run it.
**Install on Linux / Raspberry Pi / VPS:**
\`\`\`
curl -fsSL https://github.com/$REPO/releases/download/server-latest/install.sh | sh
\`\`\`
**Docker (amd64 + arm64):** \`ghcr.io/safetymax/decibel-server:$VER\` (or \`:latest\`), compose file in [the docs](https://decibelchat.de/host/).
Servers update themselves from their admin panel (Updates page); Docker hosts run \`docker compose pull && docker compose up -d\`."
  gh release create "server-v$VER" -R "$REPO" --title "Decibel Server $VER" --notes "$BODY" --latest=false "$OUT"/decibel-server-* "$OUT/Decibel-Server-Setup.exe" "$OUT/SHA256SUMS"
  if ! gh release view server-latest -R "$REPO" >/dev/null 2>&1; then
    gh release create server-latest -R "$REPO" --title "Decibel Server (newest)" --latest=false --notes "Always the newest Decibel Server. Windows: Decibel-Server-Setup.exe. Linux, Raspberry Pi, VPS: \`curl -fsSL https://github.com/$REPO/releases/download/server-latest/install.sh | sh\`"
  fi
  gh release upload server-latest -R "$REPO" --clobber "$OUT/latest-server.json" "$OUT/install.sh" "$OUT/Decibel-Server-Setup.exe"
  echo "== docker image"
  if command -v docker >/dev/null && docker info >/dev/null 2>&1; then
    "$(dirname "$0")/docker/publish.sh" "$VER" || echo "WARNING: docker image push failed; run tools/docker/publish.sh $VER"
  else
    echo "WARNING: no docker access here; run tools/docker/publish.sh $VER (sg docker -c ...)"
  fi
  latest=$(gh api "repos/$REPO/releases/latest" -q .tag_name)
  echo "repo 'latest' release is still: $latest"
  case "$latest" in v*) ;; *) echo "WARNING: the desktop updater now points at $latest; fix it with: gh release edit <desktop tag> --latest" ;; esac
  # The website lists the newest downloads: rebuild + upload it (Max 2026-11-25: always automatic).
  if [ -f "$HOME/.decibel-site/strato.env" ] && [ "${PUBLISH:-}" != "--prerelease" ]; then
    "$(dirname "$0")/deploy-site.sh" --publish >/dev/null 2>&1 && echo "Website updated: https://decibelchat.de/download/" || echo "WARNING: website update failed; run tools/deploy-site.sh --publish"
  fi
fi
