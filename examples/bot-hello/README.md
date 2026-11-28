# Hello Bot

The smallest useful Decibel bot. It joins a server with an invite link, answers `!hello` with a
message that has a button, and notices who pressed it.

- `bot.mjs`: the bot, on the small library `decibel-bot.mjs` (a copy of `sdk/bot/decibel-bot.mjs`).
- `raw.mjs`: the same bot without the library, speaking the protocol directly.

```sh
npm install
DECIBEL_INVITE='decibel://your-server:7700/?fp=...&i=...' node bot.mjs
```

Make the invite in Decibel (server menu > Invite people). Walkthrough:
https://decibelchat.de/developers/bots/ . MIT licensed: copy it and make it yours.
