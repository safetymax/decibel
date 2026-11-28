#!/usr/bin/env bash
# Browser admin panel check: a fresh --dev server (7712) with the local panel on 127.0.0.1:7713,
# `decibel admin-link` for a sign-in link, then tools/e2e/admin-panel.mjs walks every page
# (Dusk + Dawn screenshots), makes and deletes an invite. Usage: tools/e2e/admin-panel.sh [outdir]
set -euo pipefail
cd "$(dirname "$0")/../.."
OUT=${1:-/tmp/decibel-admin-e2e}
mkdir -p "$OUT"
export PATH=$HOME/.local/go/bin:$PATH
(cd server && go build -o ../data/decibel-dev ./cmd/decibel)
{ [ -f data/atest.pid ] && kill "$(cat data/atest.pid)" 2>/dev/null; } || true; sleep 0.3
rm -rf data/atest && mkdir -p data/atest
printf '[admin]\nenabled = true\nlocal_listen = "127.0.0.1:7713"\n' > data/atest/decibel.toml
(cd data/atest && DECIBEL_DISCORD_API=http://127.0.0.1:7719 exec ../decibel-dev --dev --listen 127.0.0.1:7712 --data . --config ./decibel.toml > server.log 2>&1) &
echo $! > data/atest.pid
trap 'rm -f client/.admin-e2e.mjs; kill "$(cat data/atest.pid)" 2>/dev/null || true' EXIT
for i in $(seq 1 50); do curl -s -o /dev/null http://127.0.0.1:7713/admin/ && break; sleep 0.2; done
LINK=$(cd data/atest && ../decibel-dev admin-link --config ./decibel.toml --data . | grep -o 'http://[^ ]*')
cp tools/e2e/admin-panel.mjs client/.admin-e2e.mjs
(cd client && node .admin-e2e.mjs "$LINK" "$OUT")
