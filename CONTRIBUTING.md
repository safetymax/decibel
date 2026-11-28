# Contributing

Thanks for looking. Decibel is small and young; issues and pull requests are welcome.

## The principles
Every change keeps these:
- **No company in the middle.** Nothing every user depends on, nothing phones home (no analytics).
- **Your identity is yours.** Keys live on your device; profiles are signed by you.
- **Security first.** DMs are end-to-end encrypted, a changed server key is always shown, content
  from others that runs in your app is sandboxed or declarative.
- **No paywalls, hosts in control, hosting stays easy** (one program, a setup wizard).
- **Privacy by default.** Sharing things like game activity or typing is opt-in or switchable.
- **Plain, calm UI.** Plain words, no emojis in the interface (icons are SVG), no surprise sounds,
  no flashing (photosensitivity), reduced motion respected.

## Building
- Server: Go (`cd server && go build ./cmd/decibel`). `decibel --dev` runs a local test server.
- Client: Svelte 5 with pnpm (`pnpm install`, `pnpm -C client dev`).
- Desktop app: Tauri 2 (`tools/build-desktop.sh --no-bundle`; native voice needs clang 21, see
  [docs/BUILD-WINDOWS.md](docs/BUILD-WINDOWS.md) for Windows).

## Tests
Every feature comes with tests: Go tests (`go test ./...` in `server/`), vitest (`pnpm -C client test`),
and headless browser checks in `tools/e2e/` (`tools/e2e/voice.sh <outdir> tools/e2e/<name>.mjs`).
Please run the ones that touch your change.

## Bots and apps
To build a bot or an app channel you don't need to change Decibel at all:
see [the developer docs](https://decibelchat.de/developers/).

## License
By contributing you agree that your contribution is licensed under the AGPL-3.0 like the rest.
