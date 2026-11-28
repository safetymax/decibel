#!/usr/bin/env bash
# Real app screenshots for the website: a fresh --dev server named "Friday Club" on 127.0.0.1:7712,
# vite on :5423, four people chatting (tools/site/shots.mjs). Writes site/public/shots/*.png.
#   tools/site/shots.sh
set -euo pipefail
cd "$(dirname "$0")/../.."
export PATH=$HOME/.local/go/bin:$PATH
(cd server && go build -o ../data/decibel-dev ./cmd/decibel)
D=data/siteshots
{ [ -f $D.pid ] && kill "$(cat $D.pid)" 2>/dev/null; } || true; sleep 0.3
rm -rf $D && mkdir -p $D
printf '[server]\nname = "Friday Club"\ndescription = "Games, music and bad puns since 2019."\n' > $D/decibel.toml
(cd $D && exec ../decibel-dev --dev --listen 127.0.0.1:7712 --data . --config ./decibel.toml > server.log 2>&1) &
echo $! > $D.pid
(cd client && setsid pnpm exec vite --port 5423 --strictPort > ../$D/vite.log 2>&1 &)
for i in $(seq 1 80); do grep -q "claim link" $D/server.log 2>/dev/null && curl -s -o /dev/null http://127.0.0.1:5423/ && break; sleep 0.25; done
LINK=$(grep -o 'decibel://[^ ]*' $D/server.log | head -1)
mkdir -p site/public/shots
cp tools/site/shots.mjs client/.site-shots.mjs
trap 'rm -f client/.site-shots.mjs; kill "$(cat '$D'.pid)" 2>/dev/null || true; pkill -f "vite --port 5423" || true' EXIT
(cd client && timeout 180 node .site-shots.mjs "$LINK" http://127.0.0.1:5423 ../site/public/shots)
