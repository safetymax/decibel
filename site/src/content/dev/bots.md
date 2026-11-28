---
title: Build a bot
nav: Bots
order: 4
summary: A complete bot in a few lines, the small library behind it, and the protocol underneath.
---

A bot is a program that logs in to a server like a person does. It has its own key and joins with an invite. Its roles decide what it may do. This page walks through Hello Bot, 30 lines of JavaScript (Node 20 or newer) on a small library. It answers `!hello` with a message that has a button, and notices who pressed it.

## Run it

1. In Decibel, make an invite: server menu > **Invite people**. To limit what the bot may do, first make a role for bots (Server settings > Roles), then make the invite with that role.
2. Download [bot.mjs](/examples/bot-hello/bot.mjs), [decibel-bot.mjs](/examples/bot-hello/decibel-bot.mjs) and [package.json](/examples/bot-hello/package.json) into one folder. On any computer that can reach the server:

```sh
npm install
DECIBEL_INVITE='decibel://your-server:7700/?fp=...&i=...' node bot.mjs
```

3. Type `!hello` in a channel the bot can see.

The bot saves its key in `bot.key`. That file *is* the bot's account: keep it, and keep it secret. Delete it and the bot becomes a new member.

## The code

```js
import { Bot } from './decibel-bot.mjs'

const bot = new Bot({ invite: process.env.DECIBEL_INVITE, name: 'Hello Bot', status: 'Type !hello' })

bot.on('message', async (m) => {
  if (m.body.trim() !== '!hello') return
  await m.reply('Hello! Press the button.', { buttons: [{ id: 'wave', label: 'Wave back', style: 'primary' }] })
})

bot.on('press', async (p) => {
  if (p.button === 'wave') await p.reply(`<@${p.by}> waved back.`)
})

bot.start()
```

## The library

`decibel-bot.mjs` is one file (MIT licensed, needs the `ws` package). It joins with the invite the first time, checks the server against the invite's fingerprint on every connect, signs the bot's profile with `"bot": true`, and reconnects by itself.

| | |
|---|---|
| `new Bot({ invite, keyFile?, name?, accent?, status?, bio? })` | `keyFile` defaults to `bot.key`. |
| `bot.start()`, `bot.stop()` | Connect (and keep reconnecting), or stop. |
| `bot.on('ready', welcome => …)` | After every (re)connect. `welcome` has `server`, `channels`, `members`, `roles`, `voice`. |
| `bot.on('message', m => …)` | New messages from others. `m.reply(text, opts?)`, `m.react(emoji)`. |
| `bot.on('press', p => …)` | Someone pressed one of the bot's buttons: `p.button`, `p.by`, `p.message_id`, `p.reply(text)`. |
| `bot.on('event', (type, data) => …)` | Every event, for everything else (see the [protocol reference](/developers/protocol/#events)). |
| `bot.send(channelId, text, { reply_to?, thread_id?, buttons? })` | Returns the message. |
| `bot.edit(messageId, text, { buttons? })` | `buttons: []` removes them. |
| `bot.request(call, data)` | Any call from the protocol reference. Fails with `DecibelError` (`code`, `retryMs`). |
| `bot.setProfile({ name?, status?, … })` | Change name or status later. |
| `bot.token`, `bot.channels` | The bot's own token; channels it can see. |

**Buttons** (bots only): up to 5 per message, each `{ id, label, style?, icon? }`. `style` is `primary`, `secondary` or `danger`. When someone presses one, only the bot hears about it.

Message text is Markdown-like: `**bold**`, `*italic*`, `` `code` ``, code blocks, `<@token>` mentions someone, `<#channel id>` links a channel.

## Underneath: the protocol

You don't need this with the library, but it is short, and it is all a bot in another language needs. [raw.mjs](/examples/bot-hello/raw.mjs) is Hello Bot without the library.

### 1. The account

Every account in Decibel is an Ed25519 key pair. The public key, written as `db1-` plus its base32 form, is the account's *token*. It shows up as `author` on messages and as `by` on events.

```js
const { privateKey } = crypto.generateKeyPairSync('ed25519')
```

### 2. The invite and the fingerprint

An invite link carries the server's address, its **fingerprint** (the first 16 bytes of the SHA-256 of the server's public key, in hex) and the invite code. The bot only talks to a server that proves it holds that key. That is why a self-signed certificate is fine.

### 3. Logging in

Messages are JSON over a WebSocket at `wss://host:port/ws`: `{"t": type, "id": request id, "d": data}`. Byte strings are unpadded base64url.

1. Bot → `hello` `{ v: 1, nonce }` with 32 random bytes.
2. Server → `server_hello` `{ server_pub, nonce, sig, pow_challenge, pow_bits, name }`. Check `sig` over `"decibel-server-auth-v1\0" + your nonce + server nonce` with `server_pub`, and check the fingerprint.
3. Bot → `auth` `{ account_pub, sig, join? }`. `sig` is your signature over `"decibel-client-auth-v1\0" + server nonce + your nonce + server_pub`. The first time, add `join: { invite, accept_rules: true, pow_nonce }`. `pow_nonce` is 16 bytes so that SHA-256(`pow_challenge` + your public key + nonce) starts with `pow_bits` zero bits; it takes a moment and keeps spam accounts away.
4. Server → `welcome` with `server`, `you`, `channels`, `members`, `roles`, `voice` and more. Or `error` `{ code, msg }`.

After that, send requests with an `id` and match the answers by `id` (`t` is `error` when it failed). Frames without an `id` are events.

### 4. Saying it's a bot

A profile is a JSON document the member signs. The server checks the signature and passes the document on unchanged:

```js
const doc = JSON.stringify({ v: 1, server_fp: FP, name: 'Hello Bot', accent: '#9db7d5', bot: true, updated_at: Date.now() })
await request('profile.set', { doc, sig: b64(sign('decibel-profile-v1\0' + doc)) })
```

`"bot": true` puts the *Bot* tag next to the name. Please always set it: people should know when they talk to a program.

### 5. Events in, calls out

After the welcome, send requests (`msg.send`, `react.toggle`, …) and react to events (`msg.new`, `msg.pressed`, …), as listed in the [protocol reference](/developers/protocol/).

## Reconnecting

Connections drop: the server restarts, the network blips. Reconnect with a growing pause (1 s, 2 s, 4 s … up to a minute). Log in again without `join`; the bot is a member already.

## Voice

Bots can join voice channels and send audio (Decibel's music bot does). Voice uses WebRTC with Opus: `voice.join { channel_id }` answers with an SDP offer. Answer it with `voice.answer { sdp }`, add one Opus audio track, and answer later `voice.offer` events the same way. A bot that only sends should join with `deafened: true`. Bots can pin one of their own messages in the voice room: `voice.card { message_id }`.

## Good manners

- Answer only where you were asked, and only to commands meant for you.
- Stay inside the [rate limits](/developers/protocol/#limits). When you get `rate_limited`, wait `retry_ms`.
- Hosts decide. If a server's rules or roles say no, the bot gets `forbidden`. Don't try to work around it.

The full list of calls and events is in the [protocol reference](/developers/protocol/).
