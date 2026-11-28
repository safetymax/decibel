---
title: Bot cookbook
nav: Cookbook
order: 4.5
summary: Small complete bots for common jobs - welcome messages, commands, roles from buttons, reminders - to copy and change.
---

Each recipe is a whole `bot.mjs` for the [Hello Bot setup](/developers/bots/#run-it): same folder, same library, same `DECIBEL_INVITE`. Give each bot its own folder, because the folder's `bot.key` is the bot's account.

## Welcome new members

Greets people in `#general` when they join. `members.update` also arrives when someone's roles change, so the bot remembers who it has already seen.

```js
import { Bot } from './decibel-bot.mjs'

const bot = new Bot({ invite: process.env.DECIBEL_INVITE, name: 'Doorbell' })
const seen = new Set()

bot.on('ready', (welcome) => {
  for (const m of welcome.members) seen.add(m.token)
})

bot.on('event', async (type, data) => {
  if (type !== 'members.update' || !data.member || seen.has(data.member.token)) return
  seen.add(data.member.token)
  const general = bot.channels.find((c) => c.name === 'general')
  if (general) await bot.send(general.id, `Welcome, <@${data.member.token}>! Say hi and have a look around.`)
})

bot.start()
```

## Commands with arguments

`!roll 2d6` rolls dice. The same pattern works for any `!command argument` bot.

```js
import { Bot } from './decibel-bot.mjs'

const bot = new Bot({ invite: process.env.DECIBEL_INVITE, name: 'Dice', status: 'Type !roll 2d6' })

bot.on('message', async (m) => {
  const [cmd, arg = '1d6'] = m.body.trim().split(/\s+/)
  if (cmd !== '!roll') return
  const match = /^(\d{1,2})d(\d{1,3})$/.exec(arg)
  if (!match) return m.reply('Try `!roll 2d6`: up to 99 dice with up to 999 sides.')
  const [n, sides] = [Number(match[1]), Number(match[2])]
  const rolls = Array.from({ length: n }, () => 1 + Math.floor(Math.random() * sides))
  await m.reply(`${rolls.join(' + ')} = **${rolls.reduce((a, b) => a + b, 0)}**`)
})

bot.start()
```

## Pick a role with a button

Members press a button to get or drop a role, for example "Valheim" for a game group. The bot's role needs **Manage roles** and must be above the roles it hands out (Server settings > Roles). Make the roles first, with exactly these names.

```js
import { Bot } from './decibel-bot.mjs'

const ROLES = ['Valheim', 'Minecraft', 'Board games']
// Button ids: 1-32 characters of A-Z a-z 0-9 _ . : - (no spaces), so each role gets a short id.
const idOf = (name) => name.toLowerCase().replace(/[^a-z0-9]+/g, '-')
const bot = new Bot({ invite: process.env.DECIBEL_INVITE, name: 'Roles' })
let roles = []
const members = new Map() // token -> member (with its role ids), kept up to date

bot.on('ready', (welcome) => {
  roles = welcome.roles
  for (const m of welcome.members) members.set(m.token, m)
})
bot.on('event', (type, data) => {
  if (type === 'members.update' && data.member) members.set(data.member.token, data.member)
})

bot.on('message', async (m) => {
  if (m.body.trim() !== '!roles') return
  const buttons = ROLES.map((name) => ({ id: idOf(name), label: name, style: 'secondary' }))
  await m.reply('Press a game to get its role. Press it again to drop it.', { buttons })
})

bot.on('press', async (p) => {
  const role = roles.find((r) => idOf(r.name) === p.button)
  if (!role) return
  const has = members.get(p.by)?.roles?.includes(role.id)
  try {
    await bot.request('role.assign', { token: p.by, role_id: role.id, on: !has })
    await p.reply(`<@${p.by}> ${has ? 'dropped' : 'got'} **${role.name}**.`)
  } catch (e) {
    await p.reply(`I can't change that role (${e.code}). Is my role above it, with Manage roles?`)
  }
})

bot.start()
```

## Reminders

`!remind 10m stretch your legs` answers in the same channel after the time is up. The reminders live in the bot's memory, so they are gone if it restarts; write them to a file if they must survive.

```js
import { Bot } from './decibel-bot.mjs'

const bot = new Bot({ invite: process.env.DECIBEL_INVITE, name: 'Reminder' })
const UNIT = { s: 1, m: 60, h: 3600 }

bot.on('message', async (m) => {
  const match = /^!remind (\d+)([smh]) (.+)$/s.exec(m.body.trim())
  if (!match) return
  const secs = Number(match[1]) * UNIT[match[2]]
  if (secs > 7 * 86400) return m.reply('Up to 7 days, please.')
  await m.react('⏰')
  setTimeout(() => bot.send(m.channel_id, `<@${m.author}> reminder: ${match[3]}`, { reply_to: m.id }), secs * 1000)
})

bot.start()
```

## Only post, never read: webhooks

To post into a channel from a script, a game server or GitHub, you don't need a bot at all. A [webhook](/developers/webhooks/) is one address that accepts messages, with no key and no connection to keep open.

## Anything else

Every call in the [protocol reference](/developers/protocol/) works through `bot.request(call, data)`, and every event arrives on `bot.on('event', (type, data) => ...)`. When a call fails, `e.code` says why (for example `forbidden` when the bot's role lacks a permission) and `e.retryMs` how long to wait when it was too fast.
