---
title: Protocol reference
nav: Protocol
order: 5
summary: Frames, logging in, and the calls and events bots use most (protocol version 1).
---

## Frames

One WebSocket per connection, at `wss://host:port/ws`. Every message is a JSON text frame:

```json
{ "t": "msg.send", "id": 7, "d": { "channel_id": 2, "body": "hi" } }
```

- Requests carry an `id`; the answer has the same `id`, with `t` set to the call's name or `error`.
- Events have no `id`.
- Byte strings (keys, signatures, nonces) are unpadded base64url. Frames are at most 256 KB.
- Errors: `{ "code": "forbidden", "msg": "…", "retry_ms": 0 }`.

How to log in is described step by step under [Build a bot](/developers/bots/#3-logging-in).

## Calls bots use most

| Call | Data | Answer |
|---|---|---|
| `msg.send` | `channel_id, body, reply_to?, thread_id?, buttons?` | `{ message }` |
| `msg.edit` | `id, body, buttons?` | `{ message }` (own messages only) |
| `msg.delete` | `id` | (own messages, or with Manage messages) |
| `msg.history` | `channel_id, before_id?, limit?, thread_id?` | `{ messages }`, newest last |
| `msg.search` | `query, channel_id?` | `{ messages }` |
| `react.toggle` | `message_id, emoji` | |
| `typing` | `channel_id` | (shows "… is typing" for a few seconds) |
| `profile.set` | `doc, sig` | the signed profile, see [Build a bot](/developers/bots/#4-saying-its-a-bot) |
| `status.set` | `status: "" \| "idle" \| "dnd"` | |
| `voice.join` | `channel_id, muted?, deafened?` | `{ sdp, bitrate_kbps }`, an offer to answer |
| `voice.answer` | `sdp` | |
| `voice.leave` | | |
| `voice.card` | `message_id` (0 = none) | pins the bot's message in its voice room |
| `invite.create` | `max_uses?, role_id?` | `{ code, link }` (needs the permission) |

Moderation calls (`mod.kick`, `mod.ban`, `mod.timeout`, `mod.purge`), roles, channels, events and wikis exist too. They follow the same pattern and need the matching permission.

## Events

| Event | Data |
|---|---|
| `msg.new` | `{ message }` with `id, channel_id, author, body, reply_to, created_at, attachments, reactions, buttons?, thread_id?, webhook?` |
| `msg.edited` | `{ message }` |
| `msg.deleted` | `{ id, channel_id }` |
| `msg.pressed` | `{ message_id, channel_id, button, by }`, to the bot that owns the button only |
| `react.update` | `{ message_id, reactions }` |
| `typing` | `{ channel_id, token }` |
| `members.update` | `{ member }` or `{ removed, reason }` |
| `profile.update` | `{ token, profile, sig }` |
| `presence` | who came online or went offline |
| `voice.update` | `{ channel_id, participants, activity }` |
| `voice.offer` | `{ channel_id, sdp }`: answer with `voice.answer` |
| `voice.ended` | `{ channel_id, reason }`: kicked, moved, replaced |
| `server.update`, `state.refresh` | server settings changed / channels or roles changed (call nothing; a fresh `welcome` comes on reconnect) |

## Permissions

What a bot may do comes from its roles, the same as for people: see a channel, send, react, join voice, speak, and so on. A bot without a role has what `@everyone` has. Hosts usually give bots a "Bots" role and choose its channels.

## Limits {#limits}

Default limits; hosts can change them.

| What | Limit |
|---|---|
| Messages | 1 per second, bursts of 5. New members: 1 per 5 seconds for their first 10 minutes. |
| Message length | 4000 characters |
| Buttons | 5 per message, label up to 40 characters, id up to 32 |
| Button presses | about 30 per minute per person |
| Uploads | 25 MB per file, 200 MB per hour |

A limited call fails with `rate_limited` and `retry_ms`; wait that long.
