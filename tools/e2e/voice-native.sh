#!/usr/bin/env bash
# Native voice check: Go test relay + two Rust engines (test tones, null output). No audio devices, no GUI.
set -euo pipefail
cd "$(dirname "$0")/../.."
export PATH=$HOME/.local/go/bin:$HOME/.cargo/bin:$PATH
if command -v clang-21 >/dev/null; then export CC=clang-21 CXX=clang++-21; fi
if ! pkg-config --exists alsa 2>/dev/null && [ -d "$HOME/.local/alsa-dev/root" ]; then
  export PKG_CONFIG_PATH="$HOME/.local/alsa-dev/root/usr/lib/x86_64-linux-gnu/pkgconfig"
fi
(cd server && go build -o ../data/testrelay ./internal/voice/testrelay)
data/testrelay --listen 127.0.0.1:7801 > data/testrelay.log 2>&1 &
RELAY=$!
trap 'kill $RELAY 2>/dev/null || true' EXIT
sleep 0.5
(cd desktop/voice-core && CARGO_TARGET_DIR=../target-voice cargo run -q --example "${EXAMPLE:-relay_check}" -- http://127.0.0.1:7801)
