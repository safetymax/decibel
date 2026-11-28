// Hello Bot: answers "!hello" with a button and notices who pressed it.
//   npm install
//   DECIBEL_INVITE='decibel://host:7700/?fp=...&i=...' node bot.mjs
// Walkthrough: https://decibelchat.de/developers/bots/   (raw.mjs does the same without the library)
import { Bot } from './decibel-bot.mjs'

const bot = new Bot({
  invite: process.env.DECIBEL_INVITE,
  keyFile: process.env.DECIBEL_KEY_FILE ?? 'bot.key', // the bot's account: keep this file, keep it secret
  name: 'Hello Bot',
  status: 'Type !hello',
  plain: !!process.env.DECIBEL_PLAIN, // only for a local `decibel --dev` test server
})

bot.on('ready', (w) => console.log(`Connected to "${w.server?.name}" as ${bot.token}`))
bot.on('error', (e) => console.error(e.message))

bot.on('message', async (m) => {
  if (m.body.trim() !== '!hello') return
  await m.reply('Hello! I am a bot. Press the button.', { buttons: [{ id: 'wave', label: 'Wave back', style: 'primary' }] })
})

bot.on('press', async (p) => {
  if (p.button !== 'wave') return
  await bot.request('react.toggle', { message_id: p.message_id, emoji: '👋' })
  await p.reply(`<@${p.by}> waved back.`)
})

bot.start()
