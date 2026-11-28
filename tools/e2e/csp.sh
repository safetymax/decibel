#!/usr/bin/env bash
# Runs e2e scripts against the BUILT client under the desktop app's CSP (tools/e2e/csp-serve.mjs on :5423)
# and fails if the browser reported any CSP violation. Each script gets a fresh --dev server on :7711.
# Usage: tools/e2e/csp.sh <outdir> script.mjs [script.mjs ...]   (set NOBUILD=1 to reuse client/dist)
set -uo pipefail
cd "$(dirname "$0")/../.."
OUT=${1:?outdir}; shift
mkdir -p "$OUT"
export PATH=$HOME/.local/go/bin:$PATH
[ -n "${NOBUILD:-}" ] || (cd client && pnpm -s build > "$OUT/build.log" 2>&1) || { echo "client build failed"; exit 1; }
(cd server && go build -o ../data/decibel-dev ./cmd/decibel) || exit 1
fail=0
for s in "$@"; do
  name=$(basename "$s" .mjs)
  { [ -f data/vtest.pid ] && kill "$(cat data/vtest.pid)" 2>/dev/null; } || true; sleep 0.3
  rm -rf data/vtest && mkdir -p data/vtest "$OUT/$name"
  (cd data/vtest && exec ../decibel-dev --dev --listen 127.0.0.1:7711 --data . --config ./decibel.toml > server.log 2>&1) &
  echo $! > data/vtest.pid
  node tools/e2e/csp-serve.mjs 5423 http://127.0.0.1:7711 "$OUT/$name" > "$OUT/$name/serve.log" 2>&1 &
  SP=$!
  for i in $(seq 1 50); do grep -q "claim link" data/vtest/server.log 2>/dev/null && curl -s -o /dev/null http://127.0.0.1:5423/ && break; sleep 0.2; done
  LINK=$(grep -o 'decibel://[^ ]*' data/vtest/server.log | head -1)
  cp "$s" client/.csp-e2e.mjs
  (cd client && timeout 300 node .csp-e2e.mjs "$LINK" http://127.0.0.1:5423 "$OUT/$name" < /dev/null > "$OUT/$name/run.log" 2>&1); rc=$?
  rm -f client/.csp-e2e.mjs
  kill $SP "$(cat data/vtest.pid)" 2>/dev/null; wait $SP 2>/dev/null
  v=$(grep -c . "$OUT/$name/csp-violations.log" 2>/dev/null); v=${v:-0}
  if [ $rc -ne 0 ] || [ "$v" != 0 ]; then fail=1; echo "FAIL $name (exit $rc, $v CSP violations)"; tail -3 "$OUT/$name/run.log"; head -c 1500 "$OUT/$name/csp-violations.log"; echo
  else echo "ok   $name"; fi
done
exit $fail
