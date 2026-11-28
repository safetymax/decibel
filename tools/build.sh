#!/usr/bin/env bash
# Build the web client and embed it into the server binary.
# Usage: tools/build.sh [GOOS] [GOARCH]   -> server/decibel (or dist/decibel-<os>-<arch>)
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$HOME/.local/go/bin:$PATH"
pnpm -C client build >/dev/null
find server/cmd/decibel/dist -mindepth 1 ! -name index.html -delete 2>/dev/null || true
cp -r client/dist/. server/cmd/decibel/dist/
out=server/decibel
if [ $# -ge 2 ]; then mkdir -p dist; out="dist/decibel-$1-$2"; fi
(cd server && GOOS="${1:-$(go env GOOS)}" GOARCH="${2:-$(go env GOARCH)}" CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.Version=$(cat VERSION)" -o "../$out" ./cmd/decibel)
git checkout -q -- server/cmd/decibel/dist/index.html 2>/dev/null || true
echo "$out"
