#!/usr/bin/env bash
# Cross-build the Windows installer (NSIS .exe) on Linux.
# One-time: sudo apt install -y nsis lld llvm clang   (this script adds the Rust target and cargo-xwin itself)
set -euo pipefail
cd "$(dirname "$0")/../desktop"
export PATH="$HOME/.cargo/bin:$PATH"
for t in makensis lld-link llvm-rc clang; do
  command -v "$t" >/dev/null || { echo "missing $t: run  sudo apt install -y nsis lld llvm clang"; exit 1; }
done
# clang acts as the MSVC-style compiler when called as clang-cl; Ubuntu doesn't always ship that name.
# Prefer clang 21 (apt.llvm.org): libwebrtc and recent MSVC headers need a new clang.
CLANG=$(command -v clang-21 || command -v clang)
shim="$HOME/.cache/decibel-xwin-bin"
mkdir -p "$shim" && ln -sf "$CLANG" "$shim/clang-cl"
export PATH="$shim:$PATH"
export CC_x86_64_pc_windows_msvc=clang-cl CXX_x86_64_pc_windows_msvc=clang-cl
# libwebrtc needs the fully static C runtime: +crt-static in src-tauri/.cargo/config.toml, and
# build.windows.staticVCRuntime=false in tauri.conf.json (else tauri-build mixes in a dynamic UCRT
# and the link fails with missing strlen/round/...).
rustup target add x86_64-pc-windows-msvc >/dev/null
command -v cargo-xwin >/dev/null || cargo install --locked cargo-xwin
../client/node_modules/.bin/tauri build --runner cargo-xwin --target x86_64-pc-windows-msvc "$@"
ls -1 src-tauri/target/x86_64-pc-windows-msvc/release/bundle/nsis/
