#!/bin/sh
# Decibel Server installer for Linux: PCs, rented servers (VPS), Raspberry Pi 4/5 and NAS boxes
# (64-bit x86 or ARM). Run it again any time to update.
#
#   curl -fsSL https://github.com/safetymax/decibel-releases/releases/download/server-latest/install.sh | sh
#
# Options: --name "My Server"   name shown to friends
#          --system             install for the whole machine (/opt/decibel, needs root/sudo)
#          --dir DIR            install somewhere else (default ~/decibel-server)
#          --tailscale          use Tailscale for the address and certificate
#          --no-service         don't set up autostart (just install)
#          --accept-host-notice confirm the host notice without asking (for scripted setups)
set -eu

BASE=${DECIBEL_INSTALL_BASE:-https://github.com/safetymax/decibel-releases/releases/download/server-latest}
NAME=""
SYSTEM=0
DIR=""
TAILSCALE=0
SERVICE=1
ACCEPT=0

say()  { printf '%s\n' "$*"; }
step() { printf '\n\033[1;38;5;210m==>\033[0m %s\n' "$*"; }
die()  { printf '\n\033[1;31mProblem:\033[0m %s\n' "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
  case "$1" in
    --name) NAME=${2:-}; shift 2 ;;
    --system) SYSTEM=1; shift ;;
    --dir) DIR=${2:-}; shift 2 ;;
    --tailscale) TAILSCALE=1; shift ;;
    --no-service) SERVICE=0; shift ;;
    --accept-host-notice) ACCEPT=1; shift ;;
    -h|--help) sed -n '2,13p' "$0" 2>/dev/null || true; exit 0 ;;
    *) die "unknown option $1 (try --help)" ;;
  esac
done

say ""
say "  Decibel Server installer"
say "  Your own place to chat and talk with friends. No company in the middle."
say ""

# Host notice (same text as tools/server-install/HOST-NOTICE.txt; release-server.sh checks they match).
host_notice() {
cat <<'NOTICE'
DECIBEL SERVER - HOST NOTICE

Decibel has no central service and no project-wide moderation. Whoever runs
a Decibel server is its operator (the "host") and is responsible for it.

By installing and running Decibel Server you confirm:

1. You run this server yourself. The Decibel developers do not operate,
   see or moderate your server, its members or its content, and they cannot
   remove anything from it.

2. You moderate it. You decide who joins, you set the rules, and you act on
   content that is illegal or harmful, especially when someone reports it
   to you. Decibel gives you the tools: invites, roles, bans, timeouts,
   deleting messages, a raid lock and an audit log.

3. You follow the laws that apply to you. Depending on where you live and
   who uses your server, this can include data protection law (in the EU
   the GDPR: you are responsible for your members' data on your server) and
   rules for services that store other people's content (in the EU the
   Digital Services Act: for example, a way to report illegal content and
   acting on such reports). Put a contact for your members in your
   server's description or rules.

4. No warranty. Decibel is free software under the GNU Affero General
   Public License, version 3 (AGPL-3.0). It is provided as is, without
   warranty, to the extent permitted by law. Keep backups.

---

DEUTSCH (Kurzfassung)

Decibel hat keinen zentralen Dienst und keine projektweite Moderation. Wer
einen Decibel-Server betreibt, ist dessen Betreiber und dafuer
verantwortlich. Mit der Installation bestaetigst du: Du betreibst den Server
selbst; die Decibel-Entwickler sehen und moderieren ihn nicht. Du moderierst
ihn und gehst gegen rechtswidrige Inhalte vor, besonders wenn sie dir
gemeldet werden. Du haeltst die fuer dich geltenden Gesetze ein (z. B. DSGVO
und Digital Services Act). Decibel ist freie Software unter der AGPL-3.0 und
wird ohne Gewaehr bereitgestellt, soweit gesetzlich zulaessig.
NOTICE
}

[ "$(uname -s)" = "Linux" ] || die "this installer is for Linux. On Windows, use Decibel-Server-Setup.exe."
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  armv7l|armv6l) die "this is a 32-bit system. On a Raspberry Pi, install the 64-bit Raspberry Pi OS first." ;;
  *) die "unsupported processor: $(uname -m)" ;;
esac

