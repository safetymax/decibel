// Decibel Server admin panel. Plain JS, no build step. Talks only to this server's /admin/api.
'use strict'

const $ = (s, el = document) => el.querySelector(s)
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c])

async function api(path, body) {
  const opt = body === undefined ? {} : { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Decibel-Admin': '1' }, body: JSON.stringify(body) }
  const r = await fetch('/admin/api/' + path, { credentials: 'same-origin', ...opt })
  let data = {}
  try { data = await r.json() } catch { /* empty */ }
  if (r.status === 401 && path !== 'login') { showSignin('Your sign-in ran out.'); throw new Error('signed out') }
  if (!r.ok) throw new Error(data.error || 'The server answered ' + r.status)
  return data
}

// ---- formatting (plain words) ----
function bytes(n) {
  if (!n) return '0 B'
  const u = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.min(u.length - 1, Math.floor(Math.log(n) / Math.log(1024)))
  return (n / 1024 ** i).toFixed(i ? 1 : 0).replace(/\.0$/, '') + ' ' + u[i]
}
const rate = (bps) => bytes(bps) + '/s'
function since(ms) {
  const s = Math.max(0, (Date.now() - ms) / 1000)
  if (s < 90) return 'just now'
  if (s < 3600) return Math.round(s / 60) + ' minutes'
  if (s < 86400 * 2) return Math.round(s / 3600) + ' hours'
  return Math.round(s / 86400) + ' days'
}
const when = (ms) => new Date(ms).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })
const pct = (v) => Math.round(v || 0) + '%'

function toast(msg, ms = 2200) {
  const t = document.createElement('div')
  t.className = 'toast'
  t.setAttribute('role', 'status')
  t.textContent = msg
  document.body.append(t)
  setTimeout(() => t.remove(), ms)
}
async function copy(text) {
  try { await navigator.clipboard.writeText(text); toast('Copied') } catch { prompt('Copy this:', text) }
}
// Inside the Decibel desktop app's admin window, the app saves downloads itself (into Downloads) and
// answers with where the file went; a browser downloads the normal way.
const inApp = location.protocol === 'dbadmin:' || location.hostname === 'dbadmin.localhost'
document.addEventListener('click', async (e) => {
  const b = e.target.closest('[data-copy]')
  if (b) copy(b.dataset.copy)
  const d = inApp && e.target.closest('a[download]')
  if (d) {
    e.preventDefault()
    toast('Saving…')
    try { const r = await fetch(d.href, { credentials: 'same-origin' }); const j = await r.json(); toast(j.saved ? "Saved to " + j.saved : "Could not save", 6000) } catch { toast('Could not save') }
  }
})

// ---- theme ----
function applyTheme(t) {
  const light = t === 'light' || (t !== 'dark' && matchMedia('(prefers-color-scheme: light)').matches)
  document.documentElement.dataset.theme = light ? 'light' : 'dark'
  $('#theme').textContent = light ? 'Dark mode' : 'Light mode'
}
let theme = null
try { theme = localStorage.getItem('db-admin-theme') } catch { /* private window */ }
applyTheme(theme)
$('#theme').addEventListener('click', () => {
  theme = document.documentElement.dataset.theme === 'light' ? 'dark' : 'light'
  try { localStorage.setItem('db-admin-theme', theme) } catch { /* ignore */ }
  applyTheme(theme)
  render()
})

// ---- sign-in ----
function showSignin(msg) {
  stopTimer()
  $('#app').hidden = true
  $('#signin').hidden = false
  $('#signin-msg').textContent = msg || 'You are not signed in.'
  $('#signin-help').hidden = false
}

async function signIn() {
  const h = new URLSearchParams(location.hash.slice(1))
  const code = h.get('code')
  const login = h.get('login')
  if (code || login) {
    history.replaceState(null, '', location.pathname) // never keep a sign-in secret in the address bar
    $('#signin').hidden = false
    try {
      if (code) await api('login', { code })
      else {
        const [token, expires, nonce, sig] = login.split('.')
        await api('login', { token, expires: Number(expires), nonce, sig })
      }
    } catch (e) { showSignin(e.message); return false }
  }
  const me = await api('me')
  $('#srv-name').textContent = me.server || 'Decibel Server'
  document.title = (me.server || 'Decibel') + ' · Admin'
  if (!me.signed_in) { showSignin(); return false }
  $('#signin').hidden = true
  $('#app').hidden = false
  return true
}

$('#logout').addEventListener('click', async () => {
  try { await api('logout', {}) } catch { /* ignore */ }
  showSignin('Signed out.')
})

// ---- pages ----
let timer = null
function stopTimer() { if (timer) clearInterval(timer); timer = null }
function every(ms, fn) { stopTimer(); timer = setInterval(fn, ms) }

const pages = { overview, health, invites, reach, discord, music, directories, banlists, storage, backups, updates, settings, logs }
function current() { const p = location.hash.slice(1); return pages[p] ? p : 'overview' }
async function render() {
  const name = current()
  for (const a of document.querySelectorAll('#nav a')) {
    const on = a.dataset.page === name
    a.classList.toggle('on', on)
    if (on) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current')
  }
  stopTimer()
  const main = $('#main')
  try { await pages[name](main); widths(main) } catch (e) {
    if (e.message !== 'signed out') main.innerHTML = `<div class="page"><div class="notice bad">${esc(e.message)}</div></div>`
  }
}
window.addEventListener('hashchange', () => { if (!$('#app').hidden) render() })

/** Inline style attributes are blocked by the page's CSP; set bar widths through the DOM instead. */
function widths(el) { for (const i of el.querySelectorAll('[data-w]')) i.style.width = i.dataset.w + '%' }
const ICON_OK = '<svg viewBox="0 0 24 24" class="ok-t" aria-label="ok"><path d="M5 12l5 5 9-10"/></svg>'
const ICON_NO = '<svg viewBox="0 0 24 24" class="bad-t" aria-label="not ok"><path d="M6 6l12 12M18 6 6 18"/></svg>'

function head(title, intro) {
  return `<div class="page-head"><h1>${esc(title)}</h1><p class="muted">${intro}</p></div>`
}
function stat(label, value, sub = '', extra = '') {
  return `<div class="card stat"><span class="label">${label}</span><span class="value">${value}</span>${sub ? `<span class="sub">${sub}</span>` : ''}${extra}</div>`
}
function meter(p, kind = '') {
  return `<div class="bar ${kind}"><i data-w="${Math.max(0, Math.min(100, p)).toFixed(1)}"></i></div>`
}

// Overview: one sentence about how things are, then the numbers that matter.
// The lamp (Max 2026-11-26: "server = lamp, people = moths"): it glows while all is well and dims when
// something needs a look; the moth sits by it (happy, curious, or asleep when it's serious).
function lampScene(level) {
  const pose = level === 'bad' ? 'asleep' : level === 'warn' ? 'curious' : 'caughtup'
  return `<div class="lamp-scene ${level || 'ok'}" aria-hidden="true">
    <svg class="lamp" viewBox="0 0 60 90"><defs><radialGradient id="glow"><stop offset="0" stop-color="#f3d67a" stop-opacity=".75"/><stop offset="1" stop-color="#f3d67a" stop-opacity="0"/></radialGradient></defs>
      <circle class="halo" cx="30" cy="46" r="28" fill="url(#glow)"/><path d="M30 2v20" stroke="currentColor" stroke-width="2" stroke-linecap="round" opacity=".5"/>
      <path class="shade" d="M12 40 Q30 16 48 40 Z"/><circle class="bulb" cx="30" cy="44" r="7"/></svg>
    <img class="moth" src="moth/${pose}.svg" width="64" height="64" alt=""></div>`
}

