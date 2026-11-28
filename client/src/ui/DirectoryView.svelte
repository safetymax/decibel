<script lang="ts">
  import EmptyState from './EmptyState.svelte'
  // Home > Find communities: directories are lists of public servers that people run. Decibel has no
  // official one; the list starts empty. Each entry is signed by its server (lib/directory.ts checks it),
  // and Join uses the normal invite flow with the fingerprint from that signed entry.
  import { app } from '../lib/state/app.svelte'
  import { desktopPublicFetch } from '../lib/net/desktop'
  import { isTauri } from '../lib/vault/tauri-store'
  import { loadDirectory, normalizeUrl, sizeText, type Directory, type Listing } from '../lib/directory'
  import { parseInvite } from '../lib/net/invite'
  import Icon from '../lib/icons/Icon.svelte'

  let addr = $state('')
  let err = $state('')
  let urls = $derived(app.settings.directories ?? [])
  let current = $state<string>('')
  let loaded = $state<{ url: string; dir: Directory; entries: Listing[]; leftOut: number } | null>(null)
  let loading = $state(false)
  let q = $state('')

  async function open(url: string) {
    current = url; err = ''; loading = true; loaded = null
    try { loaded = { url, ...(await loadDirectory(url, isTauri() ? desktopPublicFetch : fetch)) } } catch (e: any) { err = e.message }
    loading = false
  }
  function add() {
    err = ''
    let u: string
    try { u = normalizeUrl(addr) } catch (e: any) { err = e.message; return }
    if (!urls.includes(u)) app.set('directories', [...urls, u])
    addr = ''
    open(u)
  }
  function remove(u: string) {
    app.set('directories', urls.filter((x) => x !== u))
    if (current === u) { current = ''; loaded = null }
  }
  function join(l: Listing) {
    try { app.pendingInvite = parseInvite(l.link) } catch (e: any) { err = 'That entry has a broken join link: ' + e.message }
  }
  const joined = (l: Listing) => app.servers.some((s) => s.fp === l.fingerprint)
  let shown = $derived((loaded?.entries ?? []).filter((l) => {
    const t = q.trim().toLowerCase()
    return !t || l.name.toLowerCase().includes(t) || l.about.toLowerCase().includes(t) || (l.tags ?? []).some((g) => g.includes(t))
  }))
  if (urls.length && !current) open(urls[0])
</script>

<header class="top">
  <Icon name="search" size={20} /><h1>Find communities</h1>
  <span class="faint">Public servers from directories you add.</span>
