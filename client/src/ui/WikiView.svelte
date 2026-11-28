<script lang="ts">
  // A wiki channel: pages on the left, the page on the right; Edit / History / Delete.
  // Editing needs Send in this channel. Saving checks the version you started from: if someone saved
  // in between, your text stays in the editor and you choose (server internal/app/wiki.go).
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import { P } from '../lib/perm'
  import { parseWiki, outline } from '../lib/wikimd'
  import { ago } from '../lib/mentionlist'
  import Icon from '../lib/icons/Icon.svelte'
  import Markdown from './Markdown.svelte'

  interface Page { id: number; channel_id: number; title: string; body?: string; version: number; updated_at: number; updated_by: string; created_by: string }
  interface Rev { version: number; title: string; edited_by: string; edited_at: number }
  let { server }: { server: ServerState } = $props()
  let chId = $derived(app.activeChannel[server.hostPort])
  let channel = $derived(server.channels.find((c) => c.id === chId))
  let canEdit = $derived(server.can(P.SEND, chId))
  let pages = $state<Page[]>([])
  let page = $state<Page | null>(null)
  let err = $state('')
  let mode = $state<'read' | 'edit' | 'history'>('read')
  let draft = $state({ title: '', body: '' })
  let base = $state(0)
  let conflict = $state<Page | null>(null)
  let busy = $state(false)
  let preview = $state(false)
  let revs = $state<Rev[]>([])
  let oldRev = $state<(Rev & { body: string }) | null>(null)
  let emoji = $derived(new Set(server.emoji.map((e) => e.name)))
  let blocks = $derived(parseWiki((oldRev ? oldRev.body : mode === 'edit' ? draft.body : page?.body) ?? '', { emoji }))
  let toc = $derived(outline(blocks))

  async function loadList(keep?: number) {
    try {
      pages = (await server.conn.request<{ pages: Page[] }>('wiki.list', { channel_id: chId })).pages ?? []
      const want = keep ?? page?.id ?? pages[0]?.id
      if (want && pages.some((p) => p.id === want)) await open(want); else page = null
    } catch (e: any) { err = e?.msg ?? String(e) }
  }
  async function open(id: number) {
    err = ''; oldRev = null
    try { page = (await server.conn.request<{ page: Page }>('wiki.get', { id })).page; if (mode !== 'edit') mode = 'read' }
    catch (e: any) { err = e?.msg ?? String(e) }
  }
  $effect(() => { if (chId && server.status === 'ready') { mode = 'read'; page = null; loadList() } })
  // live: someone else saved or deleted a page here
  $effect(() => server.conn.on('wiki.changed', (d: { channel_id: number; page?: Page; deleted?: number }) => {
    if (d.channel_id !== chId) return
    if (d.deleted) { pages = pages.filter((p) => p.id !== d.deleted); if (page?.id === d.deleted && mode !== 'edit') page = null; return }
    if (!d.page) return
    const i = pages.findIndex((p) => p.id === d.page!.id)
    pages = i < 0 ? [...pages, d.page] : pages.map((p) => (p.id === d.page!.id ? d.page! : p))
    if (page?.id === d.page.id && mode === 'read' && d.page.version !== page.version) open(page.id)
  }))

  function startEdit(p: Page | null) {
    draft = p ? { title: p.title, body: p.body ?? '' } : { title: '', body: '' }
    base = p?.version ?? 0; conflict = null; preview = false; mode = 'edit'
    if (!p) page = null
  }
  async function save(force = false) {
    busy = true; err = ''
    try {
      const r = await server.conn.request<{ page: Page; conflict?: boolean }>('wiki.save', { channel_id: chId, id: page?.id ?? 0, title: draft.title, body: draft.body, base_version: force && conflict ? conflict.version : base })
      if (r.conflict) { conflict = r.page }
      else { page = r.page; conflict = null; mode = 'read'; await loadList(r.page.id) }
    } catch (e: any) { err = e?.msg ?? String(e) }
    busy = false
  }
  async function history() {
    if (!page) return
    mode = 'history'; oldRev = null
    try { revs = (await server.conn.request<{ revisions: Rev[] }>('wiki.history', { id: page.id })).revisions } catch (e: any) { err = e?.msg ?? String(e) }
  }
  async function showRev(v: number) {
    if (!page) return
    try { oldRev = (await server.conn.request<{ revision: Rev & { body: string } }>('wiki.revision', { id: page.id, version: v })).revision } catch (e: any) { err = e?.msg ?? String(e) }
  }
  function restore() { if (!oldRev || !page) return; draft = { title: oldRev.title, body: oldRev.body }; base = page.version; conflict = null; oldRev = null; mode = 'edit' }
  async function del() {
    if (!page || !confirm(`Delete the page "${page.title}"? Its history goes too.`)) return
    try { await server.conn.request('wiki.delete', { id: page.id }); page = null; await loadList() } catch (e: any) { err = e?.msg ?? String(e) }
  }
  let canDelete = $derived(!!page && (page.created_by === server.you.token || server.can(P.MANAGE_MESSAGES, chId)))
  function jump(id: string) { document.getElementById('wk-' + id)?.scrollIntoView({ behavior: app.settings.reduceMotion ? 'auto' : 'smooth', block: 'start' }) }