// First-start checklist (UX review H1): one path for a new host. Each step ticks itself off; the list
// folds away when all four are done. The reachability check runs once per page load (it takes seconds).
let reachVerdict = null
function checklist(o, main) {
  const reached = ['yes', 'probably', 'tailscale'].includes(reachVerdict)
  const steps = [
    [o.host_notice_ack, 'Read the host notice', 'It explains what running a server means for you. It is right below.', ''],
    [o.owner_claimed, 'Become the owner', 'Open this link in the Decibel app. The first account that uses it owns the server.',
      o.setup_link ? `<div class="copyline"><code>${esc(o.setup_link)}</code><a class="btn small primary" href="${esc(o.setup_link)}" data-testid="open-in-decibel">Open in Decibel</a><button class="btn small" data-copy="${esc(o.setup_link)}">Copy</button></div>` : ''],
    [reached, 'Check that friends can reach you', reachVerdict === null ? 'Checking…' : reached ? '' : 'Not yet. The Reachability page shows what to do.', reached || reachVerdict === null ? '' : '<a class="btn small" href="#reach">Open Reachability</a>'],
    [o.invites > 0 || o.members > 1, 'Make an invite', 'An invite link is how friends join.', '<a class="btn small" href="#invites">Make an invite</a>'],
  ]
  const left = steps.filter((s) => !s[0]).length
  if (!left) return ''
  if (reachVerdict === null) api('reach').then((r) => { reachVerdict = r.verdict; const el = $('#checklist', main); if (el) el.outerHTML = checklist(o, main) }).catch(() => {})
  return `<div class="card" id="checklist" data-testid="checklist"><h3>Getting started <span class="faint">(${4 - left} of 4 done)</span></h3>
    <ol class="steps">${steps.map(([done, title, text, act], i) => `<li class="${done ? 'done' : ''}" data-step="${i + 1}"><span class="mark" aria-hidden="true">${done ? ICON_OK : i + 1}</span>
      <div><b>${title}</b>${done ? '<span class="sr">(done)</span>' : `${text ? `<p class="muted">${text}</p>` : ''}${act}`}</div></li>`).join('')}</ol></div>`
}

async function overview(main) {
  const draw = async () => {
    const o = await api('overview')
    const st = o.storage
    const diskUsed = st.disk_total ? 100 * (1 - st.disk_free / st.disk_total) : 0
    const issues = []
    let level = ''
    if (!o.owner_claimed) { issues.push('Nobody owns this server yet. Step 2 below makes you the owner.'); level = 'warn' }
    const GB = 1024 ** 3
    if (st.disk_total && st.disk_free < 2 * GB) { issues.push(`The disk is almost full (${bytes(st.disk_free)} left). Delete old files or move the server to a bigger disk.`); level = 'bad' }
    else if (st.disk_total && st.disk_free < 8 * GB) { issues.push(`The disk is getting full (${bytes(st.disk_free)} left).`); level ||= 'warn' }
    if (o.cpu > 90) { issues.push('The computer is very busy right now. Voice may stutter.'); level ||= 'warn' }
    if (o.mem_used_pct > 92) { issues.push('The computer is almost out of memory.'); level ||= 'warn' }
    const summary = issues.length ? (level === 'bad' ? 'Something needs your attention' : 'Mostly fine, with a note') : 'Everything is fine'
    main.innerHTML = `<div class="page">
      ${head(o.name, 'How your server is doing right now. This page updates by itself.')}
      <div class="card status ${level}" data-testid="status">${lampScene(level)}<div>
        <h2>${summary}</h2>
        ${issues.length ? `<ul>${issues.map((i) => `<li>${esc(i)}</li>`).join('')}</ul>` : `<p class="muted">Running for ${since(o.started)}. ${o.online} of ${o.members} ${o.members === 1 ? 'member is' : 'members are'} online.</p>`}
      </div></div>
      ${checklist(o, main)}
      ${o.host_notice_ack ? '' : `<div class="card notice" data-testid="host-notice"><h3>Before you invite people</h3>
        <p class="muted">Decibel has no central moderation. You run this server, so you moderate it and follow the laws that apply to you. Please read this once.</p>
        <pre class="notice-text" id="notice-text">Loading…</pre>
        <label class="check"><input type="checkbox" id="notice-ok" /> I run and moderate this server myself and have read the notice.</label>
        <button class="btn primary" id="notice-ack" disabled>Confirm</button></div>`}
      <div class="grid">
        ${stat('Online now', o.online, `of ${o.members} ${o.members === 1 ? 'member' : 'members'}`)}
        ${stat('In voice', o.voice_enabled ? o.voice : 'Off', o.voice_enabled ? (o.streams ? `${o.streams} sharing a screen` : 'nobody is sharing a screen') : 'voice is turned off')}
        ${stat('Messages today', o.messages_today, 'since midnight')}
        ${stat('Running for', since(o.started), 'since ' + when(o.started))}
      </div>
      <div class="grid-2">
        <div class="card stat"><span class="label">Computer load</span><span class="value">${pct(o.cpu)}</span>
          <span class="sub">Decibel itself uses ${pct(o.proc_cpu)} of the processor and ${bytes(o.proc_mem)} of memory.</span>${meter(o.cpu, o.cpu > 85 ? 'warn' : 'ok')}</div>
        <div class="card stat"><span class="label">Disk</span><span class="value">${st.disk_total ? bytes(st.disk_free) + ' free' : 'unknown'}</span>
          <span class="sub">Decibel's data uses ${bytes(st.data_dir)} (messages ${bytes(st.db)}, files ${bytes(st.files)}).</span>${st.disk_total ? meter(diskUsed, st.disk_free < 8 * 1024 ** 3 ? 'warn' : 'ok') : ''}</div>
      </div>
      <div class="card"><h3>About this server</h3>
        <table><tbody>
          <tr><td class="muted">Version</td><td>${esc(o.version)} <span class="faint">(${esc(o.os)})</span></td></tr>
          <tr><td class="muted">Fingerprint</td><td><span class="mono">${esc(o.fingerprint)}</span> <span class="faint">Friends see this when they join. If it ever changes, Decibel warns them.</span></td></tr>
          <tr><td class="muted">Certificate</td><td>${{ self: 'Made by the server itself (the Decibel app trusts it by its fingerprint)', files: 'From a certificate file (works in browsers too)', tailscale: 'From Tailscale', none: 'None (only for testing on this computer)' }[o.tls] || esc(o.tls)}</td></tr>
        </tbody></table>
        <p class="faint gap-top">Channels, roles and members are managed in the Decibel app: Server settings.</p>
      </div>
    </div>`
    const ack = $('#notice-ack', main)
    if (ack) {
      fetch('/admin/host-notice.txt').then((r) => r.text()).then((t) => { $('#notice-text', main).textContent = t }).catch(() => {})
      $('#notice-ok', main).addEventListener('change', (e) => { ack.disabled = !e.target.checked })
      ack.addEventListener('click', async () => { await api('host-notice/ack', {}); await draw() })
    }
  }
  await draw()
  // While the host notice waits for confirmation, don't redraw (it would reset the checkbox).
  every(10000, () => ($('#notice-ack', main) ? Promise.resolve() : draw().then(() => widths(main))).catch(() => {}))
}

