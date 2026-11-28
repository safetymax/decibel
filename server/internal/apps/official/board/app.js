// Board: a shared whiteboard. Everything on it is a log entry (decibel.log), replayed in order:
//   { t: 's', c, w, p: [x0, y0, dx1, dy1, ...] }   a stroke (board coordinates 1600 x 1000, deltas after the first point)
//   { t: 'n', id, x, y, text, c }                 a sticky note      { t: 'm', id, x, y } moved
//   { t: 'e', id, text } edited                     { t: 'd', id } removed
// While someone draws, their stroke goes out live as signals (not stored) so others see it grow; their
// pointer too. Undo removes your newest entry; Clear (moderators) empties the board.
;(async function () {
  const $ = (id) => document.getElementById(id)
  const W = 1600, H = 1000
  const INKS = ['#2a2433', '#e0554a', '#e2a72e', '#4a86c5', '#4f9d69', '#8a62b8']
  const NOTES = ['#fbe58f', '#bfe0f7', '#ffc9bd', '#c9ebc4']
  const ink = $('ink').getContext('2d'), liveCtx = $('live').getContext('2d')
  let me = null, names = {}
  let tool = 'pen', color = INKS[0], width = 3
  let entries = [] // [{ id, by, entry }]
  const live = new Map() // by|sid -> { c, w, pts }
  const seen = new Set()

  function say(text, err) {
    const m = $('msg'); m.textContent = text || ''; m.hidden = !text; m.classList.toggle('err', !!err)
    if (text && !err) setTimeout(() => { if (m.textContent === text) m.hidden = true }, 3000)
  }
  const fail = (e) => say(e?.code === 'full' ? 'The board is full. A moderator can clear it.' : e?.code === 'forbidden' ? (e.msg || 'Not allowed.') : (e?.msg || 'That did not work.'), true)

  // ---- toolbar ----
  for (const c of INKS) {
    const b = document.createElement('button')
    b.style.background = c; b.setAttribute('role', 'radio'); b.setAttribute('aria-label', 'Color'); b.setAttribute('aria-checked', String(c === color))
    b.onclick = () => { color = c; for (const x of $('colors').children) x.setAttribute('aria-checked', String(x === b)) }
    $('colors').append(b)
  }
  for (const b of document.querySelectorAll('.tool')) b.onclick = () => { tool = b.dataset.tool; for (const x of document.querySelectorAll('.tool')) x.classList.toggle('on', x === b); $('stage').className = 'stage mode-' + tool }
  for (const b of document.querySelectorAll('.size')) b.onclick = () => { width = Number(b.dataset.w); for (const x of document.querySelectorAll('.size')) x.classList.toggle('on', x === b) }
  $('stage').className = 'stage mode-pen'

  // ---- drawing ----
  function drawStroke(ctx, c, w, pts) {
    if (pts.length < 2) return
    ctx.strokeStyle = c; ctx.lineWidth = w; ctx.lineCap = 'round'; ctx.lineJoin = 'round'
    ctx.beginPath(); ctx.moveTo(pts[0], pts[1])
    if (pts.length === 2) ctx.lineTo(pts[0] + 0.1, pts[1])
    for (let i = 2; i < pts.length; i += 2) ctx.lineTo(pts[i], pts[i + 1])
    ctx.stroke()
  }
  const absolute = (p) => { const out = [p[0], p[1]]; for (let i = 2; i < p.length; i += 2) out.push(out[i - 2] + p[i], out[i - 1] + p[i + 1]); return out }
  const relative = (a) => { const out = [a[0], a[1]]; for (let i = 2; i < a.length; i += 2) out.push(a[i] - a[i - 2], a[i + 1] - a[i - 1]); return out }

  function redraw() {
    ink.clearRect(0, 0, W, H)
    const notes = new Map()
    for (const { entry: e } of entries) {
      if (!e || typeof e !== 'object') continue
      if (e.t === 's' && Array.isArray(e.p)) drawStroke(ink, e.c, e.w, absolute(e.p))
      else if (e.t === 'n') notes.set(e.id, { ...e })
      else if (e.t === 'm' && notes.has(e.id)) Object.assign(notes.get(e.id), { x: e.x, y: e.y })
      else if (e.t === 'e' && notes.has(e.id)) notes.get(e.id).text = e.text
      else if (e.t === 'd') notes.delete(e.id)
    }
    drawNotes(notes)
  }
  function drawLive() {
    liveCtx.clearRect(0, 0, W, H)
    for (const s of live.values()) drawStroke(liveCtx, s.c, s.w, s.pts)
  }

  function toBoard(ev) {
    const r = $('stage').getBoundingClientRect()
    return [Math.round(((ev.clientX - r.left) / r.width) * W), Math.round(((ev.clientY - r.top) / r.height) * H)]
  }

  let drawing = null, sendTimer = null, sentUpTo = 0, sid = 0
  $('stage').addEventListener('pointerdown', (ev) => {
    if (ev.target.closest('.note')) return
    const [x, y] = toBoard(ev)
    if (tool === 'note') { addNote(x, y); return }
    $('stage').setPointerCapture(ev.pointerId)
    drawing = { c: color, w: width, pts: [x, y], sid: ++sid }
    sentUpTo = 0
    live.set('me|' + drawing.sid, drawing)
    drawLive()
    sendTimer = setInterval(flushLive, 60)
  })
  $('stage').addEventListener('pointermove', (ev) => {
    const [x, y] = toBoard(ev)
    sendCursor(x, y)
    if (!drawing) return
    const n = drawing.pts.length
    if (Math.abs(drawing.pts[n - 2] - x) + Math.abs(drawing.pts[n - 1] - y) < 3) return
    drawing.pts.push(x, y)
    drawLive()
    if (drawing.pts.length > 700) { finish(); drawing = { c: color, w: width, pts: [x, y], sid: ++sid }; sentUpTo = 0; live.set('me|' + drawing.sid, drawing); sendTimer = setInterval(flushLive, 60) } // long strokes: several entries
  })
  const up = () => { if (drawing) finish() }
  $('stage').addEventListener('pointerup', up)
  $('stage').addEventListener('pointercancel', up)

  function flushLive() {
    if (!drawing || drawing.pts.length <= sentUpTo) return
    const from = Math.max(0, sentUpTo - 2)
    decibel.signal({ t: 'live', sid: drawing.sid, c: drawing.c, w: drawing.w, p: drawing.pts.slice(from) }).catch(() => {})
    sentUpTo = drawing.pts.length
  }
  function finish() {
    clearInterval(sendTimer); sendTimer = null
    const d = drawing; drawing = null
    flushLive.call(null)
    live.delete('me|' + d.sid)
    // keep it on the board right away; the log echo replaces it
    drawStroke(ink, d.c, d.w, d.pts)
    drawLive()
    decibel.log.add({ t: 's', sid: d.sid, c: d.c, w: d.w, p: relative(d.pts) }).catch((e) => { fail(e); redraw() })
  }

  let lastCur = 0
  function sendCursor(x, y) {
    const now = Date.now()
    if (now - lastCur < 100) return
    lastCur = now
    decibel.signal({ t: 'cur', x, y }).catch(() => {})
  }

  // ---- notes ----
  let noteSeq = 0
  function addNote(x, y) {
    const id = me.token.slice(4, 10) + '-' + Date.now().toString(36) + (noteSeq++)
    const c = NOTES[Math.floor(Math.random() * NOTES.length)]
    pendingFocus = id
    decibel.log.add({ t: 'n', id, x: Math.min(x, W - 170), y: Math.min(y, H - 90), text: '', c }).catch(fail)
  }
  let pendingFocus = null
  function drawNotes(notes) {
    const box = $('notes')
    const keep = new Set()
    for (const n of notes.values()) {
      keep.add(n.id)
      let el = box.querySelector(`[data-id="${CSS.escape(n.id)}"]`)
      if (!el) {
        el = document.createElement('div'); el.className = 'note'; el.dataset.id = n.id
        el.innerHTML = '<div class="grip"><button class="x" title="Remove note" aria-label="Remove note">×</button></div><textarea maxlength="300" aria-label="Note text" placeholder="Write here"></textarea>'
        const ta = el.querySelector('textarea')
        ta.addEventListener('change', () => decibel.log.add({ t: 'e', id: n.id, text: ta.value }).catch(fail))
        el.querySelector('.x').onclick = () => decibel.log.add({ t: 'd', id: n.id }).catch(fail)
        dragNote(el, n.id)
        box.append(el)
      }
      el.style.left = (n.x / W) * 100 + '%'
      el.style.top = (n.y / H) * 100 + '%'
      el.style.background = n.c
      const ta = el.querySelector('textarea')
      if (document.activeElement !== ta && ta.value !== n.text) ta.value = n.text || ''
      if (pendingFocus === n.id) { pendingFocus = null; ta.focus() }
    }
    for (const el of [...box.children]) if (!keep.has(el.dataset.id)) el.remove()
  }
  function dragNote(el, id) {
    const grip = el.querySelector('.grip')
    grip.addEventListener('pointerdown', (ev) => {
      if (ev.target.closest('.x')) return
      ev.preventDefault()
      grip.setPointerCapture(ev.pointerId)
      const r = $('stage').getBoundingClientRect()
      const start = { x: ev.clientX, y: ev.clientY, left: parseFloat(el.style.left), top: parseFloat(el.style.top) }
      const move = (e) => {
        el.style.left = start.left + ((e.clientX - start.x) / r.width) * 100 + '%'
        el.style.top = start.top + ((e.clientY - start.y) / r.height) * 100 + '%'
      }
      const end = () => {
        grip.removeEventListener('pointermove', move)
        const x = Math.round((parseFloat(el.style.left) / 100) * W), y = Math.round((parseFloat(el.style.top) / 100) * H)
        decibel.log.add({ t: 'm', id, x: Math.max(0, Math.min(W - 60, x)), y: Math.max(0, Math.min(H - 40, y)) }).catch(fail)
      }
      grip.addEventListener('pointermove', move)
      grip.addEventListener('pointerup', end, { once: true })
    })
  }

  // ---- others ----
  const tint = (tok) => { let h = 0; for (const ch of tok) h = (h * 31 + ch.charCodeAt(0)) >>> 0; return `hsl(${h % 360} 70% 55%)` }
  const cursors = new Map()
  function showCursor(by, x, y) {
    let c = cursors.get(by)
    if (!c) { c = { el: document.createElement('div') }; c.el.className = 'cur'; c.el.style.background = tint(by); c.el.title = names[by]?.name ?? ''; $('cursors').append(c.el); cursors.set(by, c) }
    c.el.style.left = (x / W) * 100 + '%'; c.el.style.top = (y / H) * 100 + '%'
    c.el.hidden = false
    clearTimeout(c.t); c.t = setTimeout(() => (c.el.hidden = true), 3000)
  }
  decibel.on('signal', ({ data, by }) => {
    if (!data || typeof data !== 'object') return
    if (data.t === 'cur') showCursor(by, data.x, data.y)
    if (data.t === 'live' && Array.isArray(data.p)) {
      const k = by + '|' + data.sid
      const s = live.get(k) ?? { c: data.c, w: data.w, pts: [] }
      s.pts.push(...(s.pts.length ? data.p.slice(2) : data.p))
      live.set(k, s)
      showCursor(by, data.p[data.p.length - 2], data.p[data.p.length - 1])
      drawLive()
    }
  })
  decibel.on('log', (m) => {
    if (seen.has(m.id)) return
    seen.add(m.id)
    entries.push({ id: m.id, by: m.by, entry: m.entry })
    if (entries.length > 1 && entries[entries.length - 2].id > m.id) { entries.sort((a, b) => a.id - b.id); redraw(); return }
    if (m.entry?.t === 's') { live.delete(m.by + '|' + m.entry.sid); drawLive(); drawStroke(ink, m.entry.c, m.entry.w, absolute(m.entry.p)) }
    else redraw()
  })
  decibel.on('log.removed', ({ id }) => { entries = entries.filter((e) => e.id !== id); seen.delete(id); redraw() })
  decibel.on('log.cleared', () => { entries = []; seen.clear(); live.clear(); drawLive(); redraw(); say('The board was cleared.') })
  decibel.on('viewers', ({ viewers }) => showWho(viewers))
  function showWho(v) {
    const others = (v || []).filter((t) => t !== me?.token)
    $('who').textContent = others.length ? `${others.length + 1} here` : ''
  }

  $('undo').onclick = () => {
    const mine = entries.filter((e) => e.by === me.token)
    const last = mine[mine.length - 1]
    if (!last) { say('Nothing of yours to undo.'); return }
    decibel.log.remove(last.id).catch(fail)
  }
  // two steps (the sealed frame can't show confirm dialogs): Clear -> 'Clear for everyone?' for 4 s
  let armed = null
  $('clear').onclick = () => {
    if (!armed) {
      $('clear').textContent = 'Clear for everyone?'
      armed = setTimeout(() => { armed = null; $('clear').textContent = 'Clear' }, 4000)
      return
    }
    clearTimeout(armed); armed = null; $('clear').textContent = 'Clear'
    decibel.log.clear().catch(fail)
  }

  // ---- start ----
  await decibel.ready
  if (!decibel.supports('log.add') || !decibel.supports('signal')) { $('old').hidden = false; $('wrap').hidden = true; return }
  me = await decibel.me()
  decibel.names().then((n) => (names = n), () => {})
  decibel.viewers().then(showWho, () => {})
  let after = 0
  for (;;) {
    const r = await decibel.log.list(after)
    for (const e of r.entries) { if (!seen.has(e.id)) { seen.add(e.id); entries.push(e) } after = e.id }
    if (!r.more) break
  }
  entries.sort((a, b) => a.id - b.id)
  redraw()
})()
