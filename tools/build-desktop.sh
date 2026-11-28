#!/usr/bin/env bash
# Build the desktop app for this OS. Linux needs: libwebkit2gtk-4.1-dev build-essential libssl-dev
# libayatana-appindicator3-dev librsvg2-dev libsoup-3.0-dev  (see docs/BUILD-WINDOWS.md for Windows)
set -euo pipefail
cd "$(dirname "$0")/../desktop"
export PATH="$HOME/.cargo/bin:$HOME/.local/bin:$PATH"  # .local/bin: patchelf (pip) for the AppImage GStreamer plugin
# Voice (libwebrtc) needs clang 21; ALSA headers may live in ~/.local/alsa-dev when not installed system-wide.
if command -v clang-21 >/dev/null; then export CC=clang-21 CXX=clang++-21; fi
if ! pkg-config --exists alsa 2>/dev/null && [ -d "$HOME/.local/alsa-dev/root" ]; then
  export PKG_CONFIG_PATH="$HOME/.local/alsa-dev/root/usr/lib/x86_64-linux-gnu/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
fi
../client/node_modules/.bin/tauri build "$@"
ls -1 src-tauri/target/release/bundle/*/ 2>/dev/null