</header>
<div class="body" data-testid="directories">
  <p class="intro">Directories are lists of public servers that people keep. Decibel has no official one, so add a directory you trust. Every server in it signed its own entry; Decibel checks that before you join. Opening a directory lets its host see your internet address.</p>
  <div class="add">
    <input class="input" bind:value={addr} placeholder="Directory address, e.g. lists.example.org/directory.json" aria-label="Directory address" onkeydown={(e) => e.key === 'Enter' && add()} />
    <button class="btn primary" onclick={add} data-testid="dir-add">Add</button>
  </div>
  {#if urls.length}
    <div class="dirs" role="tablist" aria-label="Your directories">
      {#each urls as u (u)}
        <span class="dir" class:on={current === u}>
          <button role="tab" aria-selected={current === u} onclick={() => open(u)} title={u}>{loaded?.url === u ? loaded.dir.name || new URL(u).host : new URL(u).host}</button>
          <button class="x" title="Remove this directory" aria-label="Remove this directory" onclick={() => remove(u)}><Icon name="x" size={12} /></button>
        </span>
      {/each}
    </div>
  {/if}
  {#if err}<p class="error-text">{err}</p>{/if}
  {#if loading}<p class="faint">Loading…</p>{/if}
  {#if loaded}
    {#if loaded.dir.about || loaded.dir.by}<p class="faint about">{loaded.dir.about}{loaded.dir.by ? ` Kept by ${loaded.dir.by}.` : ''}</p>{/if}
    {#if loaded.entries.length > 6}<input class="input filter" bind:value={q} placeholder="Filter by name, words or tag" aria-label="Filter servers" />{/if}
    <ul class="list">
      {#each shown as l (l.fingerprint)}
        <li class="card" data-testid="dir-entry">
          <span class="ic">{#if l.icon?.startsWith('data:image/')}<img src={l.icon} alt="" />{:else}{l.name.slice(0, 1).toUpperCase()}{/if}</span>
          <span class="txt">
            <b>{l.name}</b>
            {#if l.about}<span class="ab">{l.about}</span>{/if}
            <span class="meta faint">{sizeText(l)}{l.lang ? ` · ${l.lang}` : ''}{#each l.tags ?? [] as t (t)}<span class="tag">{t}</span>{/each}</span>
          </span>
          {#if joined(l)}<span class="faint small">Joined</span>{:else}<button class="btn" onclick={() => join(l)}>Join</button>{/if}
        </li>
      {/each}
    </ul>
    {#if !loaded.entries.length}<EmptyState icon="search" text="This directory has no servers yet." />{/if}
    {#if loaded.entries.length}<p class="faint small" data-testid="dir-honesty">Names, descriptions and member counts are what each server says about itself. The signature only proves the server agreed to be listed.</p>{/if}
    {#if loaded.leftOut}<p class="faint small">{loaded.leftOut} {loaded.leftOut === 1 ? 'entry was' : 'entries were'} left out: not signed by their server, or listed twice.</p>{/if}
  {:else if !urls.length}
    <EmptyState icon="search" text="No directories yet. When a friend or a community shares a directory address, add it above." />
  {/if}
</div>

<style>
  .top { height: 48px; flex: none; display: flex; align-items: center; gap: 10px; padding: 0 16px; border-bottom: 1px solid var(--db-border); min-width: 0; }
  .top .faint { font-size: 0.8125rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  h1 { font: 600 1.0625rem var(--db-font-display); margin: 0 8px 0 0; }
  .body { flex: 1; overflow-y: auto; padding: 18px 24px 40px; max-width: 760px; }
  .intro { margin: 0 0 14px; color: var(--db-text-2); font-size: 0.875rem; }
  .add { display: flex; gap: 8px; margin-bottom: 12px; }
  .add .input { flex: 1; min-width: 0; }
  .dirs { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 12px; }
  .dir { display: inline-flex; align-items: center; border-radius: 999px; background: var(--db-surface-2); }
  .dir.on { background: var(--db-surface-3); box-shadow: inset 0 0 0 1px var(--db-accent); }
  .dir button { border: 0; background: none; color: var(--db-text); padding: 5px 4px 5px 12px; font-size: 0.8125rem; }
  .dir .x { padding: 5px 9px 5px 4px; color: var(--db-text-3); }
  .dir .x:hover { color: var(--db-text); }
  .about { margin: 0 0 10px; font-size: 0.8125rem; }
  .filter { width: 100%; margin-bottom: 10px; }
  .list { list-style: none; padding: 0; margin: 0 0 10px; display: grid; gap: 6px; }
  .card { display: flex; align-items: center; gap: 12px; padding: 10px 12px; border-radius: var(--db-radius); background: var(--db-surface-2); }
  .ic { flex: none; width: 40px; height: 40px; border-radius: 12px 12px 12px 4px; display: grid; place-items: center; overflow: hidden; background: var(--db-surface-3); font-weight: 700; color: var(--db-text-2); }
  .ic img { width: 100%; height: 100%; object-fit: cover; }
  .txt { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .ab { color: var(--db-text-2); font-size: 0.875rem; overflow-wrap: anywhere; }
  .meta { font-size: 0.75rem; display: flex; flex-wrap: wrap; gap: 4px; align-items: center; }
  .tag { padding: 1px 7px; border-radius: 999px; background: var(--db-surface-3); color: var(--db-text-2); }
  .small { font-size: 0.75rem; }
  .empty { margin: 0; color: var(--db-text-3); font-size: 0.875rem; }
</style>
