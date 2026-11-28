<script lang="ts">
  import Explain from './Explain.svelte'
  // Server settings > Webhooks: secret URLs that let tools post into a channel. Same format as
  // Discord's webhooks, so GitHub, Grafana, game-server plugins etc. work by swapping the URL.
  import { onMount } from 'svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import Icon from '../lib/icons/Icon.svelte'

  let { server }: { server: ServerState } = $props()
  interface Hook { id: string; channel_id: number; name: string; created_at: number; last_used: number }
  let hooks = $state<Hook[]>([])
  let name = $state(''), channel = $state<number | null>(null)
  let fresh = $state<{ id: string; url: string } | null>(null)
  let copied = $state(false), err = $state('')
  let texts = $derived(server.channels.filter((c) => c.kind === 'text'))
  const chName = (id: number) => server.channels.find((c) => c.id === id)?.name ?? '?'

  async function load() {
    try { hooks = (await server.conn.request<{ webhooks: Hook[] }>('webhook.list', {})).webhooks } catch (e: any) { err = e?.msg ?? String(e) }
  }
  onMount(() => { channel = texts[0]?.id ?? null; load() })
  async function create() {
    err = ''
    try {
      const r = await server.conn.request<{ id: string; path: string }>('webhook.create', { channel_id: channel, name: name.trim() })
      fresh = { id: r.id, url: `${server.conn['o'].insecure ? 'http' : 'https'}://${server.hostPort}${r.path}` }
      name = ''; copied = false
      load()
    } catch (e: any) { err = e?.msg ?? String(e) }
  }
  async function rename(h: Hook) {
    const n = prompt('Name shown on its messages', h.name)
    if (n?.trim()) { await server.conn.request('webhook.update', { id: h.id, name: n.trim() }).catch((e) => (err = e?.msg)); load() }
  }
  async function remove(h: Hook) {
    if (!confirm(`Delete the webhook "${h.name}"? Tools using its URL can't post any more. Its messages stay.`)) return
    await server.conn.request('webhook.delete', { id: h.id }).catch((e) => (err = e?.msg))
    if (fresh?.id === h.id) fresh = null
    load()
  }
  async function copy() { await navigator.clipboard.writeText(fresh!.url); copied = true }
</script>

<h2>Webhooks <Explain topic="webhooks" /></h2>
<p class="muted small">A webhook is a secret address that lets a tool post into one channel: build results, server alerts, game events. It uses the same format as Discord's webhooks, so most tools only need the new address. Whoever has the address can post, so keep it private.</p>

<div class="new">
  <label class="field"><span>Name on its messages</span><input class="input" placeholder="e.g. GitHub" maxlength="80" bind:value={name} /></label>
  <label class="field"><span>Channel</span><select class="input" bind:value={channel}>{#each texts as c (c.id)}<option value={c.id}>#{c.name}</option>{/each}</select></label>
  <button class="btn primary" disabled={!name.trim() || channel == null} onclick={create}><Icon name="plus" size={16} /> Create webhook</button>
</div>
{#if err}<p class="error-text">{err}</p>{/if}

{#if fresh}
  <div class="fresh">
    <b>Copy the address now.</b> It is shown only once; the server keeps just a fingerprint of it.
    <div class="urlrow"><input class="input mono" readonly value={fresh.url} onfocus={(e) => (e.target as HTMLInputElement).select()} />
      <button class="btn" onclick={copy}><Icon name={copied ? 'check' : 'copy'} size={14} /> {copied ? 'Copied' : 'Copy'}</button></div>
    <div class="faint small gh">For a <b>GitHub</b> repository, use the same address with <code>/github</code> at the end (Settings > Webhooks > Add webhook in the repository; any content type). Pushes, releases, issues, pull requests, stars and forks show up as short messages.</div>
    <div class="urlrow"><input class="input mono" readonly value={fresh.url + '/github'} aria-label="GitHub webhook address" onfocus={(e) => (e.target as HTMLInputElement).select()} />
      <button class="btn" onclick={() => navigator.clipboard.writeText(fresh!.url + '/github')}><Icon name="copy" size={14} /> Copy</button></div>
    <small class="faint">Tools must be able to reach this server at {server.hostPort}. Servers without a public certificate (self-signed) only work with tools that allow that.</small>
  </div>
{/if}

<ul class="items">
  {#each hooks as h (h.id)}
    <li><Icon name="link" size={16} /><b>{h.name}</b><span class="faint small">#{chName(h.channel_id)} · {h.last_used ? 'last used ' + new Date(h.last_used).toLocaleString() : 'never used'}</span><span class="grow"></span>
      <button class="btn small" onclick={() => rename(h)}>Rename</button>
      <button class="btn small danger" onclick={() => remove(h)}>Delete</button></li>
  {:else}<li class="faint">No webhooks yet.</li>{/each}
</ul>

<style>
  .small { font-size: 0.8125rem; }
  .new { display: flex; gap: 10px; align-items: flex-end; flex-wrap: wrap; margin: 12px 0; }
  .new .field { margin: 0; }
  .fresh { background: var(--db-accent-soft); border-radius: var(--db-radius); padding: 12px; display: grid; gap: 8px; margin: 10px 0; }
  .urlrow { display: flex; gap: 8px; }
  .gh { margin: 8px 0 4px; font-size: 0.8125rem; }
  .urlrow input { flex: 1; min-width: 0; }
  .items { list-style: none; padding: 0; margin: 14px 0; display: grid; gap: 4px; }
  .items li { display: flex; gap: 10px; align-items: center; padding: 8px 10px; background: var(--db-surface); border-radius: var(--db-radius); }
  .grow { flex: 1; }
</style>
