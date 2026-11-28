---
title: Build an app
nav: Apps
order: 2
summary: A folder with a page and a manifest, shown as a channel or as an activity in voice rooms.
---

An app is a folder of static files: a `manifest.json`, an HTML page, and whatever scripts, styles and pictures it needs. A host installs it by copying the folder onto the server. People then add it as a channel, start it in a voice room, or both.

## The smallest app

A shared counter: everyone in the channel sees the same number, and anyone can press the button.

```text
counter/
  manifest.json
  index.html
  decibel-app.js   (copy from apps/sdk/ in the Decibel source, or from any official app)
```

`manifest.json`:

```json
{
  "id": "counter",
  "name": "Counter",
  "description": "One number everyone can count up.",
  "contexts": ["channel", "voice"],
  "state": { "max_bytes": 1024 }
}
```

`index.html`:

```html
<!doctype html>
<meta charset="utf-8">
<script src="decibel-app.js"></script>
<style>
  body { background: var(--bg); color: var(--text); font-family: var(--font); display: grid; place-items: center; height: 100vh; margin: 0; }
  button { background: var(--accent); color: var(--accent-text); border: 0; border-radius: 8px; padding: 10px 18px; font: inherit; }
</style>
<h1 id="n">0</h1>
<button id="up">Count up</button>
<script>
  const show = (s) => (document.getElementById('n').textContent = s.n ?? 0)
  decibel.on('state', (m) => show(m.state))          // someone changed it
  decibel.state().then((r) => show(r.state))          // what it is now
  document.getElementById('up').onclick = async () => {
    for (let i = 0; i < 3; i++) {                      // retry if two people press at once
      const { state, rev } = await decibel.state()
      try { await decibel.setState({ n: (state.n ?? 0) + 1 }, rev); return } catch (e) { if (e.code !== 'conflict') throw e }
    }
  }
</script>
```

## Installing it

1. Copy the folder into the server's data folder, under `apps`: for example `data/apps/counter/`. The folder name must be the app's `id`.
2. Within ten seconds the server knows it. There is no restart.
3. In Decibel: **New channel > App** and pick it, or join a voice channel, press **Activities** and start it there.

To try changes, edit the files and reload the channel (switch away and back). A local test server is one command: `decibel --dev` runs on `127.0.0.1` with sample data.

## What the page can and can't do

The page runs in a sandboxed frame with its own strict rules from the server:

- No network. `fetch`, WebSockets and loading anything from other sites are blocked. Data comes through Decibel: the server can fetch JSON for the app (`feeds`), and the app can keep shared state and small records.
- No storage and no cookies. Shared data lives in the app's state or collections on the server.
- No access to Decibel itself: not the viewer's account, keys or other channels. It sees only what the calls below hand it.
- Pictures and scripts come from the app's own folder (or `data:` addresses).

These limits are the reason a host can install an app without reading every line of it.

## The manifest

| Field | Meaning |
|---|---|
| `id` | Lowercase letters, numbers and `-`, up to 32 characters. Same as the folder name. |
| `name`, `description` | Shown when people pick the app. |
| `entry` | The page to open, default `index.html`. |
| `contexts` | `["channel"]` (default), `["voice"]`, or both. `voice` makes it an activity in voice rooms. |
| `state` | `{ "max_bytes": 16384 }` turns on live shared state (up to 16 KB). |
| `embeds` | `["youtube"]` lets the app play YouTube videos through Decibel's player. |
| `live` | `true`: the app knows who has it open and can send them small messages (signals). |
| `log` | `{ "max_entries": 20000 }`: an append-only list of entries, e.g. whiteboard strokes or game moves. |
| `feeds` | Named `https://` addresses of JSON the **server** fetches and caches, e.g. `{ "releases": { "url": "https://api.github.com/...", "every_min": 10 } }`. Viewers' addresses never reach that site. |
| `collections` | Small records members add, e.g. bug reports: `{ "bugs": { "fields": ["title", "text"], "max_chars": 3000, "per_day": 25 } }`. The host can read them with `decibel app-items`. |

## Live state

One small JSON object per app channel, or per running activity in a voice room. Changes are [JSON merge patches](https://www.rfc-editor.org/rfc/rfc7386): objects merge, `null` deletes a key, everything else replaces.

- `decibel.state()` returns `{ state, rev, at }`.
- `decibel.setState(patch, rev)` changes it. Pass the `rev` you based the change on. If someone changed it in between, the call fails with `conflict`; read again and retry.
- `decibel.on('state', ({ state, rev, by, at, mine }) => …)` fires for every change, including your own (`mine`).
- `decibel.now()` is the server's clock in milliseconds. Use it for anything time-based, like a video position, so everyone agrees.

App channels keep their state across restarts. An activity's state starts empty each time it is started and is gone when it stops or the room empties.

## Who is here, and signals

With `"live": true`, Decibel tells the server when someone has the app open.

- `decibel.viewers()` returns the tokens of everyone who has it open; `decibel.on('viewers', ({ viewers }) => …)` follows changes.
- `decibel.signal(data)` sends a small JSON message (up to 4 KB) to the others right now. Nothing is stored, so it is for things that only matter in the moment: a line while it is being drawn, a pointer, "I just arrived". Others get `decibel.on('signal', ({ data, by }) => …)`. About 30 per second per person.

## The log

With `"log"`, the app keeps a list of entries in order: everything on a whiteboard, the moves of a game. Entries are JSON up to 4 KB each, at most 4 MB per channel or activity.

- `decibel.log.add(entry)` returns `{ id }`. Ids only grow and are never reused.
- `decibel.log.list(afterId)` returns `{ entries: [{ id, by, entry, at }], more }`, 500 at a time. Load everything once, then follow `decibel.on('log', ({ id, by, entry, mine }) => …)`.
- `decibel.log.remove(id)` removes one of your own entries (moderators can remove any). `decibel.log.clear()` empties it: moderators in a channel, whoever started a voice activity there. Events: `log.removed`, `log.cleared`.

Board, the official whiteboard, is built only from these two: strokes go out as signals while they are drawn and into the log when the pen lifts.

## Playing videos

Apps can't embed YouTube themselves, because the sealed frame breaks YouTube's player. With `"embeds": ["youtube"]`, Decibel draws the player above the app and the app controls it:

```js
const v = await decibel.preview('https://youtu.be/jNQXAC9IVRw') // { id, title, author, start, image }
await decibel.player.load({ youtube: v.id, start: 0, playing: true })
decibel.on('player', ({ state, time, duration }) => …)          // 'playing', 'paused', 'ended', ...
decibel.player.pause(); decibel.player.seek(42)
```

`preview` asks the server, so a pasted link shows its title without contacting YouTube from anyone's computer. Each viewer agrees once before anything loads from YouTube. Watch Together is built this way; its source is a good example.

## Looking like Decibel

The SDK turns the viewer's colors into CSS variables and keeps them current when they switch themes: `--bg`, `--surface`, `--surface2`, `--text`, `--text2`, `--text3`, `--accent`, `--accent-text`, `--border`, `--ok`, `--warn`, `--danger`, `--radius`, `--font`, `--font-display`. Set fallbacks for when the page is opened on its own.

Keep motion calm and never flash: people with photosensitivity use Decibel.

## Older and newer Decibel versions

```js
await decibel.ready
if (!decibel.supports('state.get')) showNote('This needs a newer Decibel.')
```

A call the viewer's Decibel doesn't know fails right away with the code `unsupported`. It never hangs. All calls are listed in the [app reference](/developers/app-reference/).
