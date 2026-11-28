# Decibel

Chat, voice and screen share for friends and communities. No company in the middle: servers are
run by the people who host them, accounts are keys on your own device.

- Website: https://decibelchat.de
- Downloads: https://github.com/safetymax/decibel-releases/releases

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
