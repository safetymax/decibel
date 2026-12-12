#!/usr/bin/env bash
# Four synthetic accounts on a temporary local server. No user profile or installed binary is touched.
set -euo pipefail
cd "$(dirname "$0")/../.."
export PATH=$HOME/.local/go/bin:$PATH
D=$(mktemp -d)
runner=$(mktemp --suffix=.mjs client/.site-shots.XXXXXX)
cleanup() {
  if [[ -n ${web:-} ]]; then kill "$web" 2>/dev/null || true; fi
  if [[ -n ${srv:-} ]]; then kill "$srv" 2>/dev/null || true; fi
  rm -f "$runner"
  rm -rf "$D"
}
trap cleanup EXIT
(cd server && go build -o "$D/decibel-dev" ./cmd/decibel)
printf '[server]\nname = "Friday Club"\ndescription = "Games, music and bad puns since 2019."\n' > "$D/decibel.toml"
(cd "$D" && exec ./decibel-dev --dev --listen 127.0.0.1:7712 --data . --config ./decibel.toml > server.log 2>&1) &
srv=$!
(cd client && exec node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 5423 --strictPort > "$D/vite.log" 2>&1) &
web=$!
for i in $(seq 1 80); do
  if grep -q 'claim link' "$D/server.log" && curl -fs -o /dev/null http://127.0.0.1:5423/; then break; fi
  sleep 0.25
done
kill -0 "$web" "$srv"
LINK=$(grep -o 'decibel://[^ ]*' "$D/server.log" | head -1)
mkdir -p site/public/shots
cp tools/site/shots.mjs "$runner"
(cd client && timeout 180 node "${runner##*/}" "$LINK" http://127.0.0.1:5423 ../site/public/shots)