if command -v curl >/dev/null 2>&1; then fetch() { curl -fsSL "$1" -o "$2"; }
elif command -v wget >/dev/null 2>&1; then fetch() { wget -q "$1" -O "$2"; }
else die "needs curl or wget (e.g. sudo apt install curl)"; fi
command -v sha256sum >/dev/null 2>&1 || die "needs sha256sum (coreutils)"
command -v base64 >/dev/null 2>&1 || die "needs base64 (coreutils)"

SUDO=""
if [ "$SYSTEM" = 1 ]; then
  if [ "$(id -u)" != 0 ]; then command -v sudo >/dev/null 2>&1 || die "--system needs root (or sudo)"; SUDO=sudo; fi
  DIR=${DIR:-/opt/decibel}
else
  DIR=${DIR:-$HOME/decibel-server}
fi

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

# New installs: the host confirms they run and moderate the server (updates skip this).
if [ ! -f "$DIR/decibel" ] && [ "$ACCEPT" != 1 ]; then
  step "You run this server"
  host_notice | sed 's/^/   /'
  if (: < /dev/tty > /dev/tty) 2>/dev/null; then
    printf '\n   Type yes if you run and moderate this server yourself and have read the notice: ' > /dev/tty
    read -r ANSWER < /dev/tty || ANSWER=""
    case "$ANSWER" in yes|YES|Yes|y|Y|ja|Ja|j|J) ;; *) die "not installed: the host notice was not confirmed." ;; esac
  else
    die "no terminal to ask in. Read the notice above, then run again with: sh -s -- --accept-host-notice"
  fi
fi