function chart(points, keys, max) {
  const W = 600, H = 120
  if (points.length < 2) return '<p class="faint">Collecting numbers… the first chart points arrive within a minute.</p>'
  const t0 = points[0].at, t1 = points[points.length - 1].at || t0 + 1
  const top = max || Math.max(1, ...points.flatMap((p) => keys.map((k) => p[k] || 0))) * 1.15
  const x = (p) => ((p.at - t0) / (t1 - t0 || 1)) * W
  const y = (v) => H - (Math.min(v, top) / top) * H
  const line = (k) => points.map((p, i) => `${i ? 'L' : 'M'}${x(p).toFixed(1)},${y(p[k] || 0).toFixed(1)}`).join('')
  const area = line(keys[0]) + `L${W},${H}L0,${H}Z`
  return `<svg class="chart" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="chart">
    <line class="grid-line" x1="0" x2="${W}" y1="${H / 2}" y2="${H / 2}"/>
    <path class="area" d="${area}"/>${keys.map((k, i) => `<path class="line ${i ? 'b' : ''}" d="${line(k)}"/>`).join('')}</svg>`
}

let range = 'hour'
async function health(main) {
  const draw = async () => {
    const h = await api('health?range=' + (range === 'day' ? 'day' : 'hour'))
    const p = h.points
    const last = p[p.length - 1] || {}
    const peak = (k) => Math.max(0, ...p.map((x) => x[k] || 0))
    main.innerHTML = `<div class="page">
      ${head('Health', 'How hard the computer works for Decibel. Numbers are kept in memory only (nothing is stored), so the charts start fresh after a restart.')}
      <div class="row"><div class="seg" role="group" aria-label="Time range">
        <button data-range="hour" class="${range === 'hour' ? 'on' : ''}">Last hour</button>
        <button data-range="day" class="${range === 'day' ? 'on' : ''}">Last day</button></div>
        <span class="faint">${h.cores} processor cores · ${h.mem_total ? bytes(h.mem_total) + ' memory' : ''}</span></div>
      <div class="grid-2">
        <div class="card"><div class="row spread"><h3>Processor</h3><span class="legend"><span><i></i>whole computer</span><span><i class="b"></i>Decibel</span></span></div>
          <p class="faint">Now ${pct(last.machine_cpu)}, highest ${pct(peak('machine_cpu'))}. Above 90% for long, voice may stutter.</p>${chart(p, ['machine_cpu', 'proc_cpu'], 100)}</div>
        <div class="card"><div class="row spread"><h3>Memory</h3><span class="legend"><span><i></i>used on the computer</span></span></div>
          <p class="faint">Now ${pct(last.mem_used_pct)} used. Decibel itself: ${bytes(last.proc_mem)}.</p>${chart(p, ['mem_used_pct'], 100)}</div>
        <div class="card"><div class="row spread"><h3>Network</h3><span class="legend"><span><i></i>down</span><span><i class="b"></i>up</span></span></div>
          <p class="faint">Now ${rate(last.rx_bps)} down, ${rate(last.tx_bps)} up (the whole computer). Voice uses about 15 KB/s per person; screen shares up to 1 MB/s each.</p>${chart(p, ['rx_bps', 'tx_bps'])}</div>
        <div class="card"><div class="row spread"><h3>People</h3><span class="legend"><span><i></i>online</span><span><i class="b"></i>in voice</span></span></div>
          <p class="faint">Now ${last.online ?? 0} online, ${last.voice ?? 0} in voice. Most at once: ${peak('online')}.</p>${chart(p, ['online', 'voice'])}</div>
      </div>
      <p class="faint">Disk: ${h.disk_total ? `${bytes(h.disk_free)} free of ${bytes(h.disk_total)}` : 'unknown on this system'}.</p>
    </div>`
    for (const b of main.querySelectorAll('[data-range]')) b.addEventListener('click', () => { range = b.dataset.range; draw() })
  }
  await draw()
  every(10000, () => draw().catch(() => {}))
}

async function invites(main) {
  const draw = async () => {
    const { invites: list } = await api('invites')
    main.innerHTML = `<div class="page">
      ${head('Invites', 'Friends join with an invite link. Send it to them in a message; it opens Decibel and adds the server.')}
      <div class="card"><h3>New invite</h3>
        <div class="row bottom">
          <label class="field">How many people may use it<select id="uses"><option value="1">1 person</option><option value="5" selected>5 people</option><option value="25">25 people</option><option value="0">No limit</option></select></label>
          <label class="field">Works for<select id="hours"><option value="1">1 hour</option><option value="24" selected>1 day</option><option value="168">1 week</option><option value="0">Always</option></select></label>
          <button class="btn primary" id="mk">Make invite</button>
        </div>
        <div id="fresh" class="fresh"></div>
      </div>
      <div class="card"><h3>All invites</h3>
        ${list.length ? `<table><thead><tr><th>Link</th><th>Used</th><th>Ends</th><th></th></tr></thead><tbody>
          ${list.map((i) => `<tr class="${i.usable ? '' : 'off'}"><td><div class="copyline"><code>${esc(i.code)}</code>${i.usable ? `<button class="btn small" data-copy="${esc(i.link)}">Copy link</button>` : '<span class="pill">used up</span>'}</div></td>
            <td>${i.uses}${i.max_uses ? ' of ' + i.max_uses : ''}</td><td>${i.expires_at ? (i.expires_at < Date.now() ? 'ended' : when(i.expires_at)) : 'never'}</td>
            <td><button class="btn small danger" data-del="${esc(i.code)}">Delete</button></td></tr>`).join('')}</tbody></table>`
          : '<p class="faint">No invites yet.</p>'}
      </div></div>`
    $('#mk', main).addEventListener('click', async () => {
      const r = await api('invites/create', { uses: Number($('#uses', main).value), hours: Number($('#hours', main).value) })
      await draw()
      $('#fresh', main).innerHTML = `<div class="notice"><p><b>Your new invite.</b> Send this link to your friends:</p><div class="copyline"><code>${esc(r.link)}</code><button class="btn small primary" data-copy="${esc(r.link)}">Copy link</button></div></div>`
    })
    for (const b of main.querySelectorAll('[data-del]')) b.addEventListener('click', async () => {
      if (!confirm('Delete this invite? Nobody can join with it anymore.')) return
      await api('invites/delete', { code: b.dataset.del })
      draw()
    })
  }
  await draw()
}

