#!/usr/bin/env bash
# Admin panel in the desktop app's own window (UX review H6), checked inside the real webview:
# a self-signed TLS server on 127.0.0.1:7716 (the case that needed an SSH tunnel before), a sign-in
# code from `decibel admin-link`, then the app's self-test opens the admin window and reports that the
# sign-in POST body arrived, the cookie stayed in Rust, the overview loaded, and the main window
# can't use the admin scheme. Build the app first: tools/build-desktop.sh --no-bundle
set -uo pipefail
cd "$(dirname "$0")/../.."
BIN=${1:-desktop/src-tauri/target/release/decibel-desktop}
export PATH=$HOME/.local/go/bin:$PATH
(cd server && go build -o ../data/decibel-dev ./cmd/decibel) || exit 1
D=data/admintls
{ [ -f $D.pid ] && kill "$(cat $D.pid)" 2>/dev/null; } || true; sleep 0.3
rm -rf $D && mkdir -p $D
printf '[server]\nlisten = "127.0.0.1:7716"\n[tls]\nmode = "self"\n[admin]\nenabled = true\nlocal_listen = "127.0.0.1:7717"\n' > $D/decibel.toml
(cd $D && exec ../decibel-dev --data . --config ./decibel.toml > server.log 2>&1) &
echo $! > $D.pid
H=$(mktemp -d)
trap 'kill "$(cat '$D'.pid)" 2>/dev/null || true; rm -rf "$H"' EXIT
for i in $(seq 1 50); do grep -q fingerprint $D/server.log 2>/dev/null && curl -s -o /dev/null http://127.0.0.1:7717/admin/ && break; sleep 0.2; done
FP=$(grep -m1 -o 'fingerprint [0-9A-Fa-f-]*' $D/server.log | cut -d' ' -f2 | tr -d '-')
FRAG=$(cd $D && ../decibel-dev admin-link --config ./decibel.toml --data . | grep -o 'http://[^ ]*' | sed 's/.*#//')
[ -n "$FP" ] && [ -n "$FRAG" ] || { echo "no fingerprint or link"; cat $D/server.log; exit 1; }
OUT=$(HOME=$H XDG_CONFIG_HOME=$H/.config XDG_DATA_HOME=$H/.local/share XDG_CACHE_HOME=$H/.cache DECIBEL_SELFTEST=1 \
  DECIBEL_SELFTEST_ADMIN="127.0.0.1:7716 $FP $FRAG" timeout 120 dbus-run-session -- xvfb-run -a "$BIN" 2>/dev/null | grep '^SELFTEST ')
echo "${OUT:-SELFTEST no report (app did not finish)}"
echo "$OUT" | grep -q '"ok":true'
