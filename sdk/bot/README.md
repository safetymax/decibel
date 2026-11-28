# decibel-bot.mjs

A small library for Decibel bots in JavaScript: one file, Node 20 or newer, one package (`ws`).

```js
import { Bot } from './decibel-bot.mjs'

const bot = new Bot({ invite: process.env.DECIBEL_INVITE, name: 'Ping Bot', status: 'Type !ping' })
bot.on('message', async (m) => { if (m.body === '!ping') await m.reply('pong') })
bot.start()
```

Docs: https://decibelchat.de/developers/bots/ . MIT licensed.