// Bring over a Discord server you run: layout (channels, roles, permissions, emoji) and, if wanted,
// the message history with files. Moving for real, not mirroring: the old place can then be closed.
async function discord(main) {
  const intro = 'Moves a Discord server you run over to this one: channels, categories, roles, channel permissions, custom emoji and, if you like, all the messages with their pictures and files. Members don\'t come along: people join here with an invite and bring their own account; their old messages show their Discord name.'
  main.innerHTML = `<div class="page">${head('From Discord', intro)}
    <div id="job"></div>
    <div class="card form"><h3>1. A bot for your Discord server</h3>
      <p class="muted">Discord only lets programs read a server through a bot. Make one for this (it takes a minute and costs nothing): open the <a href="https://discord.com/developers/applications" target="_blank" rel="noopener noreferrer">Discord Developer Portal</a>, press <b>New Application</b>, give it any name, go to <b>Bot</b>, turn on <b>Message Content Intent</b> (so the messages' text can be read), press <b>Reset Token</b> and copy the token.</p>
      <label class="field">Bot token<input id="tok" type="password" autocomplete="off" spellcheck="false" placeholder="Paste the token here"></label>
      <p class="faint">The token is only used while bringing things over and is not saved. You can delete the bot afterwards.</p>
      <div id="botlink"></div>
    </div>
    <div class="card form"><h3>2. Which Discord server</h3>
      <p class="muted">In Discord: <b>User Settings > Advanced > Developer Mode</b> on, then right-click your server's icon > <b>Copy Server ID</b>.</p>
      <div class="row bottom"><label class="field">Server ID<input id="gid" inputmode="numeric" autocomplete="off" placeholder="e.g. 123456789012345678"></label>
      <button class="btn" id="look">Show what comes over</button></div>
      <div id="plan"></div>
    </div></div>`
  const tok = () => $('#tok', main).value.trim()
  const gid = () => $('#gid', main).value.trim()
  const botlink = $('#botlink', main) // kept: the answer may come after the page changed
  const jobBox = $('#job', main)
  $('#tok', main).addEventListener('change', async () => {
    const r = await api('discord/bot', { token: tok() }).catch(() => ({ link: '' }))
    botlink.innerHTML = r.link
      ? `<div class="notice"><p><b>Now add the bot to your Discord server:</b> <a href="${esc(r.link)}" target="_blank" rel="noopener noreferrer">open this link</a>, pick your server and press Authorize. It needs no permissions; it only reads.</p></div>`
      : '<p class="faint">That doesn\'t look like a bot token yet.</p>'
  })
  // The history import runs on the server; this shows its progress (also after reopening the page).
  const drawJob = (j) => {
    if (!j) { jobBox.innerHTML = ''; return }
    const pr = j.progress || {}
    const pct = pr.channels ? Math.round((pr.channels_done / pr.channels) * 100) : 0
    jobBox.innerHTML = `<div class="card ${j.running ? '' : j.error ? 'status warn' : ''}"><h3>${j.running ? 'Bringing the messages of “' + esc(j.guild) + '” over…' : j.error ? 'Message import stopped' : 'Messages of “' + esc(j.guild) + '” are here'}</h3>
      ${meter(pct)}
      <p class="muted">${pr.channels_done || 0} of ${pr.channels || 0} channels${pr.channel ? ', now #' + esc(pr.channel) : ''} · ${pr.messages || 0} messages · ${pr.files || 0} files</p>
      ${j.error ? `<p class="bad-t">${esc(j.error)}</p>` : ''}
      ${pr.empty_text ? `<p class="warn-t">${pr.empty_text} messages came without text. Turn on <b>Message Content Intent</b> for the bot and bring it over again into a fresh server.</p>` : ''}
      ${(pr.notes || []).length ? `<details><summary>Notes (${pr.notes.length})</summary><p class="faint">${pr.notes.map(esc).join('<br>')}</p></details>` : ''}
      ${j.running ? '<button class="btn" id="stop">Stop</button>' : `<p class="muted">Members see the messages now. Next: <a href="#invites">make an invite</a>, post it in your Discord server, and close the Discord server once everyone is here.</p>`}</div>`
    widths(jobBox)
    const stop = $('#stop', jobBox)
    if (stop) stop.addEventListener('click', () => { if (confirm('Stop bringing messages over? What came over so far stays.')) api('discord/cancel', {}) })
  }
  const poll = async () => {
    const { job } = await api('discord/status').catch(() => ({ job: null }))
    if (!jobBox.isConnected) return
    drawJob(job)
    if (job?.running) setTimeout(poll, 1500)
  }
  poll()
  const list = (title, items) => items?.length ? `<h4>${esc(title)} (${items.length})</h4><p class="muted">${items.map(esc).join(', ')}</p>` : ''
  $('#look', main).addEventListener('click', async () => {
    const box = $('#plan', main)
    box.innerHTML = '<p class="muted">Asking Discord…</p>'
    try {
      const { plan: p, done_before } = await api('discord/preview', { guild: gid(), token: tok() })
      box.innerHTML = `<div class="notice"><p><b>From “${esc(p.guild)}”</b> this server gets:</p>
        ${done_before ? `<p>The layout (channels, roles, emoji) came over on ${esc(done_before.slice(0, 10))} already.</p>` : `${list('Roles', p.roles)}${list('Channels', p.channels)}${list('Emoji', p.emoji)}${list('Left out (Decibel has no such channel kind)', p.skipped)}`}
        <p class="faint">Not copied: members, member-specific permissions, reactions, threads.</p></div>
        <label class="check-row"><input type="checkbox" id="hist" checked> Bring the messages too (oldest first, with their original time and the writer's Discord name)</label>
        <label class="check-row"><input type="checkbox" id="files" checked> With pictures and files (up to this server's upload limit each)</label>
        <p class="faint">Messages only go into channels that are still empty here. Big servers take a while; you can close this page meanwhile.</p>
        <p><button class="btn primary" id="go">${done_before ? 'Bring the messages over' : 'Bring it over'}</button></p><div id="result"></div>`
      $('#hist', box).addEventListener('change', () => { $('#files', box).disabled = !$('#hist', box).checked })
      $('#go', box).addEventListener('click', async () => {
        const history = $('#hist', box).checked
        if (done_before && !history) return
        if (!confirm(done_before ? 'Copy the messages into the channels that are still empty?' : 'Create these channels, roles and emoji on this server now? Everyone connected sees them right away.')) return
        const result = $('#result', box), go = $('#go', box)
        go.disabled = true
        let r
        try { r = await api('discord/apply', { guild: gid(), token: tok(), history, files: history && $('#files', box).checked }) } catch (e) { result.innerHTML = `<div class="notice bad">${esc(e.message)}</div>`; go.disabled = false; return }
        result.innerHTML = r.log.length ? `<div class="notice"><p><b>The layout is here.</b>${r.job ? ' The messages are coming now (see the top of the page).' : ` Next: <a href="#invites">make an invite</a> and post it in your Discord server.`}</p>
          <details><summary>What was created (${r.log.length})</summary><p class="faint">${r.log.map(esc).join('<br>')}</p></details></div>` : ''
        if (r.job) { poll(); main.scrollTo?.(0, 0); window.scrollTo(0, 0) }
      })
    } catch (e) { box.innerHTML = `<div class="notice bad">${esc(e.message)}</div>` }
  })
}

