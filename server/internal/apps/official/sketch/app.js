// Sketch & guess: one person draws a secret word, the others guess. Shared state (decibel.state):
//   { phase: 'lobby' | 'choosing' | 'drawing' | 'reveal' | 'end', rounds, round, turn, order: [token],
//     drawer, salt, hash, pattern, ends_at, scores: {token: n}, solved: [token], word }
// The word itself is never in the state while people guess: only SHA-256(salt + ':' + word). Each guesser's
// page checks guesses against the hash. Strokes travel as signals (not stored); someone who comes in late asks
// the drawer for the picture. Any page can move a stuck turn on (after ends_at), guarded by the state's rev.
;(async function () {
  const $ = (id) => document.getElementById(id)
  const W = 800, H = 600, TURN_MS = 80000, CHOOSE_MS = 15000, REVEAL_MS = 6000, ROUNDS = 3
  const INKS = ['#2a2433', '#e0554a', '#e2a72e', '#4a86c5', '#4f9d69', '#8a62b8', '#fbfaf7']
  const ctx = $('pic').getContext('2d')
  let me = null, names = {}, viewers = []
  let S = { phase: 'lobby' }, rev = -1
  let myWord = null, choices = null // the drawer's own word (never shared until the reveal)
  let strokes = [] // [{ id, c, w, pts }] what is on the canvas
  let color = INKS[0], width = 4

  // ---- small SHA-256 (crypto.subtle isn't available in every sealed frame) ----
  function sha256(str) {
    const K = [0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5, 0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174, 0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da, 0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967, 0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85, 0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070, 0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3, 0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2]
    const bytes = new TextEncoder().encode(str)
    const l = bytes.length, n = ((l + 9 + 63) >> 6) << 6
    const m = new Uint8Array(n); m.set(bytes); m[l] = 0x80
    const dv = new DataView(m.buffer); dv.setUint32(n - 4, l * 8)
    let h = [0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19]
    const w = new Uint32Array(64), r = (x, k) => (x >>> k) | (x << (32 - k))
    for (let o = 0; o < n; o += 64) {
      for (let i = 0; i < 16; i++) w[i] = dv.getUint32(o + i * 4)
      for (let i = 16; i < 64; i++) w[i] = (w[i - 16] + (r(w[i - 15], 7) ^ r(w[i - 15], 18) ^ (w[i - 15] >>> 3)) + w[i - 7] + (r(w[i - 2], 17) ^ r(w[i - 2], 19) ^ (w[i - 2] >>> 10))) | 0
      let [a, b, c, d, e, f, g, hh] = h
      for (let i = 0; i < 64; i++) {
        const t1 = (hh + (r(e, 6) ^ r(e, 11) ^ r(e, 25)) + ((e & f) ^ (~e & g)) + K[i] + w[i]) | 0
        const t2 = ((r(a, 2) ^ r(a, 13) ^ r(a, 22)) + ((a & b) ^ (a & c) ^ (b & c))) | 0
        hh = g; g = f; f = e; e = (d + t1) | 0; d = c; c = b; b = a; a = (t1 + t2) | 0
      }
      h = [h[0] + a, h[1] + b, h[2] + c, h[3] + d, h[4] + e, h[5] + f, h[6] + g, h[7] + hh].map((x) => x | 0)
    }
    return h.map((x) => (x >>> 0).toString(16).padStart(8, '0')).join('')
  }
  const norm = (s) => String(s).toLowerCase().normalize('NFKD').replace(/[^a-z0-9 ]/g, '').replace(/\s+/g, ' ').trim()
  const hashOf = (salt, word) => sha256(salt + ':' + norm(word))
  const pattern = (word) => word.split(' ').map((w) => w.length).join(' ')
  const nameOf = (t) => (t === me?.token ? 'You' : names[t]?.name ?? 'Someone')
  const shuffle = (a) => { a = [...a]; for (let i = a.length - 1; i > 0; i--) { const j = Math.floor(Math.random() * (i + 1)); [a[i], a[j]] = [a[j], a[i]] } return a }

  // ---- shared state ----
  async function change(fn) {
    for (let i = 0; i < 4; i++) {
      const patch = fn(S)
      if (!patch) return false
      try { const r = await decibel.setState(patch, rev); apply(r.state, r.rev); return true }
      catch (e) { if (e?.code === 'conflict') { const r = await decibel.state(); apply(r.state, r.rev); continue } feed(e?.msg || 'That did not work.'); return false }
    }
    return false
  }
  function apply(state, r) {
    if (r < rev) return
    const before = S
    S = state && state.phase ? state : { phase: 'lobby' }
    rev = r
    if (before.turn !== S.turn) { // a new turn: fresh canvas, forget my word unless I'm drawing this one
      strokes = []; redraw()
      if (S.drawer !== me.token) { myWord = null; choices = null }
    }
    for (const t of S.solved ?? []) if (!(before.solved ?? []).includes(t) && before.turn === S.turn) feed(`${nameOf(t)} guessed it!`, 'good')
    if (S.phase === 'reveal' && before.phase !== 'reveal') feed(S.word ? `The word was “${S.word}”.` : 'The drawer left; nobody knows the word.')
    render()
  }

  // ---- turn flow (any page may move things on; the rev check keeps it to one) ----
  const players = () => (S.order ?? []).filter((t) => viewers.includes(t))
  function startGame() {
    const order = shuffle(viewers)
    if (order.length < 2) { feed('Waiting for at least one more person.'); return }
    change(() => ({ phase: 'choosing', rounds: ROUNDS, round: 1, turn: (S.turn ?? 0) + 1, order, drawer: order[0], scores: Object.fromEntries(order.map((t) => [t, 0])), solved: [], word: null, hash: null, salt: null, pattern: null, ends_at: decibel.now() + CHOOSE_MS }))
  }
  // The next drawer: the next person in the order who is still here; passing the end starts a new round.
  function nextTurn(s) {
    const order = s.order ?? []
    if (order.filter((t) => viewers.includes(t)).length < 2) return { phase: 'end', turn: s.turn + 1, ends_at: null, drawer: null, hash: null }
    const i = order.indexOf(s.drawer)
    for (let p = i + 1; p <= i + order.length; p++) {
      const t = order[p % order.length]
      if (!viewers.includes(t)) continue
      const round = s.round + (p >= order.length ? 1 : 0)
      if (round > s.rounds) break
      return { phase: 'choosing', round, turn: s.turn + 1, drawer: t, solved: [], word: null, hash: null, salt: null, pattern: null, ends_at: decibel.now() + CHOOSE_MS }
    }
    return { phase: 'end', turn: s.turn + 1, ends_at: null, drawer: null, hash: null }
  }
  function tick() {
    const now = decibel.now()
    const left = S.ends_at ? Math.max(0, S.ends_at - now) : 0
    $('timer').textContent = S.ends_at && (S.phase === 'drawing' || S.phase === 'choosing') ? Math.ceil(left / 1000) + ' s' : ''
    $('timer').classList.toggle('low', S.phase === 'drawing' && left < 10000)
    const turn = S.turn
    if (S.phase === 'drawing' && S.drawer === me.token && left === 0) reveal(turn) // time is up: the drawer reveals
    else if (S.phase === 'reveal' && now > S.ends_at) change((s) => s.turn === turn && s.phase === 'reveal' && nextTurn(s))
    else if (S.ends_at && now > S.ends_at + 5000 && (S.phase === 'choosing' || S.phase === 'drawing')) {
      // the drawer is gone or stuck: reveal without the word, then move on
      change((s) => s.turn === turn && s.phase === S.phase && { phase: 'reveal', word: null, ends_at: decibel.now() + REVEAL_MS })
    }
  }
  function reveal(turn, word = myWord) {
    change((s) => s.turn === turn && s.phase === 'drawing' && { phase: 'reveal', word: word ?? null, ends_at: decibel.now() + REVEAL_MS })
  }
  function choose(word) {
    const salt = Math.random().toString(36).slice(2, 10)
    myWord = word; choices = null
    const turn = S.turn
    change((s) => s.turn === turn && s.phase === 'choosing' && s.drawer === me.token && { phase: 'drawing', salt, hash: hashOf(salt, word), pattern: pattern(word), ends_at: decibel.now() + TURN_MS })
  }

  // ---- guessing ----
  function close(a, b) { // one letter off
    if (Math.abs(a.length - b.length) > 1) return false
    let i = 0, j = 0, d = 0
    while (i < a.length && j < b.length) {
      if (a[i] === b[j]) { i++; j++; continue }
      if (++d > 1) return false
      if (a.length > b.length) i++; else if (b.length > a.length) j++; else { i++; j++ }
    }
    return d + (a.length - i) + (b.length - j) <= 1
  }
  $('guessform').addEventListener('submit', (e) => {
    e.preventDefault()
    const g = norm($('guess').value)
    $('guess').value = ''
    if (!g || S.phase !== 'drawing' || S.drawer === me.token || (S.solved ?? []).includes(me.token)) return
    if (hashOf(S.salt, g) === S.hash) {
      const turn = S.turn
      myWord = g
      change((s) => {
        if (s.turn !== turn || s.phase !== 'drawing' || s.solved.includes(me.token)) return null
        const solved = [...s.solved, me.token]
        const scores = { ...s.scores, [me.token]: (s.scores[me.token] ?? 0) + Math.max(20, 100 - 20 * s.solved.length), [s.drawer]: (s.scores[s.drawer] ?? 0) + 25 }
        const guessers = s.order.filter((t) => viewers.includes(t) && t !== s.drawer)
        const all = guessers.every((t) => solved.includes(t))
        return all ? { solved, scores, phase: 'reveal', word: g, ends_at: decibel.now() + REVEAL_MS } : { solved, scores }
      })
      return
    }
    // a wrong guess is shown to everyone (close calls only to the guesser)
    decibel.signal({ t: 'g', text: g.slice(0, 40) }).catch(() => {})
    feed(`<b>You</b>: ${esc(g)}`)
    if (S.pattern && myWordCandidatesClose(g)) feed('So close!', 'close')
  })
  function myWordCandidatesClose(g) { // we can't know the word, but a one-letter typo of a list word with the right hash is "close"
    for (const w of window.SKETCH_WORDS) if (close(w, g) && hashOf(S.salt, w) === S.hash) return true
    return false
  }

  // ---- drawing ----
  function drawStroke(s) {
    const p = s.pts
    if (p.length < 2) return
    ctx.strokeStyle = s.c; ctx.lineWidth = s.w; ctx.lineCap = 'round'; ctx.lineJoin = 'round'
    ctx.beginPath(); ctx.moveTo(p[0], p[1])
    if (p.length === 2) ctx.lineTo(p[0] + 0.1, p[1])
    for (let i = 2; i < p.length; i += 2) ctx.lineTo(p[i], p[i + 1])
    ctx.stroke()
  }
  function redraw() { ctx.clearRect(0, 0, W, H); for (const s of strokes) drawStroke(s) }
  const iDraw = () => S.phase === 'drawing' && S.drawer === me.token
  let cur = null, sentUpTo = 0, seq = 0, timer = null
  const toPic = (ev) => { const r = $('stage').getBoundingClientRect(); return [Math.round(((ev.clientX - r.left) / r.width) * W), Math.round(((ev.clientY - r.top) / r.height) * H)] }
  $('stage').addEventListener('pointerdown', (ev) => {
    if (!iDraw()) return
    $('stage').setPointerCapture(ev.pointerId)
    cur = { id: me.token.slice(4, 8) + (++seq), c: color, w: width, pts: toPic(ev) }
    strokes.push(cur); sentUpTo = 0; redraw()
    timer = setInterval(flush, 70)
  })
  $('stage').addEventListener('pointermove', (ev) => {
    if (!cur) return
    const [x, y] = toPic(ev), n = cur.pts.length
    if (Math.abs(cur.pts[n - 2] - x) + Math.abs(cur.pts[n - 1] - y) < 3) return
    cur.pts.push(x, y); drawStroke({ ...cur, pts: cur.pts.slice(-4) })
  })
  const up = () => { if (!cur) return; flush(); clearInterval(timer); cur = null }
  $('stage').addEventListener('pointerup', up)
  $('stage').addEventListener('pointercancel', up)
  function flush() {
    if (!cur || cur.pts.length <= sentUpTo) return
    const from = Math.max(0, sentUpTo - 2)
    decibel.signal({ t: 's', turn: S.turn, id: cur.id, c: cur.c, w: cur.w, p: cur.pts.slice(from, from + 600) }).catch(() => {})
    sentUpTo = Math.min(cur.pts.length, from + 600)
  }
  $('wipe').onclick = () => { if (!iDraw()) return; strokes = []; redraw(); decibel.signal({ t: 'wipe', turn: S.turn }).catch(() => {}) }
  for (const c of INKS) {
    const b = document.createElement('button')
    b.style.background = c; b.setAttribute('role', 'radio'); b.setAttribute('aria-label', c === '#fbfaf7' ? 'Eraser' : 'Color'); b.setAttribute('aria-checked', String(c === color))
    b.onclick = () => { color = c; for (const x of $('colors').children) x.setAttribute('aria-checked', String(x === b)) }
    $('colors').append(b)
  }
  for (const b of document.querySelectorAll('.size')) b.onclick = () => { width = Number(b.dataset.w); for (const x of document.querySelectorAll('.size')) x.classList.toggle('on', x === b) }

  decibel.on('signal', ({ data, by }) => {
    if (!data || typeof data !== 'object') return
    if (data.t === 'g' && typeof data.text === 'string') feed(`<b>${esc(nameOf(by))}</b>: ${esc(data.text)}`)
    if (by !== S.drawer || data.turn !== S.turn) return
    if (data.t === 's' && Array.isArray(data.p)) {
      let s = strokes.find((x) => x.id === data.id)
      if (!s) { s = { id: data.id, c: data.c, w: data.w, pts: [] }; strokes.push(s); s.pts.push(...data.p) } else s.pts.push(...data.p.slice(2))
      redraw()
    }
    if (data.t === 'wipe') { strokes = []; redraw() }
  })
  // someone came in late: the drawer re-sends the picture
  decibel.on('signal', ({ data }) => {
    if (data?.t !== 'hello' || !iDraw()) return
    for (const s of strokes) for (let i = 0; i < s.pts.length; i += 600) decibel.signal({ t: 's', turn: S.turn, id: s.id, c: s.c, w: s.w, p: s.pts.slice(Math.max(0, i - 2), i + 600) }).catch(() => {})
  })

  // ---- drawing the page ----
  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c])
  function feed(html, cls) {
    const li = document.createElement('li'); li.innerHTML = html; if (cls) li.className = cls
    $('feed').append(li)
    while ($('feed').children.length > 60) $('feed').firstChild.remove()
    $('feed').scrollTop = $('feed').scrollHeight
  }
  function render() {
    const drawing = S.phase === 'drawing', amDrawer = S.drawer === me?.token
    $('round').textContent = S.phase === 'lobby' || S.phase === 'end' || !S.round ? '' : `Round ${S.round} of ${S.rounds}`
    $('hint').classList.toggle('word', drawing && amDrawer)
    $('hint').textContent = drawing ? (amDrawer ? myWord ?? '' : (S.pattern ?? '').split(' ').map((n) => '_'.repeat(Number(n))).join('  ')) : S.phase === 'reveal' && S.word ? S.word : ''
    $('stage').classList.toggle('drawer', drawing && amDrawer)
    $('tools').hidden = !(drawing && amDrawer)
    $('guessform').hidden = !(drawing && !amDrawer)
    const solved = (S.solved ?? []).includes(me?.token)
    $('guess').disabled = solved
    $('guess').placeholder = solved ? 'You got it! Wait for the others' : 'Type your guess'
    // players with scores
    const list = S.phase === 'lobby' ? viewers : [...new Set([...(S.order ?? []), ...viewers])]
    $('players').replaceChildren(...list.map((t) => {
      const li = document.createElement('li')
      if (t === S.drawer && (S.phase === 'drawing' || S.phase === 'choosing')) li.className = 'drawing'
      else if ((S.solved ?? []).includes(t)) li.className = 'solved'
      li.innerHTML = `<span class="nm">${esc(nameOf(t))}${viewers.includes(t) ? '' : ' (left)'}</span><span class="pts">${S.scores?.[t] ?? ''}</span>`
      return li
    }))
    // overlay
    const ov = $('overlay')
    if (S.phase === 'lobby') {
      ov.innerHTML = `<h2>Sketch &amp; guess</h2><p>${viewers.length} here. One person draws a secret word, the others guess. ${ROUNDS} rounds.</p><div class="choices"><button id="go">Start the game</button></div>`
      $('go').onclick = startGame
    } else if (S.phase === 'choosing') {
      if (amDrawer) {
        if (!choices) choices = shuffle(window.SKETCH_WORDS).slice(0, 3)
        ov.innerHTML = `<h2>Your turn to draw</h2><p>Pick a word. Nobody else sees it.</p><div class="choices">${choices.map((w) => `<button data-w="${esc(w)}">${esc(w)}</button>`).join('')}</div>`
        for (const b of ov.querySelectorAll('button')) b.onclick = () => choose(b.dataset.w)
      } else ov.innerHTML = `<h2>${esc(nameOf(S.drawer))} is choosing a word…</h2>`
    } else if (S.phase === 'reveal') {
      ov.innerHTML = `<h2>${S.word ? `It was “${esc(S.word)}”` : 'Turn over'}</h2><p>${(S.solved ?? []).length} guessed it.</p>`
    } else if (S.phase === 'end') {
      const ranking = Object.entries(S.scores ?? {}).sort((a, b) => b[1] - a[1])
      ov.innerHTML = `<h2>${ranking.length ? esc(nameOf(ranking[0][0])) + ' wins!' : 'Game over'}</h2><p>${ranking.map(([t, n]) => `${esc(nameOf(t))}: ${n}`).join(' · ')}</p><div class="choices"><button id="again">Play again</button></div>`
      $('again').onclick = () => change(() => ({ phase: 'lobby', turn: (S.turn ?? 0) + 1, scores: {}, solved: [], order: [], drawer: null, word: null, hash: null, ends_at: null }))
    } else ov.innerHTML = ''
  }

  // ---- start ----
  await decibel.ready
  if (!decibel.supports('signal') || !decibel.supports('state.get')) { $('old').hidden = false; return }
  me = await decibel.me()
  decibel.names().then((n) => { names = n; render() }, () => {})
  decibel.on('viewers', (m) => { viewers = m.viewers ?? []; render() })
  decibel.on('state', (m) => apply(m.state, m.rev))
  viewers = await decibel.viewers().catch(() => [])
  const r = await decibel.state()
  apply(r.state, r.rev)
  // late to a running game: join the order, ask the drawer for the picture
  if (S.phase !== 'lobby' && S.phase !== 'end' && !(S.order ?? []).includes(me.token)) change((s) => s.order && !s.order.includes(me.token) && { order: [...s.order, me.token], scores: { ...s.scores, [me.token]: 0 } })
  if (S.phase === 'drawing') decibel.signal({ t: 'hello' }).catch(() => {})
  setInterval(tick, 500)
  render()
})()
