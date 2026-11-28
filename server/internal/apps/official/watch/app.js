// Watch Together: one shared queue of YouTube videos; everyone viewing this app channel or voice activity
// sees the same video at the same moment. The shared state lives on the server (decibel.state / setState);
// the client plays the video (decibel.player.*), this page only decides what plays where.
//
// State: { queue: [Item], cur: Item & { playing, pos, at } | null }
//   Item = { k (unique key), id (YouTube id), title, author, by (who added it) }
//   pos = seconds into the video at server time `at` (ms); while playing, now = pos + (serverNow - at) / 1000.
;(async function () {
  const $ = (id) => document.getElementById(id)
  const MAX_QUEUE = 40
  let S = { queue: [], cur: null }
  let rev = -1
  let me = null
  let names = {}
  let local = { state: 'idle', time: 0, duration: 0, video: '' }
  let loadedId = null
  let commanded = 0 // when we last told the player something (its echoes are not someone's action)
  const thumbs = {} // video id -> data: URL (or '' while loading)

  const fmt = (s) => { s = Math.max(0, Math.floor(s || 0)); const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), x = String(s % 60).padStart(2, '0'); return h ? `${h}:${String(m).padStart(2, '0')}:${x}` : `${m}:${x}` }
  const key = () => Math.random().toString(36).slice(2, 10)
  const posOf = (c) => (!c ? 0 : c.playing ? c.pos + Math.max(0, decibel.now() - c.at) / 1000 : c.pos)
  const nameOf = (t) => (t === me?.token ? 'you' : names[t]?.name ?? 'someone')

  function say(text, err) {
    const m = $('msg')
    m.textContent = text || ''
    m.hidden = !text
    m.classList.toggle('err', !!err)
    if (text && !err) setTimeout(() => { if (m.textContent === text) m.hidden = true }, 4000)
  }

  function normalize(st) {
    const q = Array.isArray(st?.queue) ? st.queue.filter((i) => i && typeof i.id === 'string') : []
    const c = st?.cur && typeof st.cur.id === 'string' ? st.cur : null
    return { queue: q, cur: c }
  }

  function apply(state, r) {
    if (r < rev) return
    S = normalize(state)
    rev = r
    render()
    sync()
  }

  /** Change the shared state: fn(state) returns a merge patch (or null = nothing to do). Retries when
   *  someone else changed it first, so two people pressing at once never lose a change. */
  async function change(fn) {
    for (let i = 0; i < 4; i++) {
      const patch = fn(S)
      if (!patch) return
      try {
        const r = await decibel.setState(patch, rev)
        apply(r.state, r.rev)
        return
      } catch (e) {
        if (e?.code === 'conflict') { const r = await decibel.state(); apply(r.state, r.rev); continue }
        say(e?.msg || 'That did not work.', true)
        return
      }
    }
  }

  // ---- keeping the player in step with the shared state ----
  function sync() {
    const c = S.cur
    if (!c) {
      if (loadedId) { loadedId = null; decibel.player.hide() }
      return
    }
    const want = posOf(c)
    if (c.id !== loadedId) {
      loadedId = c.id
      commanded = Date.now()
      decibel.player.load({ youtube: c.id, start: want, playing: c.playing })
      return
    }
    if (local.video && local.video !== c.id) return // still switching
    const running = local.state === 'playing' || local.state === 'buffering'
    if (c.playing && !running && local.state !== 'ended') { commanded = Date.now(); decibel.player.play() }
    if (!c.playing && local.state === 'playing') { commanded = Date.now(); decibel.player.pause() }
    if (local.video === c.id && local.state !== 'buffering' && Date.now() - commanded > 1500 && Math.abs(local.time - want) > 1.5) {
      commanded = Date.now()
      decibel.player.seek(want)
    }
  }

  decibel.on('player', (p) => {
    local = p
    renderBar()
    const c = S.cur
    if (!c || (p.video && p.video !== c.id)) return
    if (p.state === 'ended') { advance(c.k); return }
    if (Date.now() - commanded < 1500) return // our own command echoing back
    // Someone used the player's own buttons: share it with everyone.
    if (p.state === 'paused' && c.playing) change((s) => s.cur?.k === c.k && { cur: { playing: false, pos: p.time, at: decibel.now() } })
    else if (p.state === 'playing' && !c.playing) change((s) => s.cur?.k === c.k && { cur: { playing: true, pos: p.time, at: decibel.now() } })
  })

  // ---- actions ----
  function startItem(item, pos = 0) {
    return { k: item.k, id: item.id, title: item.title, author: item.author ?? '', by: item.by, playing: true, pos, at: decibel.now() }
  }
  function advance(k) {
    change((s) => {
      if (!s.cur || s.cur.k !== k) return null // someone else moved on already
      const [n, ...rest] = s.queue
      return n ? { cur: startItem(n), queue: rest } : { cur: null }
    })
  }
  function playPause() {
    change((s) => s.cur && { cur: { playing: !s.cur.playing, pos: posOf(s.cur), at: decibel.now() } })
  }
  function seekTo(sec) {
    change((s) => s.cur && { cur: { pos: Math.max(0, Math.min(sec, local.duration || sec)), at: decibel.now() } })
  }

  $('add').addEventListener('submit', async (e) => {
    e.preventDefault()
    const link = $('link').value.trim()
    if (!link) return
    $('addbtn').disabled = true
    say('Looking it up…')
    try {
      const v = await decibel.preview(link)
      if (v.image) thumbs[v.id] = v.image
      const item = { k: key(), id: v.id, title: v.title || 'YouTube video', author: v.author || '', by: me.token }
      let full = false
      await change((s) => {
        if (!s.cur) return { cur: startItem(item, v.start || 0) }
        if (s.queue.length >= MAX_QUEUE) { full = true; return null }
        return { queue: [...s.queue, item] }
      })
      if (full) say(`The queue is full (${MAX_QUEUE}). Remove something first.`, true)
      else { say(`Added “${item.title}”.`); $('link').value = '' }
    } catch (err) {
      say(err?.msg || 'That link did not work.', true)
    } finally {
      $('addbtn').disabled = false
    }
  })
  $('pp').addEventListener('click', playPause)
  $('back').addEventListener('click', () => seekTo(posOf(S.cur) - 10))
  $('fwd').addEventListener('click', () => seekTo(posOf(S.cur) + 10))
  $('next').addEventListener('click', () => S.cur && advance(S.cur.k))
  $('track').addEventListener('click', (e) => {
    if (!local.duration) return
    const r = e.currentTarget.getBoundingClientRect()
    seekTo(((e.clientX - r.left) / r.width) * local.duration)
  })
  $('track').addEventListener('keydown', (e) => {
    if (e.key === 'ArrowLeft') seekTo(posOf(S.cur) - 5)
    if (e.key === 'ArrowRight') seekTo(posOf(S.cur) + 5)
  })

  // ---- drawing ----
  function renderBar() {
    const c = S.cur
    if (!c) return
    const t = posOf(c), d = local.video === c.id ? local.duration : 0
    $('tnow').textContent = fmt(t)
    $('tdur').textContent = d ? fmt(d) : '–:––'
    $('fill').style.width = d ? `${Math.min(100, (t / d) * 100)}%` : '0'
    $('track').setAttribute('aria-valuenow', String(Math.floor(t)))
    if (d) $('track').setAttribute('aria-valuemax', String(Math.floor(d)))
  }

  function render() {
    const c = S.cur
    $('now').hidden = !c
    if (c) {
      $('ntitle').textContent = c.title
      $('nmeta').textContent = [c.author, `added by ${nameOf(c.by)}`].filter(Boolean).join(' · ')
      $('pp').title = $('pp').ariaLabel = c.playing ? 'Pause' : 'Play'
      $('ppicon').innerHTML = c.playing ? '<path d="M7 5h4v14H7zM13 5h4v14h-4z"/>' : '<path d="M8 5v14l11-7z"/>'
      renderBar()
    }
    const ol = $('queue')
    ol.replaceChildren()
    for (const it of S.queue) {
      const li = document.createElement('li')
      li.className = 'item'
      const img = document.createElement(thumbs[it.id] ? 'img' : 'div')
      img.className = 'thumb'
      if (thumbs[it.id]) { img.src = thumbs[it.id]; img.alt = '' }
      const txt = document.createElement('div')
      const tt = document.createElement('div'); tt.className = 'ititle'; tt.textContent = it.title
      const meta = document.createElement('div'); meta.className = 'faint small'; meta.textContent = [it.author, `added by ${nameOf(it.by)}`].filter(Boolean).join(' · ')
      txt.append(tt, meta)
      const acts = document.createElement('div'); acts.className = 'iacts'
      const play = document.createElement('button'); play.textContent = 'Play now'
      play.onclick = () => change((s) => { const i = s.queue.findIndex((x) => x.k === it.k); return i < 0 ? null : { cur: startItem(s.queue[i]), queue: s.queue.filter((x) => x.k !== it.k) } })
      const rm = document.createElement('button'); rm.textContent = 'Remove'
      rm.onclick = () => change((s) => s.queue.some((x) => x.k === it.k) && { queue: s.queue.filter((x) => x.k !== it.k) })
      acts.append(play, rm)
      li.append(img, txt, acts)
      ol.append(li)
    }
    $('qcount').textContent = S.queue.length ? `${S.queue.length} video${S.queue.length === 1 ? '' : 's'}` : ''
    $('empty').hidden = S.queue.length > 0
    $('empty').textContent = c ? 'Nothing queued. Paste another link to play it next.' : 'Paste a YouTube link above to start. Everyone here sees the same video at the same moment.'
    fetchThumbs()
  }

  // Thumbnails for videos others added (the server looks them up; a few at a time).
  let fetching = false
  async function fetchThumbs() {
    if (fetching) return
    fetching = true
    try {
      for (const it of S.queue.slice(0, 12)) {
        if (it.id in thumbs) continue
        thumbs[it.id] = ''
        try { const v = await decibel.preview('https://youtu.be/' + it.id); if (v.image) { thumbs[it.id] = v.image; render() } } catch {}
        await new Promise((r) => setTimeout(r, 800))
      }
    } finally { fetching = false }
  }

  // ---- start ----
  await decibel.ready
  if (!decibel.supports('state.get') || !decibel.supports('player.load')) {
    $('old').hidden = false
    $('add').hidden = true
    return
  }
  me = await decibel.me()
  if (me.context === 'voice') document.body.classList.add('voice')
  decibel.names().then((n) => { names = n; render() }, () => {})
  decibel.on('state', (m) => apply(m.state, m.rev))
  const r = await decibel.state()
  apply(r.state, r.rev)
  setInterval(() => { renderBar(); sync() }, 1000)
})()