async function reach(main) {
  main.innerHTML = `<div class="page">${head('Reachability', 'Can your friends reach this server from their homes? Decibel checks it from the outside like a friend would.')}<div class="card"><p class="muted">Checking… this takes a few seconds.</p></div></div>`
  const [r, s] = await Promise.all([api('reach'), api('settings').catch(() => ({}))])
  reachVerdict = r.verdict
  const acts = r.actions || []
  const fixHere = !acts.length ? '' : !s.owner ? '<p class="faint">The owner can change these settings.</p>' : `<div class="card" data-testid="reach-actions"><h3>Fix it here</h3>
      ${acts.includes('port_mapping') ? `<div class="row spread gap-bottom"><span>Let Decibel ask your router to open the port by itself (UPnP).</span><button class="btn primary" id="pm-on">Turn automatic port opening on</button></div>` : ''}
      ${acts.includes('public_host') ? `<form class="row" id="ph"><label class="field grow">My server's address is<input name="public_host" value="${esc(s.public_host || '')}" placeholder="e.g. myserver.example.com or 203.0.113.7" required></label><button class="btn" type="submit">Save</button></form>
        <p class="faint">Only if you forwarded the port by hand: your internet address or a domain that points to it.</p>` : ''}
      <p id="reach-msg" role="status"></p>
      <p class="faint">For experts: these are <span class="mono">port_mapping</span> in [network] and <span class="mono">public_host</span> in [server] of decibel.toml.</p></div>`
  const v = { yes: ['ok', 'Yes, friends can reach your server.'], probably: ['warn', 'Probably: the router says the door is open, but the outside check could not confirm it.'], no: ['bad', 'Not yet: friends outside your home can\'t reach the server.'], tailscale: ['ok', 'Through Tailscale: friends who are in your Tailscale network can reach it.'], checking: ['warn', 'Still checking…'] }[r.verdict] || ['warn', r.verdict]
  main.innerHTML = `<div class="page">
    ${head('Reachability', 'Can your friends reach this server from their homes? Decibel checks it from the outside like a friend would.')}
    <div class="card status ${v[0] === 'ok' ? '' : v[0]}"><span class="dot" aria-hidden="true"></span><div><h2>${esc(v[1])}</h2>
      ${r.public_addr ? `<p class="muted">Your internet address: <span class="mono">${esc(r.public_addr)}</span></p>` : ''}
      <p class="muted">Router: ${esc(r.mapping || 'unknown')}</p></div></div>
    <div class="card"><h3>What Decibel checked</h3><div class="check">${(r.checks || []).map((c) => `<div>${c.ok ? ICON_OK : ICON_NO}<span><b>${esc(c.name)}:</b> ${esc(c.result)}</span></div>`).join('')}</div></div>
    ${(r.fix || []).length ? `<div class="card"><h3>What you can do</h3><ol>${r.fix.map((f) => `<li>${esc(f)}</li>`).join('')}</ol></div>` : ''}
    ${fixHere}
    <div class="card"><h3>Ways to let friends in</h3>
      <p><b>Router port (the default).</b> Decibel asks your router to open one port. Nothing else to install. Voice and chat both work.</p>
      <p><b>Tailscale.</b> Works behind any router and gives a real certificate, but every friend installs Tailscale too.</p>
      <p><b>A tunnel</b> (for example Cloudflare Tunnel, with your own account). Chat, files and invite pages work behind any router. <span class="warn-t">Voice and screen sharing still need the router port or Tailscale</span>, because tunnels don't carry them.</p>
    </div>
    <div><button class="btn" id="again">Check again</button></div>
  </div>`
  $('#again', main).addEventListener('click', () => reach(main))
  const msg = $('#reach-msg', main)
  $('#pm-on', main)?.addEventListener('click', async (e) => {
    try { await api('settings/set', { port_mapping: true }); e.target.disabled = true; restartOffer(msg, main, 'reach') } catch (err) { msg.textContent = err.message }
  })
  $('#ph', main)?.addEventListener('submit', async (e) => {
    e.preventDefault()
    try { await api('settings/set', { public_host: e.target.public_host.value.trim() }); restartOffer(msg, main, 'reach') } catch (err) { msg.textContent = err.message }
  })
}

async function logs(main) {
  let filter = ''
  const draw = async () => {
    const { lines } = await api('logs')
    const shown = filter ? lines.filter((l) => l.toLowerCase().includes(filter)) : lines
    const box = $('#logbox', main)
    const atEnd = !box || box.scrollTop + box.clientHeight >= box.scrollHeight - 20
    if (!box) {
      main.innerHTML = `<div class="page">${head('Logs', 'What the server wrote down recently (the last 2000 lines, kept in memory). Useful when something goes wrong: copy it and send it to whoever helps you.')}
        <div class="row"><input id="flt" placeholder="Filter, e.g. voice" aria-label="Filter"><button class="btn small" id="cp">Copy all</button><span class="faint" id="cnt"></span></div>
        <pre class="logs" id="logbox" tabindex="0"></pre></div>`
      $('#flt', main).addEventListener('input', (e) => { filter = e.target.value.toLowerCase(); draw() })
      $('#cp', main).addEventListener('click', async () => copy((await api('logs')).lines.join('\n')))
    }
    const b = $('#logbox', main)
    b.textContent = shown.join('\n') || 'Nothing logged yet.'
    $('#cnt', main).textContent = `${shown.length} lines`
    if (atEnd) b.scrollTop = b.scrollHeight
  }
  await draw()
  every(5000, () => draw().catch(() => {}))
}

// ---- Storage ----
async function storage(main) {
  const s = await api('storage')
  const parts = [['Messages and server data', s.db], ['Pictures and files', s.files], ['Direct message attachments (encrypted)', s.dm_blobs], ['Backups', s.backups], ['Other', s.other]]
  const opt = (v, cur, label) => `<option value="${v}" ${Number(cur) === v ? 'selected' : ''}>${label}</option>`
  main.innerHTML = `<div class="page">
    ${head('Storage', 'What takes space on this computer, and how long Decibel keeps things.')}
    <div class="grid">${stat('Decibel uses', bytes(s.total), esc(s.data_dir))}${stat('Free on the disk', s.disk_total ? bytes(s.disk_free) : 'unknown', s.disk_total ? 'of ' + bytes(s.disk_total) : '')}</div>
    <div class="card"><h3>What takes the space</h3><table><tbody>
      ${parts.map(([l, n]) => `<tr><td>${l}</td><td class="num">${bytes(n)}</td><td class="w40">${meter(s.total ? (100 * n) / s.total : 0)}</td></tr>`).join('')}
    </tbody></table></div>
    <div class="card"><h3>How long to keep things</h3>
      <div class="row bottom">
        <label class="field">Messages<select id="md">${opt(0, s.message_days, 'Forever')}${opt(30, s.message_days, '30 days')}${opt(90, s.message_days, '90 days')}${opt(365, s.message_days, '1 year')}</select></label>
        <label class="field">Undelivered direct messages<select id="dd">${opt(7, s.dm_keep_days, '7 days')}${opt(30, s.dm_keep_days, '30 days')}${opt(90, s.dm_keep_days, '90 days')}</select></label>
        <label class="field">Biggest upload<select id="up">${opt(10, s.upload_max_mb, '10 MB')}${opt(25, s.upload_max_mb, '25 MB')}${opt(50, s.upload_max_mb, '50 MB')}${opt(100, s.upload_max_mb, '100 MB')}</select></label>
        <button class="btn primary" id="save">Save</button>
      </div>
      <p class="faint gap-top">Older messages are deleted for everyone. Direct messages are encrypted; the server only holds them until your friends' devices pick them up.</p>
    </div>
    <div class="card"><h3>Clean up now</h3><p class="muted">Removes what is older than the times above and files nobody uses anymore. Decibel also does this every hour by itself.</p>
      <button class="btn" id="clean">Clean up now</button><div id="cleanout" class="gap-top faint"></div></div>
  </div>`
  $('#save', main).addEventListener('click', async () => {
    await api('storage/set', { message_days: Number($('#md', main).value), dm_keep_days: Number($('#dd', main).value), upload_max_mb: Number($('#up', main).value) })
    toast('Saved')
  })
  $('#clean', main).addEventListener('click', async (e) => {
    e.target.disabled = true
    const r = await api('storage/cleanup', {})
    $('#cleanout', main).textContent = r.done.length ? r.done.join('. ') : 'Nothing to clean up.'
    e.target.disabled = false
  })
}

