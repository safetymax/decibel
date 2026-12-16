<p align="center"><img alt="decibel: self-hosted voice and chat. Your server. Your sound." src=".github/assets/banner.png" width="820"></p>

# Decibel

Chat, voice and screen share for friend groups and communities, on a server you run yourself.
No company in the middle: there is no Decibel service, no sign-up, no email, no ID check. Your account is a key on
your own device; the people you know run the server.

![A text channel in Decibel](site/public/shots/chat.png)

- **Website:** https://decibelchat.de ([how it works](https://decibelchat.de/how-it-works), [compared with Discord, Stoat, Matrix, TeamSpeak](https://decibelchat.de/compare), [FAQ](https://decibelchat.de/faq))
- **Downloads:** https://github.com/safetymax/decibel-releases/releases (desktop app for Windows and Linux; macOS coming)

## What it does
- Text channels, threads, forums, replies, reactions, pins, search
- Low-latency voice, screen sharing, watching videos together, soundboard
- End-to-end encrypted private and group messages
- Profiles, themes and name styles, with a strict check against flashing effects
- Bots, webhooks and in-app apps ([developer docs](https://decibelchat.de/developers/))
- Moderation: roles, per-channel permissions, reports, word filters, raid lock, shared ban lists
- Import a Discord server (channels, roles, optionally history)
- No usage analytics, central accounts database or paid tier. The desktop app checks GitHub for updates.

![A voice room](site/public/shots/voice.png)

## Quick start
**Join a server:** install the desktop app, open the invite link someone sent you, done. Back up your account key when the app asks.

**Host a server** (home PC, Raspberry Pi 4/5, NAS or a small VPS):
1. Download the server for your system from the [hosting guide](https://decibelchat.de/host#install) (Windows, Linux, Raspberry Pi or Docker).
2. Start it. It prints a claim link: open it in the app and you are the owner.
3. The admin panel checks whether friends can reach you and helps open the port; then send invite links.

## Build from source
- `server/`: Go. `cd server && go build ./cmd/decibel`
- `client/`: Svelte 5 + Vite. `cd client && pnpm install && pnpm dev`
- `desktop/`: Tauri 2 (Rust). `tools/build-desktop.sh` (Linux AppImage), `tools/build-desktop-windows.sh` (Windows)

## Layout
- `server/` Go server (chat, voice relay, admin panel)
- `client/` Svelte 5 client
- `desktop/` Tauri 2 desktop app (native voice, vault, networking)
- `site/` the website (Astro)
- `tools/` build, release and test scripts
- `docs/` design notes, theming, effects format and security reviews

## Contributing and security
See [CONTRIBUTING.md](CONTRIBUTING.md). Please report security problems privately: [SECURITY.md](SECURITY.md).
Build bots and apps: [developer docs](https://decibelchat.de/developers/).

## Hosting
Decibel has no central moderation. If you run a server, you run and moderate it yourself:
see [the host notice](docs/legal/HOST-NOTICE.txt).

## License
Copyright (C) 2026 the Decibel developers.

Decibel is free software: you can redistribute it and/or modify it under the terms of the GNU
Affero General Public License as published by the Free Software Foundation, version 3 of the
License, or (at your option) any later version. It is distributed WITHOUT ANY WARRANTY. See
[LICENSE](LICENSE).

Decibel is built by one developer with Claude, an AI coding assistant made by Anthropic, which
writes most of the code.
