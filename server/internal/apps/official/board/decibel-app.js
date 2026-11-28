// Decibel app SDK: include this in an app page (a host-installed app channel).
// The page runs sealed (no network of its own); everything goes through the Decibel client:
//
//   const me = await decibel.me()                 // { token, name, server, channel }
//   const names = await decibel.names()           // { token: { name, avatar } }
//   const { data, fetched_at } = await decibel.feed('releases')   // JSON the server fetched (manifest "feeds")
//   const { items } = await decibel.list('bugs')  // records members added (manifest "collections")
//   await decibel.add('bugs', { title, text })    // add one, as the viewer
//   decibel.open('https://...')                   // open a link in the browser
//   decibel.on('changed', ({ collection }) => …)  // someone added a record
//   decibel.on('theme', (t) => …)                 // client colors; applied as CSS variables automatically
// Live shared state (manifest "state": {}), one small JSON object per app channel / voice activity:
//   const { state, rev, at } = await decibel.state()
//   await decibel.setState({ cur: { playing: true } }, rev)   // JSON merge patch; rev (optional) = only if unchanged
//   decibel.on('state', ({ state, rev, by, at, mine }) => …)  // every change, from anyone (mine = my own)
//   decibel.now()                                  // the server's clock in ms (sync playback on it)
// Video (manifest "embeds": ["youtube"]); the client draws the player above the app:
//   const v = await decibel.preview(link)          // { id, title, author, start, image (data: URL) }
//   decibel.player.load({ youtube: v.id, start: 0, playing: true }); .play() .pause() .seek(sec) .hide()
//   decibel.on('player', ({ state, time, duration, video }) => …)  // 'playing' | 'paused' | 'ended' | ...
//   (await decibel.me()).context                   // 'channel' or 'voice' (an activity in a voice room)
// Live apps (manifest "live": true): who has it open, and small messages to them right now (not stored):
//   await decibel.viewers()                        // [token, ...]; decibel.on('viewers', ({ viewers }) => …)
//   decibel.signal({ x, y })                       // <= 4 KB; decibel.on('signal', ({ data, by }) => …)
// Log (manifest "log": {}): append-only entries, e.g. whiteboard strokes or game moves:
//   const { id } = await decibel.log.add(entry)    // <= 4 KB JSON; decibel.on('log', ({ id, by, entry, mine }) => …)
//   const { entries, more } = await decibel.log.list(afterId)   // [{ id, by, entry, at }], 500 per page
//   decibel.log.remove(id)  /  decibel.log.clear()  // own entries / moderators; events 'log.removed', 'log.cleared'
//   await decibel.ready                            // { bridge, calls, client } of the viewer's Decibel
//   decibel.supports('add')                        // false on clients too old for a call: show a note instead
// A call the viewer's client doesn't know fails with { code: 'unsupported', msg } (never hangs).
;(function () {
  const pending = new Map()
  const handlers = { changed: [], theme: [], state: [], player: [], viewers: [], signal: [], log: [], 'log.removed': [], 'log.cleared': [] }
  let next = 1
  let skew = 0 // server clock minus ours
  function call(name, args) {
    return new Promise((resolve, reject) => {
      const id = next++
      pending.set(id, { resolve, reject })
      parent.postMessage({ decibel: 1, id, call: name, args }, '*')
      setTimeout(() => { if (pending.delete(id)) reject({ code: 'timeout', msg: 'Decibel did not answer' }) }, 30000)
    })
  }
  function applyTheme(t) {
    const r = document.documentElement.style
    for (const [k, v] of Object.entries(t)) if (v) r.setProperty('--' + k.replace(/[A-Z]/g, (c) => '-' + c.toLowerCase()), v)
    document.documentElement.dataset.themed = '1'
  }
  addEventListener('message', (e) => {
    if (e.source !== parent) return
    const m = e.data
    if (!m || m.decibel !== 1) return
    if (m.id && pending.has(m.id)) {
      const p = pending.get(m.id)
      pending.delete(m.id)
      m.ok ? p.resolve(m.result) : p.reject(m.error)
      return
    }
    if (m.event === 'theme' && m.theme) applyTheme(m.theme)
    const arg = m.event === 'theme' ? m.theme : m.event === 'player' ? m.player : m
    for (const fn of handlers[m.event] ?? []) fn(arg)
  })
  // Clients before 0.5.2 don't answer 'hello': they have bridge 1 with these calls.
  const OLD = { bridge: 1, calls: ['me', 'names', 'feed', 'list', 'add', 'open'], client: 'older' }
  let info = OLD
  const ready = call('hello').then((h) => (info = h), () => (info = OLD))
  window.decibel = {
    ready,
    supports: (name) => info.calls.includes(name),
    me: () => call('me'),
    names: () => call('names'),
    feed: (name) => call('feed', { name }),
    list: (collection) => call('list', { collection }),
    add: (collection, doc) => call('add', { collection, doc }),
    open: (url) => call('open', { url }),
    on: (event, fn) => { (handlers[event] ??= []).push(fn) },
    state: () => {
      const t0 = Date.now()
      return call('state.get').then((r) => call('now').then((n) => { skew = n - (t0 + Date.now()) / 2; return r }, () => r))
    },
    setState: (patch, rev) => call('state.set', rev === undefined ? { patch } : { patch, rev }),
    now: () => Date.now() + skew,
    preview: (url) => call('preview', { url }),
    viewers: () => call('viewers'),
    signal: (data) => call('signal', { data }),
    log: {
      add: (entry) => call('log.add', { entry }),
      list: (after) => call('log.list', { after: after || 0 }),
      remove: (id) => call('log.remove', { id }),
      clear: () => call('log.clear'),
    },
    player: {
      load: (o) => call('player.load', o),
      play: () => call('player.play'),
      pause: () => call('player.pause'),
      seek: (time) => call('player.seek', { time }),
      hide: () => call('player.hide'),
    },
  }
})()
