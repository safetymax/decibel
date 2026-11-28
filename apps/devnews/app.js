// Dev News: latest release + changelog + GitHub issues (feeds the server fetches), and bug reports /
// wishes (collections). All text is put into the page with textContent, never as HTML.
const $ = (s) => document.querySelector(s)
const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e }
const day = (t) => new Date(t).toLocaleDateString([], { year: 'numeric', month: 'short', day: 'numeric' })
const ago = (t) => { const s = (Date.now() - t) / 1000; return s < 60 ? 'just now' : s < 3600 ? `${Math.floor(s / 60)} min ago` : s < 86400 ? `${Math.floor(s / 3600)} h ago` : day(t) }
const STATUS = { '': 'new', seen: 'seen', planned: 'planned', working: 'working on it', fixed: 'fixed', done: 'done', wontfix: "won't do", duplicate: 'duplicate' }
let names = {}
let latest = ''

/** Release notes: "- item" lines become a list, other lines paragraphs, **bold** kept as bold. */
function notes(target, text) {
  target.replaceChildren()
  let ul = null
  for (const raw of String(text || '').split(/\r?\n/)) {
    const line = raw.trim()
    if (!line) { ul = null; continue }
    const bullet = /^[-*]\s+/.test(line)
    const node = el(bullet ? 'li' : 'p')
    line.replace(/^[-*]\s+/, '').replace(/^#+\s*/, '').split(/(\*\*[^*]+\*\*)/).forEach((part) => {
      node.append(/^\*\*[^*]+\*\*$/.test(part) ? el('b', null, part.slice(2, -2)) : document.createTextNode(part))
    })
    if (bullet) { if (!ul) { ul = el('ul'); target.append(ul) } ul.append(node) } else { ul = null; target.append(node) }
  }
}

function avatar(token) {
  const n = names[token]
  if (n?.avatar) { const i = el('img', 'av'); i.src = n.avatar; i.alt = ''; return i }
  return el('span', 'av', (n?.name || '?').slice(0, 1).toUpperCase())
}

// The release notes end with the moth picture (an <img> to the website). The app may only show its own
// pictures, so it takes the pose from that line and shows its bundled copy (moth/<pose>.svg).
const POSES = ['hello', 'listening', 'voice', 'caughtup', 'asleep', 'curious', 'perched', 'lost', 'hurt']
function splitMoth(body) {
  const m = /<img[^>]*moth\/(\w+)\.svg[^>]*>/.exec(body || '')
  const pose = m && POSES.includes(m[1]) ? m[1] : null
  return { text: String(body || '').replace(/\n*<img[^>]*moth\/\w+\.svg[^>]*>\s*$/, ''), pose }
}
function mothImg(pose, size) {
  const i = document.createElement('img')
  i.src = 'moth/' + pose + '.svg'; i.width = size; i.height = size; i.alt = ''; i.className = 'moth'
  return i
}