</script>

<div class="wiki">
  <header class="top"><Icon name="book" size={20} /><h1>{channel?.name ?? ''}</h1>{#if channel?.topic}<span class="faint topic">{channel.topic}</span>{/if}</header>
  <div class="cols">
    <nav class="pages" aria-label="Pages">
      {#each pages as p (p.id)}<button class:on={page?.id === p.id && mode !== 'edit'} onclick={() => { mode = 'read'; open(p.id) }}>{p.title}</button>{/each}
      {#if !pages.length}<p class="faint small">No pages yet.</p>{/if}
      {#if canEdit}<button class="new" onclick={() => startEdit(null)}><Icon name="plus" size={14} /> New page</button>{/if}
    </nav>
    <section class="page" data-testid="wiki-page">
      {#if err}<p class="error-text">{err}</p>{/if}
      {#if mode === 'edit'}
        {#if conflict}
          <div class="conflict" role="alert">
            <b>{server.displayName(conflict.updated_by)} saved this page while you were editing.</b>
            Your text is still here. <button class="lnk" onclick={() => { page = conflict; conflict = null; mode = 'read' }}>Show theirs (drops your changes)</button> or <button class="lnk" onclick={() => save(true)}>save mine over it</button> (theirs stays in History).
          </div>
        {/if}
        <input class="input title" maxlength="100" placeholder="Page title" aria-label="Page title" bind:value={draft.title} />
        <div class="tabs"><button class:on={!preview} onclick={() => (preview = false)}>Write</button><button class:on={preview} onclick={() => (preview = true)}>Preview</button><span class="faint small hint"># Heading, - list, **bold**, `code`, ``` code block, > quote, --- line</span></div>
        {#if preview}{@render body()}{:else}<textarea class="input editor" aria-label="Page text" bind:value={draft.body} placeholder="Write the page. Markdown works."></textarea>{/if}
        <div class="actions">
          <button class="btn ghost" onclick={() => { mode = 'read'; conflict = null; if (!page && pages[0]) open(pages[0].id) }}>Cancel</button>
          <button class="btn primary" disabled={busy || !draft.title.trim()} onclick={() => save()}>{page ? 'Save' : 'Create page'}</button>
        </div>
      {:else if page}
        <div class="head">
          <h2>{oldRev ? oldRev.title : page.title}</h2>
          <div class="tools">
            {#if canEdit && !oldRev}<button class="btn small" onclick={() => startEdit(page)}><Icon name="edit" size={14} /> Edit</button>{/if}
            <button class="btn small ghost" onclick={() => (mode === 'history' ? (mode = 'read', oldRev = null) : history())}><Icon name="clock" size={14} /> {mode === 'history' ? 'Close history' : 'History'}</button>
            {#if canDelete && !oldRev}<button class="btn small ghost danger" onclick={del}><Icon name="trash" size={14} /></button>{/if}
          </div>
        </div>
        <p class="faint small meta">{#if oldRev}Version {oldRev.version} by {server.displayName(oldRev.edited_by)}, {ago(oldRev.edited_at)}{#if canEdit} · <button class="lnk" onclick={restore}>Restore this version</button>{/if}{:else}Edited by {server.displayName(page.updated_by)}, {ago(page.updated_at)}{/if}</p>
        {#if mode === 'history'}
          <ol class="revs">{#each revs as r (r.version)}<li><button class:on={oldRev?.version === r.version} onclick={() => showRev(r.version)}>Version {r.version}<small class="faint"> · {server.displayName(r.edited_by)} · {ago(r.edited_at)}</small></button></li>{/each}</ol>
        {/if}
        {#if toc.length >= 3 && !oldRev}<nav class="toc" aria-label="On this page">{#each toc as h (h.id)}<button style:padding-left="{(h.level - 1) * 12}px" onclick={() => jump(h.id)}>{h.text}</button>{/each}</nav>{/if}
        {@render body()}
      {:else if !err}
        <p class="faint empty">{canEdit ? 'Start the first page: a server guide, rules, or plans.' : 'Nothing here yet.'}</p>
      {/if}
    </section>
  </div>
</div>

{#snippet body()}
  <article class="md">
    {#each blocks as b, i (i)}
      {#if b.type === 'h'}
        {#if b.level === 1}<h3 id="wk-{b.id}" class="h1"><Markdown nodes={b.nodes} {server} /></h3>{:else if b.level === 2}<h4 id="wk-{b.id}" class="h2"><Markdown nodes={b.nodes} {server} /></h4>{:else}<h5 id="wk-{b.id}" class="h3"><Markdown nodes={b.nodes} {server} /></h5>{/if}
      {:else if b.type === 'p'}<p><Markdown nodes={b.nodes} {server} /></p>
      {:else if b.type === 'ul'}<ul>{#each b.items as it}<li><Markdown nodes={it} {server} /></li>{/each}</ul>
      {:else if b.type === 'ol'}<ol>{#each b.items as it}<li><Markdown nodes={it} {server} /></li>{/each}</ol>
      {:else if b.type === 'pre'}<Markdown nodes={[{ type: 'pre', lang: b.lang, text: b.text }]} {server} />
      {:else if b.type === 'quote'}<blockquote><Markdown nodes={b.nodes} {server} /></blockquote>
      {:else if b.type === 'hr'}<hr />{/if}
    {/each}
  </article>
{/snippet}

<style>
  .wiki { display: flex; flex-direction: column; height: 100%; min-width: 0; flex: 1; }
  .top { height: 48px; flex: none; display: flex; align-items: center; gap: 10px; padding: 0 16px; border-bottom: 1px solid var(--db-border); }
  h1 { font: 600 1.0625rem var(--db-font-display); margin: 0; }
  .topic { font-size: 0.8125rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .cols { flex: 1; min-height: 0; display: flex; }
  .pages { width: 220px; flex: none; border-right: 1px solid var(--db-border); padding: 10px 8px; overflow-y: auto; display: flex; flex-direction: column; gap: 1px; }
  .pages button { text-align: left; border: 0; background: none; color: var(--db-text-2); padding: 6px 10px; border-radius: var(--db-radius-sm); cursor: pointer; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .pages button:hover { background: var(--db-hover); color: var(--db-text); }
  .pages button.on { background: var(--db-active); color: var(--db-text); }
  .pages .new { margin-top: 8px; color: var(--db-accent); display: inline-flex; align-items: center; gap: 6px; }
  .page { flex: 1; min-width: 0; overflow-y: auto; padding: 20px 32px 48px; }
  .head { display: flex; align-items: center; gap: 12px; }
  .head h2 { font: 600 1.6rem var(--db-font-display); margin: 0; flex: 1; min-width: 0; }
  .tools { display: flex; gap: 6px; }
  .meta { margin: 4px 0 16px; }
  .md { max-width: 760px; line-height: 1.6; }
  .md .h1 { font: 600 1.35rem var(--db-font-display); margin: 1.2em 0 .4em; }
  .md .h2 { font: 600 1.15rem var(--db-font-display); margin: 1.1em 0 .35em; }
  .md .h3 { font-size: 1rem; font-weight: 700; margin: 1em 0 .3em; }
  .md p { margin: 0 0 .8em; }
  .md ul, .md ol { margin: 0 0 .8em; padding-left: 1.4em; }
  .md blockquote { margin: 0 0 .8em; padding-left: 12px; border-left: 3px solid var(--db-border); color: var(--db-text-2); }
  .md hr { border: 0; border-top: 1px solid var(--db-border); margin: 1.2em 0; }
  .toc { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; margin: 0 0 16px; padding: 8px 12px; border-left: 2px solid var(--db-border); }
  .toc button { border: 0; background: none; color: var(--db-text-2); cursor: pointer; padding: 1px 0; font-size: 0.875rem; }
  .toc button:hover { color: var(--db-text); text-decoration: underline; }
  .title { font: 600 1.3rem var(--db-font-display); width: 100%; box-sizing: border-box; margin-bottom: 8px; }
  .tabs { display: flex; gap: 4px; align-items: center; margin-bottom: 6px; }
  .tabs button { border: 0; background: none; padding: 4px 10px; border-radius: var(--db-radius-sm); color: var(--db-text-2); cursor: pointer; }
  .tabs button.on { background: var(--db-active); color: var(--db-text); }
  .hint { margin-left: auto; }
  .editor { width: 100%; box-sizing: border-box; min-height: 360px; font-family: var(--db-font-mono, ui-monospace, monospace); font-size: 0.875rem; line-height: 1.5; resize: vertical; }
  .actions { display: flex; gap: 8px; justify-content: flex-end; margin-top: 10px; }
  .conflict { background: var(--db-surface-2); border-left: 3px solid var(--db-warn); padding: 10px 12px; border-radius: var(--db-radius-sm); margin-bottom: 10px; font-size: 0.875rem; }
  .lnk { border: 0; background: none; padding: 0; color: var(--db-accent); cursor: pointer; text-decoration: underline; font: inherit; }
  .revs { list-style: none; padding: 0; margin: 0 0 16px; display: grid; gap: 2px; max-width: 520px; }
  .revs button { width: 100%; text-align: left; border: 0; background: var(--db-surface-2); padding: 6px 10px; border-radius: var(--db-radius-sm); color: var(--db-text); cursor: pointer; }
  .revs button.on { box-shadow: inset 3px 0 var(--db-accent); }
  .small { font-size: 0.8125rem; }
  .empty { margin-top: 40px; }
  .danger { color: var(--db-danger); }
</style>
