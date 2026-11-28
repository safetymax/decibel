#!/usr/bin/env bash
# Runs the desktop app's self-test (client lib/desktop/selftest.ts) headless under Xvfb with a throwaway
# home: checks the Content Security Policy inside the real webview (IPC, WebAssembly, worker, dbnet,
# YouTube relay, and that an outside picture IS refused). Build first: tools/build-desktop.sh --no-bundle
set -uo pipefail
cd "$(dirname "$0")/../.."
BIN=${1:-desktop/src-tauri/target/release/decibel-desktop}
H=$(mktemp -d)
trap 'rm -rf "$H"' EXIT
OUT=$(HOME=$H XDG_CONFIG_HOME=$H/.config XDG_DATA_HOME=$H/.local/share XDG_CACHE_HOME=$H/.cache DECIBEL_SELFTEST=1 \
  timeout 90 dbus-run-session -- xvfb-run -a "$BIN" 2>/dev/null | grep '^SELFTEST ')
echo "${OUT:-SELFTEST no report (app did not finish)}"
echo "$OUT" | grep -q '"ok":true'
