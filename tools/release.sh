#!/usr/bin/env bash
# Build release binaries for the download page.
# Usage: tools/release.sh <version>
# Writes dist/release/<version>/ (binaries + SHA256SUMS) and site/src/data/releases.json.
# The same binary is the server and the local client (`decibel client`).
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$HOME/.local/go/bin:$PATH"
ver="${1:?usage: tools/release.sh <version>}"
out="dist/release/$ver"
rm -rf "$out"; mkdir -p "$out"

pnpm -C client build >/dev/null
find server/cmd/decibel/dist -mindepth 1 ! -name index.html -delete 2>/dev/null || true
cp -r client/dist/. server/cmd/decibel/dist/

for t in linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64; do
  os="${t%/*}"; arch="${t#*/}"
  name="decibel-$os-$arch"; [ "$os" = windows ] && name="$name.exe"
  echo "building $name"
  (cd server && GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.Version=$ver" -o "../$out/$name" ./cmd/decibel) \
    || (cd server && GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "../$out/$name" ./cmd/decibel)
done
git checkout -q -- server/cmd/decibel/dist/index.html 2>/dev/null || true

# Desktop installers, if they have been built.
b=desktop/src-tauri/target/release/bundle
for f in "$b"/appimage/*.AppImage "$b"/deb/*.deb "$b"/nsis/*.exe; do
  [ -f "$f" ] && cp "$f" "$out/"
done

(cd "$out" && sha256sum * > SHA256SUMS.tmp && mv SHA256SUMS.tmp SHA256SUMS)

python3 -I - "$ver" "$out" <<'PY'
import sys, os, json, datetime
ver, out = sys.argv[1], sys.argv[2]
sums = dict(l.split()[::-1] for l in open(os.path.join(out, "SHA256SUMS")).read().splitlines())
server, client = [], []
for f in sorted(sums):
    p = os.path.join(out, f)
    base = {"file": f, "size": os.path.getsize(p), "sha256": sums[f], "url": f"downloads/{ver}/{f}"}
    if f.startswith("decibel-"):
        _, osn, arch = f.removesuffix(".exe").split("-")
        server.append({**base, "os": {"darwin": "macos"}.get(osn, osn), "arch": {"amd64": "x64"}.get(arch, arch), "kind": "server"})
    elif f.endswith((".AppImage", ".deb", ".exe")):
        osn = "windows" if f.endswith(".exe") else "linux"
        client.append({**base, "os": osn, "arch": "arm64" if "arm64" in f or "aarch64" in f else "x64", "kind": "installer"})
json.dump({"version": ver, "date": datetime.date.today().isoformat(), "server": server, "client": client},
          open("site/src/data/releases.json", "w"), indent=2)
open("site/src/data/releases.json", "a").write("\n")
PY

# Serve the files from the local preview (gitignored).
mkdir -p site/public/downloads
rm -rf "site/public/downloads/$ver"; cp -r "$out" "site/public/downloads/$ver"
echo "done: $out"
