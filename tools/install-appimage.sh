#!/usr/bin/env bash
# Install a Decibel AppImage for this user: ~/Applications/Decibel.AppImage + menu entry + decibel:// links.
#   tools/install-appimage.sh dist/desktop/0.1.1/Decibel_0.1.1_amd64.AppImage
# The app updates itself in place afterwards (the update bar).
set -euo pipefail
SRC=${1:?path to Decibel_<ver>_amd64.AppImage}
mkdir -p ~/Applications ~/.local/share/applications ~/.local/share/icons/hicolor/128x128/apps
install -m755 "$SRC" ~/Applications/Decibel.AppImage
install -m644 "$(dirname "$0")/../desktop/src-tauri/icons/128x128.png" ~/.local/share/icons/hicolor/128x128/apps/decibel.png
cat > ~/.local/share/applications/decibel.desktop <<EOF
[Desktop Entry]
Type=Application
Name=Decibel
Comment=Group chat, without the middleman
Exec=$HOME/Applications/Decibel.AppImage %u
Icon=decibel
StartupWMClass=app.decibel.desktop
Terminal=false
Categories=Network;Chat;
MimeType=x-scheme-handler/decibel;
EOF
update-desktop-database ~/.local/share/applications 2>/dev/null || true
xdg-mime default decibel.desktop x-scheme-handler/decibel
echo "Installed ~/Applications/Decibel.AppImage (menu: Decibel)"
