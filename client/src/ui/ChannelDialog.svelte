<script lang="ts">
  import type { ServerState, Channel } from '../lib/state/server.svelte'
  import { app } from '../lib/state/app.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import LinkSection from './LinkSection.svelte'
  import { P } from '../lib/perm'

  /** Create or edit a channel right from the sidebar (people who can manage channels). */
  let { server, channel = null, parentId = null, kind: startKind = 'text', onclose }:
    { server: ServerState; channel?: Channel | null; parentId?: number | null; kind?: 'text' | 'voice' | 'category' | 'app' | 'forum'; onclose: () => void } = $props()
  const editing = !!channel
  let kind = $state<'text' | 'voice' | 'category' | 'app' | 'forum' | 'wiki'>(channel?.kind ?? startKind)
  // Apps the host installed on this server (folders in data/apps); app channels show one of them.
  let installed = $state<{ id: string; name: string; description: string }[]>([])
  let appId = $state(channel?.app ?? '')
  $effect(() => { server.conn.request<{ apps: typeof installed }>('apps.list').then((r) => { installed = r.apps; if (!appId && r.apps[0]) appId = r.apps[0].id }).catch(() => {}) })
  let name = $state(channel?.name ?? '')
  let topic = $state(channel?.topic ?? '')
  let parent = $state<number | null>(channel ? channel.parent_id : parentId)
  let slowmode = $state(channel?.slowmode_sec ?? 0)
  let userLimit = $state(channel?.user_limit ?? 0)
  let bitrate = $state(channel?.bitrate_kbps ?? 0)
  let stage = $state(!!channel?.stage)
  let err = $state('')
  let busy = $state(false)
  let cats = $derived(server.channels.filter((c) => c.kind === 'category').sort((a, b) => a.position - b.position))

  async function save() {
    err = ''
    busy = true
    const n = kind === 'text' || kind === 'app' || kind === 'forum' || kind === 'wiki' ? name.trim().toLowerCase().replace(/\s+/g, '-') : name.trim()
    const body: Record<string, unknown> = { name: n, parent_id: kind === 'category' ? null : parent }
    if (kind === 'text' || kind === 'forum') Object.assign(body, { topic, slowmode_sec: Number(slowmode) || 0 })
    if (kind === 'wiki') Object.assign(body, { topic })
    if (kind === 'app') Object.assign(body, { app: appId, topic })
    if (kind === 'voice') Object.assign(body, { user_limit: Number(userLimit) || 0, bitrate_kbps: Number(bitrate) || 0, stage })
    try {
      if (editing) await server.conn.request('channel.update', { id: channel!.id, ...body })
      else {
        const siblings = server.channels.filter((c) => (kind === 'category' ? c.kind === 'category' : c.parent_id === parent))
        const r = await server.conn.request<{ channel: Channel }>('channel.create', { kind, ...body, position: siblings.reduce((m, c) => Math.max(m, c.position + 1), 0) })
        if (kind === 'text' || kind === 'app' || kind === 'forum' || kind === 'wiki') app.activeChannel[server.hostPort] = r.channel.id
      }
      onclose()
    } catch (e: any) { err = e?.msg ?? 'That did not work.' }
    busy = false
  }
  async function del() {
    if (!confirm(`Delete ${channel!.name}? ${channel!.kind === 'text' ? 'Its messages are deleted too.' : ''}`)) return
    try { await server.conn.request('channel.delete', { id: channel!.id }); onclose() } catch (e: any) { err = e?.msg ?? 'That did not work.' }
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onclose()} />
<div class="scrim" role="presentation" onclick={onclose}></div>
<form class="dlg" role="dialog" aria-modal="true" aria-label={editing ? 'Edit channel' : 'Create channel'} onsubmit={(e) => { e.preventDefault(); save() }}>
  <h2>{editing ? `Edit ${channel!.kind === 'category' ? 'category' : 'channel'}` : kind === 'category' ? 'Create category' : 'Create channel'}</h2>
  {#if !editing && kind !== 'category'}
    <div class="kinds" role="radiogroup">
      <button type="button" role="radio" aria-checked={kind === 'text'} class:on={kind === 'text'} onclick={() => (kind = 'text')}><Icon name="hash" size={18} /><span><b>Text</b><small>Messages, files, links</small></span></button>
      <button type="button" role="radio" aria-checked={kind === 'voice'} class:on={kind === 'voice'} onclick={() => (kind = 'voice')}><Icon name="speaker" size={18} /><span><b>Voice</b><small>Talk together</small></span></button>
      <button type="button" role="radio" aria-checked={kind === 'forum'} class:on={kind === 'forum'} onclick={() => (kind = 'forum')}><Icon name="forum" size={18} /><span><b>Forum</b><small>Posts with their own replies</small></span></button>
      <button type="button" role="radio" aria-checked={kind === 'wiki'} class:on={kind === 'wiki'} onclick={() => (kind = 'wiki')}><Icon name="book" size={18} /><span><b>Wiki</b><small>Pages anyone can edit: guides, rules, plans</small></span></button>
      {#if installed.length}<button type="button" role="radio" aria-checked={kind === 'app'} class:on={kind === 'app'} onclick={() => (kind = 'app')}><Icon name="app" size={18} /><span><b>App</b><small>A page the host installed</small></span></button>{/if}
    </div>
  {/if}
  <label class="field"><span>Name</span><input class="input" bind:value={name} maxlength="64" placeholder={kind === 'voice' ? 'Lounge' : kind === 'category' ? 'Games' : 'new-channel'} /></label>
  {#if kind !== 'category'}
    <label class="field"><span>Category</span><select class="input" bind:value={parent}><option value={null}>No category</option>{#each cats as k (k.id)}<option value={k.id}>{k.name}</option>{/each}</select></label>
  {/if}
  {#if kind === 'text' || kind === 'forum'}
    <label class="field"><span>Topic</span><input class="input" bind:value={topic} maxlength="1024" placeholder="What this channel is about (optional)" /></label>
    <label class="field"><span>Slowmode (seconds between messages, 0 = off)</span><input class="input" type="number" min="0" max="21600" bind:value={slowmode} /></label>
    {#if editing && kind === 'text' && server.can(P.MANAGE_SERVER)}<LinkSection {server} channelId={channel!.id} />{/if}
  {:else if kind === 'app'}
    <label class="field"><span>App</span><select class="input" bind:value={appId}>{#each installed as a (a.id)}<option value={a.id}>{a.name}</option>{/each}</select>
      <small>{installed.find((a) => a.id === appId)?.description ?? ''} Apps run in a sealed frame: they can't reach the internet or your account, only what the server hands them.</small></label>
    <label class="field"><span>Topic</span><input class="input" bind:value={topic} maxlength="1024" placeholder="What this channel is about (optional)" /></label>
  {:else if kind === 'voice'}
    <div class="two">
      <label class="field"><span>People max (0 = no limit)</span><input class="input" type="number" min="0" max="99" bind:value={userLimit} /></label>
      <label class="field"><span>Quality kbps (0 = server default)</span><input class="input" type="number" min="0" max="510" bind:value={bitrate} /></label>
    </div>
    <label class="stagebox"><input type="checkbox" bind:checked={stage} /> <span><b>Stage</b><small class="faint">Only speakers are heard. Everyone else listens and can raise a hand. People who may mute members here start on stage and can invite others up.</small></span></label>
  {/if}
  {#if err}<p class="error-text">{err}</p>{/if}
  <div class="row">
    {#if editing}
      <button type="button" class="btn danger" onclick={del}><Icon name="trash" size={16} /> Delete</button>
      {#if channel!.kind !== 'category'}<button type="button" class="btn ghost" onclick={() => { onclose(); app.view = 'admin' }}>Permissions…</button>{/if}
    {/if}
    <span class="grow"></span>
    <button type="button" class="btn" onclick={onclose}>Cancel</button>
    <button class="btn primary" disabled={busy || !name.trim()}>{editing ? 'Save' : 'Create'}</button>
  </div>
</form>

<style>
  .small { font-size: 0.75rem; }
  .scrim { position: fixed; inset: 0; background: rgba(5, 3, 10, 0.5); z-index: 80; }
  .dlg { position: fixed; z-index: 81; left: 50%; top: 50%; transform: translate(-50%, -50%); width: min(460px, calc(100vw - 32px)); background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); padding: 20px 22px; box-shadow: var(--db-shadow); }
  h2 { margin: 0 0 14px; font: 600 1.25rem var(--db-font-display); }
  .kinds { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin-bottom: 14px; }
  .kinds button { display: flex; gap: 10px; align-items: center; text-align: left; padding: 10px 12px; border: 1px solid var(--db-border); border-radius: var(--db-radius); background: var(--db-bg); color: var(--db-text-2); }
  .kinds button.on { border-color: var(--db-accent); color: var(--db-text); background: var(--db-accent-soft); }
  .kinds span { display: flex; flex-direction: column; }
  .kinds small { font-size: 0.75rem; color: var(--db-text-3); }
  .two { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .row { display: flex; gap: 8px; align-items: center; margin-top: 6px; }
  .grow { flex: 1; }
  .stagebox { display: flex; gap: 8px; align-items: flex-start; margin: 4px 0 8px; cursor: pointer; }
  .stagebox span { display: flex; flex-direction: column; gap: 2px; }
  .stagebox small { font-size: 0.75rem; }
</style>
