#!/usr/bin/env bash
# Build client/olm-wasm (vodozemac for DMs) into client/src/lib/dm/olm/ (committed, so the client
# builds without Rust). Needs: rustup target add wasm32-unknown-unknown; cargo install wasm-bindgen-cli --version 0.2.130
set -euo pipefail
cd "$(dirname "$0")/../client/olm-wasm"
export PATH="$HOME/.cargo/bin:$PATH"
CARGO_TARGET_DIR=target cargo build --release --target wasm32-unknown-unknown
wasm-bindgen --target web --out-dir ../src/lib/dm/olm --out-name decibel_olm target/wasm32-unknown-unknown/release/decibel_olm.wasm
ls -la ../src/lib/dm/olm/*.wasm
