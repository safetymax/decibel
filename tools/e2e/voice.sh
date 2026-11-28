#!/usr/bin/env bash
# Headless browser checks against a fresh --dev server on 127.0.0.1:7711 and vite on :5422
# (started if missing). Default script: voice.mjs (two clients must hear each other).
# Usage: tools/e2e/voice.sh [outdir] [script.mjs]   (e.g. tools/e2e/voice.sh /tmp/x tools/e2e/home.mjs). No GUI.
set -euo pipefail
cd "$(dirname "$0")/../.."
OUT=${1:-/tmp/decibel-voice-e2e}
mkdir -p "$OUT"
export PATH=$HOME/.local/go/bin:$PATH
(cd server && go build -o ../data/decibel-dev ./cmd/decibel)
{ [ -f data/vtest.pid ] && kill "$(cat data/vtest.pid)" 2>/dev/null; } || true; sleep 0.3
rm -rf data/vtest && mkdir -p data/vtest
[ -f data/vtest.pid ] && kill "$(cat data/vtest.pid)" 2>/dev/null || true
(cd data/vtest && exec ../decibel-dev --dev --listen 127.0.0.1:7711 --data . --config ./decibel.toml > server.log 2>&1) &
echo $! > data/vtest.pid
if ! curl -s -o /dev/null http://127.0.0.1:5422/; then
  (cd client && setsid pnpm exec vite --port 5422 --strictPort > "$OUT/vite.log" 2>&1 &)
fi
for i in $(seq 1 50); do grep -q "claim link" data/vtest/server.log 2>/dev/null && curl -s -o /dev/null http://127.0.0.1:5422/ && break; sleep 0.2; done
LINK=$(grep -o 'decibel://[^ ]*' data/vtest/server.log | head -1)
cp "${2:-tools/e2e/voice.mjs}" client/.voice-e2e.mjs
trap 'rm -f client/.voice-e2e.mjs; kill "$(cat data/vtest.pid)" 2>/dev/null || true' EXIT
(cd client && node .voice-e2e.mjs "$LINK" http://127.0.0.1:5422 "$OUT")