// ---- Backups ----
async function backups(main) {
  const draw = async () => {
    const b = await api('backups')
    const st = await api('settings')
    main.innerHTML = `<div class="page">
      ${head('Backups', 'A backup is one file with everything needed to bring the server back: messages, files, settings and the server key.')}
      <div class="notice"><b>Keep backups private.</b> They contain all messages and the server's key. Copy them to a USB stick or another computer you trust.</div>
      <div class="card"><div class="row spread"><div><h3>Make a backup</h3><p class="muted">Takes a few seconds; the server keeps running.</p></div><button class="btn primary" id="mk">Make a backup now</button></div></div>
      <div class="card"><h3>Automatic backups</h3>
        <div class="row bottom">
          <label class="field">Every day<select id="daily"><option value="1" ${b.daily ? 'selected' : ''}>On</option><option value="0" ${b.daily ? '' : 'selected'}>Off</option></select></label>
          <label class="field">Keep the newest<select id="keep">${[3, 7, 14, 30].map((n) => `<option value="${n}" ${b.keep === n ? 'selected' : ''}>${n} backups</option>`).join('')}</select></label>
          <button class="btn" id="save">Save</button>
        </div>
        <p class="faint gap-top">Stored in <span class="mono">${esc(b.dir)}</span>. A backup on the same disk doesn't help if the disk breaks: download one now and then.</p>
      </div>
      <div class="card"><h3>Backups on this computer</h3>
        ${b.backups.length ? `<table><thead><tr><th>Made</th><th>Size</th><th></th></tr></thead><tbody>
          ${b.backups.map((x) => `<tr><td>${when(x.at)}</td><td>${bytes(x.size)}</td><td class="right"><a class="btn small" href="/admin/api/backups/download?name=${encodeURIComponent(x.name)}" download>Download</a> <button class="btn small danger" data-del="${esc(x.name)}">Delete</button></td></tr>`).join('')}
        </tbody></table>` : '<p class="faint">No backups yet.</p>'}
      </div>
      <div class="card"><h3>Bringing a backup back</h3><ol class="muted">
        <li>Stop the server.</li><li>Run <span class="mono">decibel restore &lt;backup.zip&gt; --into &lt;folder&gt;</span> (an empty folder; add <span class="mono">--force</span> to replace a server that is there).</li><li>Start the server in that folder. Friends reconnect by themselves; nobody needs a new invite.</li></ol></div>
      <div class="card"><h3>Move this server to another computer</h3>
        <ol class="muted">
          <li>Download a fresh backup above and copy it to the new computer.</li>
          <li>There, install Decibel Server and run <span class="mono">decibel restore &lt;backup.zip&gt; --into &lt;folder&gt;</span>, then start it. The server key comes along, so the fingerprint stays the same.</li>
          <li>If the address changes, enter the new one here and keep this server running for a while: apps that connect here move over by themselves, but only if the new address shows the same fingerprint.</li>
        </ol>
        <div class="row bottom">
          <label class="field grow">New address <input id="moved" placeholder="new-host.example:7700" value="${esc(st.moved_to || '')}" ${st.owner ? '' : 'disabled'} /></label>
          <button class="btn" id="savemove" ${st.owner ? '' : 'disabled'}>Save</button>
        </div>
        ${st.moved_to ? `<p class="faint gap-top">Apps are being sent to <span class="mono">${esc(st.moved_to)}</span>. Clear the field to stop.</p>` : ''}
        ${st.owner ? '' : '<p class="faint gap-top">Only the owner can set this.</p>'}
      </div>
    </div>`
    $('#mk', main).addEventListener('click', async (e) => {
      e.target.disabled = true
      e.target.textContent = 'Making the backup…'
      try { await api('backups/create', {}); toast('Backup made') } finally { draw() }
    })
    $('#savemove', main).addEventListener('click', async () => { await api('settings/set', { moved_to: $('#moved', main).value.trim() }); toast('Saved'); draw() })
    $('#save', main).addEventListener('click', async () => { await api('backups/settings', { daily: $('#daily', main).value === '1', keep: Number($('#keep', main).value) }); toast('Saved') })
    for (const d of main.querySelectorAll('[data-del]')) d.addEventListener('click', async () => {
      if (!confirm('Delete this backup?')) return
      await api('backups/delete', { name: d.dataset.del })
      draw()
    })
  }
  await draw()
}

// ---- Music bot (internal/musicbot) ----
async function music(main) {
  const draw = async () => {
    const m = await api('musicbot')
    const hb = await api('helperbot').catch(() => ({ available: false }))
    main.innerHTML = `<div class="page">
      ${head('Bots', 'Decibel\'s own bots. They join your server as members with a Bot tag; turn them on or off here.')}
      ${hb.available ? `<div class="card"><div class="row spread">
        <div><h3>Helper · ${hb.enabled ? 'On' : 'Off'}</h3><p class="muted">${hb.enabled ? esc(hb.status || 'starting…') : 'Reminders (!remind 2h call mom), role buttons (!roles Minecraft, Valheim) and a welcome for new members (!welcome #general Hi {name}!). !help lists everything.'}</p></div>
        <button class="btn ${hb.enabled ? '' : 'primary'}" id="htoggle">${hb.enabled ? 'Turn off' : 'Turn on'}</button></div>
        <div class="row bottom gap-top"><label class="field grow">Shown as<input id="hnm" maxlength="32" value="${esc(hb.name || 'Helper')}"></label><button class="btn" id="hsave">Save</button></div>
        <p class="faint gap-top">For role buttons, give the helper a role with “Manage roles” placed above the roles it should hand out (Server settings &gt; Roles in the app).</p></div>` : ''}
      <h2 class="sub">Music bot</h2>
      <p class="muted">Plays YouTube songs in voice channels. Members type !play and a link or a song name; Spotify song links work too.</p>
      ${m.voice ? '' : '<div class="notice">Voice channels are off on this server (Settings). The bot needs them.</div>'}
      <div class="card"><div class="row spread">
        <div><h3>${m.enabled ? 'On' : 'Off'}</h3><p class="muted">${m.enabled ? esc(m.status || 'starting…') : 'Turn it on and the bot joins your server as a member called “' + esc(m.name || 'Music') + '”.'}</p>
        ${m.error ? `<p class="bad-t">${esc(m.error)}</p>` : ''}</div>
        <button class="btn ${m.enabled ? '' : 'primary'}" id="toggle">${m.enabled ? 'Turn off' : 'Turn on'}</button>
      </div></div>
      <div class="card"><h3>Name</h3><div class="row bottom">
        <label class="field grow">Shown as<input id="nm" maxlength="32" value="${esc(m.name || 'Music')}"></label>
        <button class="btn" id="savename">Save</button></div>
        <p class="faint gap-top">Give it a role in the Decibel app (Server settings &gt; Members) to choose which channels it may use.</p></div>
      <div class="card"><h3>yt-dlp</h3>
        <p class="muted">The bot uses <a href="https://github.com/yt-dlp/yt-dlp" target="_blank" rel="noopener">yt-dlp</a>, a free program, to find songs and fetch their sound from YouTube. Decibel downloads the official build for this computer from GitHub, checks it, and refreshes it every week.</p>
        <p>${esc(m.ytdlp || 'Not downloaded yet: it is fetched when the bot starts.')}${m.ytdlp_version ? ` · version <span class="mono">${esc(m.ytdlp_version)}</span>` : ''}</p>
        <p class="faint">${m.ffmpeg ? 'ffmpeg is installed: videos without Opus sound get converted.' : 'Optional: install ffmpeg so the rare videos without Opus sound can play too.'}</p>
        <button class="btn" id="upd">Update yt-dlp now</button></div>
      <div class="card"><h3>What hosts should know</h3><ul class="muted">
        <li>Your server fetches the music, so YouTube sees your server's internet address, not your members'.</li>
        <li>You decide what is played on your server. Playing music for others can be limited by YouTube's terms and copyright where you live.</li>
        <li>Commands: <span class="mono">!play</span> · <span class="mono">!pause</span> · <span class="mono">!resume</span> · <span class="mono">!skip</span> · <span class="mono">!stop</span> · <span class="mono">!queue</span> · <span class="mono">!remove 2</span> · <span class="mono">!leave</span> · <span class="mono">!help</span></li>
      </ul></div>
    </div>`
    if (hb.available) {
      $('#htoggle', main).addEventListener('click', async () => { await api('helperbot/set', { enabled: !hb.enabled }); toast(hb.enabled ? 'Turned off' : 'Turned on'); setTimeout(draw, 3500) })
      $('#hsave', main).addEventListener('click', async () => { try { await api('helperbot/set', { name: $('#hnm', main).value.trim() }); toast('Saved') } catch (e) { toast(e.message) } })
    }
    $('#toggle', main).addEventListener('click', async () => { await api('musicbot/set', { enabled: !m.enabled }); toast(m.enabled ? 'Turned off' : 'Turned on'); setTimeout(draw, 3500) })
    $('#savename', main).addEventListener('click', async () => { try { await api('musicbot/set', { name: $('#nm', main).value.trim() }); toast('Saved') } catch (e) { toast(e.message) } })
    $('#upd', main).addEventListener('click', async (e) => {
      e.target.disabled = true; e.target.textContent = 'Downloading…'
      try { await api('musicbot/update', {}); toast('yt-dlp updated') } catch (err) { toast(err.message) } finally { draw() }
    })
  }
  await draw()
  every(5000, draw)
}