step "Finding the newest version"
fetch "$BASE/latest-server.json" "$TMP/latest.json" || die "couldn't download $BASE/latest-server.json (internet connection?)"
# The manifest is base64 inside the signed file; the server binary checks the signature on updates.
MAN=$(sed -n 's/.*"manifest": *"\([^"]*\)".*/\1/p' "$TMP/latest.json" | base64 -d)
VER=$(printf '%s' "$MAN" | sed -n 's/.*"version":"\([^"]*\)".*/\1/p')
ENTRY=$(printf '%s' "$MAN" | sed -n "s/.*\"linux-$ARCH\":{\"url\":\"\([^\"]*\)\",\"sha256\":\"\([0-9a-f]*\)\".*/\1 \2/p")
[ -n "$ENTRY" ] || die "version $VER has no build for linux-$ARCH"
URL=${ENTRY% *}
SUM=${ENTRY#* }
say "   Decibel Server $VER for linux-$ARCH"

step "Downloading"
fetch "$URL" "$TMP/decibel" || die "download failed: $URL"
echo "$SUM  $TMP/decibel" | sha256sum -c --quiet - || die "the download is damaged (checksum mismatch). Try again."
chmod 755 "$TMP/decibel"

step "Installing into $DIR"
$SUDO mkdir -p "$DIR/data"
UPDATE=0
[ -f "$DIR/decibel" ] && UPDATE=1
$SUDO install -m 755 "$TMP/decibel" "$DIR/decibel"
host_notice > "$TMP/HOST-NOTICE.txt" && $SUDO install -m 644 "$TMP/HOST-NOTICE.txt" "$DIR/HOST-NOTICE.txt"

if [ ! -f "$DIR/decibel.toml" ]; then
  if [ -z "$NAME" ] && [ -r /dev/tty ]; then
    printf '   What should your server be called? [%s] ' "Decibel Server"
    read -r NAME < /dev/tty || NAME=""
  fi
  NAME=${NAME:-Decibel Server}
  ESC=$(printf '%s' "$NAME" | sed 's/\\/\\\\/g; s/"/\\"/g')
  MODE=files
  [ "$TAILSCALE" = 1 ] && MODE=tailscale
  cat > "$TMP/decibel.toml" <<TOML
# Decibel Server settings. Most of these can be changed in the admin panel.
[server]
name = "$ESC"
listen = "0.0.0.0:7700"
data_dir = "$DIR/data"

[tls]
mode = "$MODE"

[admin]
enabled = true
local_listen = "127.0.0.1:7701"
daily_backup = true
backup_keep = 7
TOML
  $SUDO install -m 600 "$TMP/decibel.toml" "$DIR/decibel.toml"
  say "   Settings written to $DIR/decibel.toml"
fi

if [ "$SYSTEM" = 1 ]; then
  if ! id decibel >/dev/null 2>&1; then $SUDO useradd --system --home "$DIR" --shell /usr/sbin/nologin decibel 2>/dev/null || true; fi
  $SUDO chown -R decibel: "$DIR/data" "$DIR/decibel.toml" 2>/dev/null || true
fi

STARTED=0
if [ "$SERVICE" = 1 ] && command -v systemctl >/dev/null 2>&1; then
  step "Starting Decibel and setting it to start with the computer"
  if [ "$SYSTEM" = 1 ]; then
    $SUDO tee /etc/systemd/system/decibel.service >/dev/null <<UNIT
[Unit]
Description=Decibel Server
After=network-online.target
Wants=network-online.target

[Service]
User=decibel
WorkingDirectory=$DIR
ExecStart=$DIR/decibel --config $DIR/decibel.toml
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
UNIT
    $SUDO systemctl daemon-reload
    $SUDO systemctl enable decibel >/dev/null 2>&1
    $SUDO systemctl restart decibel && STARTED=1
  else
    mkdir -p "$HOME/.config/systemd/user"
    cat > "$HOME/.config/systemd/user/decibel.service" <<UNIT
[Unit]
Description=Decibel Server
After=network-online.target

[Service]
WorkingDirectory=$DIR
ExecStart=$DIR/decibel --config $DIR/decibel.toml
Restart=always
RestartSec=3

[Install]
WantedBy=default.target
UNIT
    if systemctl --user daemon-reload 2>/dev/null; then
      systemctl --user enable decibel >/dev/null 2>&1 || true
      systemctl --user restart decibel && STARTED=1
      # Keep running after you log out (and start at boot without logging in).
      loginctl enable-linger "$(id -un)" 2>/dev/null || say "   Note: to keep Decibel running when you're logged out, run: sudo loginctl enable-linger $(id -un)"
    fi
  fi
fi
if [ "$STARTED" = 0 ] && [ "$SERVICE" = 1 ]; then
  step "Starting Decibel"
  (cd "$DIR" && nohup "$DIR/decibel" --config "$DIR/decibel.toml" >> "$DIR/data/server.log" 2>&1 &)
  STARTED=1
  say "   Started in the background (no systemd here: it won't start by itself after a reboot)."
  say "   Start it again with: cd $DIR && nohup ./decibel --config decibel.toml &"
fi

LINK=""
if [ "$STARTED" = 1 ]; then
  i=0
  while [ $i -lt 40 ]; do
    if (command -v curl >/dev/null && curl -fs -o /dev/null http://127.0.0.1:7701/admin/) || (command -v wget >/dev/null && wget -q -O /dev/null http://127.0.0.1:7701/admin/); then break; fi
    i=$((i + 1)); sleep 0.25
  done
  # Run as the server's own user, so the database keeps the right owner.
  AS=""
  if [ "$SYSTEM" = 1 ]; then
    if [ "$(id -u)" = 0 ]; then AS="runuser -u decibel --"; else AS="sudo -u decibel"; fi
  fi
  LINK=$(cd "$DIR" && $AS "$DIR/decibel" admin-link --config "$DIR/decibel.toml" 2>/dev/null | grep -o 'http://[^ ]*' || true)
fi

say ""
if [ "$UPDATE" = 1 ]; then say "  Decibel Server is updated to $VER."; else say "  Decibel Server $VER is installed."; fi
say ""
if [ -n "$LINK" ]; then
  say "  Open the admin panel (works once, for 10 minutes):"
  say ""
  printf '    \033[1;38;5;222m%s\033[0m\n' "$LINK"
  say ""
  say "  It shows how your server is doing and the link that makes you its owner."
  say "  On a rented server (VPS), first run this on your own computer, then open the link there:"
  say "    ssh -L 7701:127.0.0.1:7701 $(id -un)@<this server's address>"
fi
say ""
if [ "$SYSTEM" = 1 ]; then say "  New sign-in link any time:  sudo -u decibel $DIR/decibel admin-link --config $DIR/decibel.toml"
else say "  New sign-in link any time:  $DIR/decibel admin-link --config $DIR/decibel.toml"; fi
[ "$TAILSCALE" = 1 ] && say "  Tailscale: make sure 'tailscale up' ran on this machine; friends join your tailnet."
say "  Friends need port 7700 (TCP and UDP) open in your router; Decibel asks the router itself (UPnP)."
say ""
