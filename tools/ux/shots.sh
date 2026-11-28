#!/usr/bin/env bash
# UX review screenshots (tools/ux/shots.mjs): a fresh --dev server "Friday Club" on :7714, vite on :5424.
# Usage: tools/ux/shots.sh <outdir>
set -euo pipefail
cd "$(dirname "$0")/../.."
OUT=${1:?outdir}; mkdir -p "$OUT"
export PATH=$HOME/.local/go/bin:$PATH
(cd server && go build -o ../data/decibel-dev ./cmd/decibel)
D=data/uxshots
{ [ -f $D.pid ] && kill "$(cat $D.pid)" 2>/dev/null; } || true; sleep 0.3
rm -rf $D && mkdir -p $D
printf '[server]\nname = "Friday Club"\ndescription = "Games, music and bad puns since 2019."\n' > $D/decibel.toml
(cd $D && exec ../decibel-dev --dev --listen 127.0.0.1:7714 --data . --config ./decibel.toml > server.log 2>&1) &
echo $! > $D.pid
(cd client && setsid pnpm exec vite --port 5424 --strictPort > ../$D/vite.log 2>&1 &)
trap 'rm -f client/.ux-shots.mjs; kill "$(cat '$D'.pid)" 2>/dev/null || true; pkill -f "[v]ite --port 5424" || true' EXIT
for i in $(seq 1 80); do grep -q "claim link" $D/server.log 2>/dev/null && curl -s -o /dev/null http://127.0.0.1:5424/ && break; sleep 0.25; done
LINK=$(grep -o 'decibel://[^ ]*' $D/server.log | head -1)
cp tools/ux/shots.mjs client/.ux-shots.mjs
(cd client && UX_ONLY="${UX_ONLY:-}" node .ux-shots.mjs "$LINK" http://127.0.0.1:5424 "$OUT" < /dev/null)