// ---- Community directories (listing is opt-in, owner only) ----
async function directories(main) {
  const draw = async () => {
    const d = await api('directory')
    const listedText = d.listed ? (d.problem ? esc(d.problem) : 'Listed. People who keep a directory can add your server with the link below.') : 'Not listed. Nobody can find this server through a directory.'
    main.innerHTML = `<div class="page">
      ${head('Directories', 'Directories are lists of public servers that people run, so others can find communities. Decibel has no official list. Listing is off unless you turn it on.')}
      <div class="card"><div class="row spread">
        <div><h3>${d.listed ? 'Listed' : 'Not listed'}</h3><p class="muted">${listedText}</p></div>
        ${d.owner ? `<button class="btn ${d.listed ? '' : 'primary'}" id="dtoggle">${d.listed ? 'Stop listing' : 'List this server'}</button>` : '<p class="faint">Only the owner can turn this on or off.</p>'}
      </div>
      ${d.listed && d.link ? `<label class="field gap-top">Link for directory keepers<input class="mono" readonly value="${esc(d.link)}" id="dlink"></label>
        <p class="faint">It carries a public invite that never runs out (Invites page) and your server's fingerprint. A directory can only list you while you're listed: your server signs its own entry.</p>` : ''}
      </div>
      <div class="card"><h3>What a directory shows</h3>
        <label class="field">About (up to 300 characters)<textarea id="dabout" maxlength="300" rows="3">${esc(d.about || '')}</textarea></label>
        <div class="row bottom gap-top">
          <label class="field grow">Tags (up to 5, comma separated)<input id="dtags" value="${esc((d.tags || []).join(', '))}" placeholder="games, minecraft, de"></label>
          <label class="field">Language<input id="dlang" maxlength="8" size="6" value="${esc(d.lang || '')}" placeholder="en"></label>
          <button class="btn" id="dsave">Save</button>
        </div>
        <p class="faint gap-top">Also shown: the server name (${esc(d.name)}), its icon, and rough numbers of members and people online (rounded).</p></div>
      <div class="card"><h3>Run your own directory</h3><p class="muted">Put your servers' links in a text file, one per line, then run <span class="mono">decibel directory build servers.txt --name "My list" --out directory.json</span> and put the file anywhere on the web. People add its address in the app under Home &gt; Find communities.</p></div>
    </div>`
    if (d.owner) $('#dtoggle', main).addEventListener('click', async () => { try { await api('directory/set', { listed: !d.listed }); toast(d.listed ? 'No longer listed' : 'Listed') } catch (e) { toast(e.message) } draw() })
    $('#dsave', main).addEventListener('click', async () => {
      try {
        await api('directory/set', { about: $('#dabout', main).value, tags: $('#dtags', main).value.split(','), lang: $('#dlang', main).value })
        toast('Saved'); draw()
      } catch (e) { toast(e.message) }
    })
    $('#dlink', main)?.addEventListener('focus', (e) => e.target.select())
  }
  await draw()
}

// ---- Shared ban lists (follow friendly servers' lists; publish yours from the ban dialog in the app) ----
async function banlists(main) {
  const draw = async () => {
    const d = await api('banlists')
    const when = (ms) => ms ? new Date(ms).toLocaleString() : 'not yet'
    main.innerHTML = `<div class="page">
      ${head('Ban lists', 'Friendly servers can share their bans. Follow a server you trust, and people it banned are flagged (or kept out) here too. Nobody is removed automatically.')}
      <div class="card"><h3>Follow a server's list</h3>
        <div class="row bottom">
          <label class="field grow">Its invite link (or the link from its Ban lists page)<input id="blink" class="mono" placeholder="decibel://friends.example.org:7700/?fp=…"></label>
          <label class="field">When someone on it joins<select id="bmode"><option value="notify">Tell moderators</option><option value="block">Keep them out</option></select></label>
          <button class="btn primary" id="badd">Follow</button>
        </div>
        <p class="faint gap-top">The link carries the server's fingerprint. If that server's key ever changes, following stops and says so here.</p></div>
      ${d.follows.length ? `<table class="tbl"><thead><tr><th>Server</th><th>Bans</th><th>When someone on it joins</th><th>Checked</th><th></th></tr></thead><tbody>
        ${d.follows.map((f) => `<tr><td><b>${esc(f.name || f.address)}</b><br><span class="faint mono">${esc(f.address)}</span>${f.error ? `<br><span class="bad-t">${esc(f.error)}</span>` : ''}${f.error.startsWith('Paused:') ? `<br><button class="btn gap-top" data-accept="${f.id}">Accept the new names</button>` : ''}</td>
          <td>${f.count}</td>
          <td><select data-mode="${f.id}"><option value="notify" ${f.mode === 'notify' ? 'selected' : ''}>Tell moderators</option><option value="block" ${f.mode === 'block' ? 'selected' : ''}>Keep them out</option></select></td>
          <td class="faint">${esc(when(f.fetched_at))}</td>
          <td><button class="btn" data-rm="${f.id}">Stop following</button></td></tr>`).join('')}
        </tbody></table>
        <button class="btn gap-top" id="brefresh">Check all now</button>` : '<p class="faint">Not following any lists.</p>'}
      <div class="card gap-top"><h3>Your list</h3>
        <p class="muted">${d.shared ? `You share ${d.shared} ${d.shared === 1 ? 'ban' : 'bans'}.` : 'You share no bans yet.'} Moderators share a ban by ticking “Share this ban” when they ban someone in the app. Friendly servers follow your list with this link:</p>
        <input class="mono full" readonly value="${esc(d.link)}" id="bown"></div>
    </div>`
    $('#badd', main).addEventListener('click', async () => {
      try { await api('banlists/set', { action: 'add', link: $('#blink', main).value, mode: $('#bmode', main).value }); toast('Following'); setTimeout(draw, 1500) } catch (e) { toast(e.message) }
    })
    main.querySelectorAll('[data-mode]').forEach((s) => s.addEventListener('change', async () => { await api('banlists/set', { action: 'mode', id: Number(s.dataset.mode), mode: s.value }); toast('Saved') }))
    main.querySelectorAll('[data-rm]').forEach((b) => b.addEventListener('click', async () => { await api('banlists/set', { action: 'remove', id: Number(b.dataset.rm) }); draw() }))
    main.querySelectorAll('[data-accept]').forEach((b) => b.addEventListener('click', async () => { b.disabled = true; await api('banlists/set', { action: 'accept', id: Number(b.dataset.accept) }); toast('Accepted'); draw() }))
    $('#brefresh', main)?.addEventListener('click', async (e) => { e.target.disabled = true; await api('banlists/set', { action: 'refresh' }); draw() })
    $('#bown', main).addEventListener('focus', (e) => e.target.select())
  }
  await draw()
}

