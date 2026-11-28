---
title: App reference
nav: App reference
order: 3
summary: Every call and event an app page can use (bridge version 3).
---

Include `decibel-app.js` in the page. It defines `window.decibel`. Every call returns a promise. A failed call rejects with `{ code, msg }`.

## Calls

| Call | Returns | Notes |
|---|---|---|
| `decibel.ready` | `{ bridge, calls, client }` | Resolves once the viewer's Decibel answered. `bridge` is 3 today. |
| `decibel.supports(name)` | `true` / `false` | Whether the viewer's Decibel knows a call, e.g. `'state.get'`. |
| `decibel.me()` | `{ token, name, server, channel, context }` | The viewer. `context` is `'channel'` or `'voice'`. |
| `decibel.names()` | `{ [token]: { name, avatar } }` | Names and pictures of the server's members. |
| `decibel.feed(name)` | `{ data, fetched_at }` | JSON the server fetched for a manifest feed. |
| `decibel.list(collection)` | `{ items: [{ id, author, doc, status, note, created_at }] }` | Newest first, up to 200. |
| `decibel.add(collection, doc)` | `{ id }` | Adds a record as the viewer. Only the collection's fields are kept. |
| `decibel.open(url)` | `true` | Opens an `https://` link in the viewer's browser. |
| `decibel.state()` | `{ state, rev, at }` | Live state (manifest `state`). |
| `decibel.setState(patch, rev?)` | `{ state, rev, at }` | JSON merge patch; with `rev`, only if nobody changed it since. |
| `decibel.now()` | number | The server's clock in ms (estimated after the first `state()`). |
| `decibel.preview(url)` | `{ id, title, author, start, image }` | A YouTube link looked up by the server. `image` is a `data:` address. Needs `embeds: ["youtube"]`. |
| `decibel.player.load({ youtube, start, playing })` | `true` | Shows Decibel's player above the app with that video. |
| `decibel.player.play()`, `.pause()`, `.seek(sec)`, `.hide()` | `true` | Controls the player. |
| `decibel.viewers()` | `[token]` | Who has the app open (manifest `live`). |
| `decibel.signal(data)` | | A JSON message (up to 4 KB) to the others with it open, not stored. |
| `decibel.log.add(entry)` | `{ id, at }` | Appends a JSON entry (up to 4 KB). Needs manifest `log`. |
| `decibel.log.list(after?)` | `{ entries, more }` | Entries after an id, oldest first, 500 at a time. |
| `decibel.log.remove(id)`, `decibel.log.clear()` | | Your own entry / everything (moderators). |

## Events

Listen with `decibel.on(name, fn)`.

| Event | Gets | When |
|---|---|---|
| `theme` | the viewer's colors | On load and whenever they change theme. Applied as CSS variables already. |
| `changed` | `{ collection }` | Someone added a record. |
| `state` | `{ state, rev, by, at, mine }` | Anyone changed the live state. |
| `viewers` | `{ viewers }` | Someone opened or closed the app. |
| `signal` | `{ data, by }` | Another viewer sent a signal. |
| `log`, `log.removed`, `log.cleared` | `{ id, by, entry, at, mine }` / `{ id }` / `{ by }` | The log changed. |
| `player` | `{ state, time, duration, video }` | The player changed state, and about twice a second while it plays. `state`: `idle`, `cued`, `buffering`, `playing`, `paused`, `ended`. |

## Error codes

| Code | Meaning |
|---|---|
| `unsupported` | The viewer's Decibel is older than this call. |
| `forbidden` | The manifest doesn't allow it, or the viewer may not (e.g. not in the voice room). |
| `conflict` | `setState` with an old `rev`: read the state again and retry. |
| `too_large` | The state would grow over its limit. |
| `rate_limited` | Too many changes: about 20 per 10 seconds per person. |
| `not_found` | No such feed, collection or video. |
| `full` | The log reached its limit. |
| `timeout` | Decibel didn't answer within 30 seconds. |