async function loadReleases() {
  try {
    const { data, fetched_at } = await decibel.feed('releases')
    const rels = (Array.isArray(data) ? data : []).filter((r) => !r.draft)
    const top = rels[0]
    if (top) {
      latest = String(top.tag_name || '').replace(/^v/, '')
      $('#ver').textContent = 'Decibel ' + latest
      $('#date').textContent = day(top.published_at)
      const tm = splitMoth(top.body)
      const [title, ...rest] = tm.text.split(/\r?\n/)
      const mh = $('#moth'); if (mh) mh.replaceChildren(...(tm.pose ? [mothImg(tm.pose, 64)] : []))
      $('#vtitle').textContent = rest.length ? title.replace(/^#+\s*/, '') : (top.name || '')
      notes($('#notes'), rest.length ? rest.join('\n') : tm.text)
      const gh = $('#gh'); gh.hidden = false; gh.onclick = () => decibel.open(top.html_url)
      document.querySelectorAll('input[name=version]').forEach((i) => (i.placeholder = 'Version (newest: ' + latest + ')'))
    } else $('#ver').textContent = 'No release yet'
    $('#fetched').textContent = 'Checked ' + ago(fetched_at)
    const list = $('#releases')
    list.replaceChildren()
    for (const r of rels) {
      const li = el('li', 'rel'), d = el('details'), s = el('summary')
      s.append(el('b', null, r.name || r.tag_name), el('span', 'faint small', day(r.published_at)))
      const rm = splitMoth(r.body)
      if (rm.pose) s.prepend(mothImg(rm.pose, 28))
      const body = el('div', 'notes'); notes(body, rm.text)
      d.append(s, body); li.append(d); list.append(li)
      if (r === top) d.open = true
    }
  } catch (e) {
    $('#ver').textContent = 'News unavailable'
    $('#notes').textContent = e?.msg || 'The server could not reach GitHub right now.'
  }
}

async function loadIssues() {
  const ul = $('#issues')
  try {
    const { data } = await decibel.feed('issues')
    const issues = (Array.isArray(data) ? data : []).filter((i) => !i.pull_request)
    $('#n-issues').textContent = issues.length ? String(issues.length) : ''
    ul.replaceChildren()
    if (!issues.length) ul.append(el('li', 'empty', 'No open issues on GitHub.'))
    for (const i of issues) {
      const li = el('li', 'card'), h = el('div', 'ihead')
      const t = el('button', 'lnk ititle', `#${i.number} ${i.title}`); t.onclick = () => decibel.open(i.html_url)
      h.append(t, el('span', 'faint small', 'opened ' + ago(new Date(i.created_at).getTime())))
      for (const l of i.labels || []) h.append(el('span', 'chip', l.name))
      li.append(h); ul.append(li)
    }
  } catch (e) { ul.replaceChildren(el('li', 'empty', e?.msg || 'Could not load issues.')) }
}

async function loadItems(coll) {
  const ul = $('#list-' + coll)
  try {
    const { items } = await decibel.list(coll)
    if (items.some((it) => !names[it.author])) { try { names = await decibel.names() } catch { /* keep the old list */ } }
    $('#n-' + coll).textContent = items.length ? String(items.length) : ''
    ul.replaceChildren()
    if (!items.length) ul.append(el('li', 'empty', coll === 'bugs' ? 'No bug reports yet.' : 'No wishes yet.'))
    for (const it of items) {
      const li = el('li', 'item'), body = el('div'), h = el('div', 'ihead')
      h.append(el('b', null, names[it.author]?.name || 'Someone'), el('span', 'faint small', ago(it.created_at)), el('span', 'chip ' + (it.status || ''), STATUS[it.status] ?? it.status))
      if (it.doc.version || it.doc.where) h.append(el('span', 'faint small', [it.doc.version, it.doc.where].filter(Boolean).join(' · ')))
      body.append(h, el('div', 'ititle', it.doc.title || ''))
      if (it.doc.text) body.append(el('div', 'itext', it.doc.text))
      if (it.note) body.append(el('div', 'note', 'Developer: ' + it.note))
      li.append(avatar(it.author), body); ul.append(li)
    }
  } catch (e) { ul.replaceChildren(el('li', 'empty', e?.msg || 'Could not load.')) }
}

for (const f of document.querySelectorAll('form[data-coll]')) {
  f.addEventListener('submit', async (e) => {
    e.preventDefault()
    const coll = f.dataset.coll, msg = f.querySelector('.msg'), btn = f.querySelector('button')
    const doc = Object.fromEntries(new FormData(f).entries())
    btn.disabled = true; msg.textContent = 'Sending…'
    try {
      await decibel.add(coll, doc)
      f.reset(); msg.textContent = 'Thank you, it is on the list.'
      loadItems(coll)
    } catch (err) { msg.textContent = err?.msg || 'Could not send.' }
    btn.disabled = false
  })
}

for (const t of document.querySelectorAll('[role=tab]')) {
  t.addEventListener('click', () => {
    for (const x of document.querySelectorAll('[role=tab]')) x.setAttribute('aria-selected', String(x === t))
    for (const p of document.querySelectorAll('[data-panel]')) p.hidden = p.dataset.panel !== t.dataset.tab
  })
}

decibel.on('changed', ({ collection }) => loadItems(collection))

;(async () => {
  try { names = await decibel.names() } catch { names = {} }
  loadReleases(); loadIssues(); loadItems('bugs'); loadItems('wishes')
  setInterval(() => { loadReleases(); loadIssues() }, 10 * 60_000)
})()