// ---- Updates (checked only when this page opens) ----
async function updates(main) {
  main.innerHTML = `<div class="page">${head('Updates', 'New versions of the server program. Decibel only checks when you open this page.')}<div class="card"><p class="muted">Checking…</p></div></div>`
  const u = await api('update')
  let body
  if (u.error) body = `<div class="card status warn"><span class="dot" aria-hidden="true"></span><div><h2>Couldn't check</h2><p class="muted">${esc(u.error)}</p></div></div>`
  else if (!u.newer) body = `<div class="card status"><span class="dot" aria-hidden="true"></span><div><h2>You have the newest version</h2><p class="muted">Version ${esc(u.current)}.</p></div></div>`
  else body = `<div class="card status warn"><span class="dot" aria-hidden="true"></span><div><h2>Version ${esc(u.latest)} is out</h2>
      <p class="muted">You have ${esc(u.current)}.${u.date ? ' Released ' + esc(u.date) + '.' : ''}</p>
      ${u.notes ? `<p class="notes">${esc(u.notes)}</p>` : ''}
      ${!u.has_build ? `<p class="bad-t">There is no build for this computer (${esc(u.platform)}) in this release.</p>`
        : u.can_install ? `<p class="faint">Updating downloads the new program, checks its signature, and restarts the server (everyone reconnects by themselves within seconds). The old program is kept next to it.</p><button class="btn primary" id="go">Update now</button>`
        : u.container ? '<p class="faint">This server runs in Docker. Update it on the computer it runs on: <code>docker compose pull &amp;&amp; docker compose up -d</code> in its folder. Your data stays in the volume.</p>'
        : '<p class="faint">This server can\'t update itself here. Download the new version from the releases page.</p>'}
    </div></div>`
  main.innerHTML = `<div class="page">${head('Updates', 'New versions of the server program. Decibel only checks when you open this page.')}${body}
    <p class="faint">Updates come from <a href="https://github.com/safetymax/decibel-releases/releases" target="_blank" rel="noopener noreferrer">the public Decibel releases page</a> and are signed, so a changed download is refused.</p></div>`
  const go = $('#go', main)
  if (go) go.addEventListener('click', async () => {
    if (!confirm(`Update to ${u.latest} and restart the server?`)) return
    go.disabled = true
    go.textContent = 'Downloading and checking…'
    try {
      await api('update/install', {})
      main.innerHTML = `<div class="page">${head('Updating…', 'The server restarts with the new version. This page comes back by itself.')}</div>`
      const t0 = Date.now()
      const poll = setInterval(async () => { try { const r = await fetch('/admin/api/me'); if (r.ok && Date.now() - t0 > 2000) { clearInterval(poll); location.hash = '#updates'; location.reload() } } catch { /* still restarting */ } }, 1000)
    } catch (e) { go.disabled = false; go.textContent = 'Update now'; toast(e.message) }
  })
}

// ---- Settings ----
// Restart the server and come back to a page when it answers again.
async function restartNow(main, back = 'overview') {
  if (!confirm('Restart the server now? Everyone is disconnected for a few seconds and reconnects by themselves.')) return
  await api('restart', {})
  main.innerHTML = `<div class="page">${head('Restarting…', 'The page comes back by itself when the server is up again.')}</div>`
  const t0 = Date.now()
  const poll = setInterval(async () => {
    try { const r = await fetch('/admin/api/me'); if (r.ok && Date.now() - t0 > 2000) { clearInterval(poll); location.hash = '#' + back; location.reload() } } catch { /* still down */ }
  }, 1000)
}
// After saving a change that needs a restart: say so, with the button right there (UX review H3).
function restartOffer(el, main, back) {
  el.innerHTML = `Saved. This takes effect after a restart. <button class="btn small primary" type="button" data-testid="restart-now">Restart now</button>`
  $('[data-testid="restart-now"]', el).addEventListener('click', () => restartNow(main, back))
}

async function settings(main) {
  const s = await api('settings')
  const yes = (k) => s[k] ? 'checked' : ''
  const cut = (s.listen || '').lastIndexOf(':')
  const lhost = cut >= 0 ? s.listen.slice(0, cut) : '', port = cut >= 0 ? s.listen.slice(cut + 1) : '7700'
  const listenPlain = ['', '0.0.0.0', '[::]', '::'].includes(lhost)
  main.innerHTML = `<div class="page">
    ${head('Settings', 'The hosting side of your server. Channels, roles and rules are in the Decibel app (Server settings).')}
    <form class="card form" id="f">
      <label class="field">Server name<input name="name" value="${esc(s.name)}" maxlength="64" required></label>
      <label class="field">Short description<input name="description" value="${esc(s.description)}" maxlength="300" placeholder="What your server is about"></label>
      <label class="check-row"><input type="checkbox" name="voice" ${yes('voice')}><span><b>Voice channels</b><br><span class="faint">Talking in voice channels. Needs the server's port to be reachable over UDP.</span></span></label>
      <label class="check-row"><input type="checkbox" name="screen_share" ${yes('screen_share')}><span><b>Screen sharing</b><br><span class="faint">Members can show their screen in voice channels.</span></span></label>
      ${s.owner ? `
      <label class="check-row"><input type="checkbox" name="port_mapping" ${yes('port_mapping')}><span><b>Ask the router to open the port</b><br><span class="faint">So friends outside your home can connect (UPnP). Turn off if you open the port yourself or use Tailscale.</span></span></label>
      <label class="field">Address friends use (optional)<input name="public_host" value="${esc(s.public_host)}" placeholder="e.g. myserver.example.com"><span class="faint">Leave empty and Decibel uses your internet address.</span></label>
      <label class="field">Port<input name="port" type="number" min="1" max="65535" value="${esc(port)}" class="short"><span class="faint">Friends need this number (TCP and UDP). Change it only if another program uses ${esc(port)}.</span></label>
      <details class="adv"${listenPlain ? '' : ' open'}><summary class="faint">Advanced: listen address</summary>
        <label class="field">Listen address<input name="listen" value="${esc(s.listen)}" placeholder="0.0.0.0:7700"><span class="faint">Which network this computer listens on, with the port. The port field above changes the number here.</span></label></details>` : '<p class="faint">Network settings can only be changed by the owner.</p>'}
      <div class="row"><button class="btn primary" type="submit">Save</button><span id="msg" class="faint" role="status"></span></div>
    </form>
    <div class="card"><div class="row spread"><div><h3>Restart the server</h3><p class="muted">Needed after changing network settings. Everyone is disconnected for a few seconds and reconnects by themselves.</p></div>
      <button class="btn" id="rs">Restart</button></div></div>
  </div>`
  const f = $('#f', main)
  f.addEventListener('submit', async (e) => {
    e.preventDefault()
    const v = { name: f.name.value.trim(), description: f.description.value.trim(), voice: f.voice.checked, screen_share: f.screen_share.checked }
    if (s.owner) {
      let listen = f.listen.value.trim()
      const p = String(f.port.value).trim()
      if (p && p !== port && listen === s.listen) listen = (lhost || '0.0.0.0') + ':' + p
      Object.assign(v, { port_mapping: f.port_mapping.checked, public_host: f.public_host.value.trim(), listen })
    }
    try {
      const r = await api('settings/set', v)
      const changed = s.owner && (v.listen !== s.listen || v.port_mapping !== !!s.port_mapping || v.public_host !== (s.public_host || '') || v.voice !== !!s.voice)
      if (r.restart && changed) restartOffer($('#msg', main), main, 'settings'); else $('#msg', main).textContent = 'Saved.'
      $('#srv-name').textContent = v.name
    } catch (err) { $('#msg', main).textContent = err.message }
  })
  $('#rs', main).addEventListener('click', () => restartNow(main, 'settings'))
}

signIn().then((ok) => { if (ok) render() }).catch((e) => showSignin(e.message))
