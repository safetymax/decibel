#!/usr/bin/env bash
# Two people who share NO server become friends by friend link and exchange E2EE DMs.
# Fresh --dev servers on 127.0.0.1:7711 (Alice) and 127.0.0.1:7712 (Bob), vite on :5422. Headless.
# Usage: tools/e2e/friendlink.sh [outdir] [script.mjs]  (script gets: linkA linkB base outdir; e.g. profile-two.mjs)
set -euo pipefail
cd "$(dirname "$0")/../.."
OUT=${1:-/tmp/decibel-friendlink}
mkdir -p "$OUT"
export PATH=$HOME/.local/go/bin:$PATH
(cd server && go build -o ../data/decibel-dev ./cmd/decibel)
pids=()
for p in 7711 7712; do
  { [ -f data/v$p.pid ] && kill "$(cat data/v$p.pid)" 2>/dev/null; } || true
  rm -rf data/v$p && mkdir -p data/v$p
  (cd data/v$p && exec ../decibel-dev --dev --listen 127.0.0.1:$p --data . --config ./decibel.toml > server.log 2>&1) &
  echo $! > data/v$p.pid; pids+=($!)
done
trap 'kill ${pids[*]} 2>/dev/null || true; rm -f client/.fl-e2e.mjs' EXIT
curl -s -o /dev/null http://127.0.0.1:5422/ || (cd client && setsid pnpm exec vite --port 5422 --strictPort > "$OUT/vite.log" 2>&1 &)
for i in $(seq 1 50); do grep -q "claim link" data/v7711/server.log 2>/dev/null && grep -q "claim link" data/v7712/server.log 2>/dev/null && curl -s -o /dev/null http://127.0.0.1:5422/ && break; sleep 0.2; done
A=$(grep -o 'decibel://[^ ]*' data/v7711/server.log | head -1)
B=$(grep -o 'decibel://[^ ]*' data/v7712/server.log | head -1)
cp "${2:-tools/e2e/friendlink.mjs}" client/.fl-e2e.mjs
(cd client && node .fl-e2e.mjs "$A" "$B" http://127.0.0.1:5422 "$OUT")
