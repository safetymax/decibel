<script lang="ts">
  import { tick } from 'svelte'
  import { app } from '../lib/state/app.svelte'
  import { rank, type SwitchItem } from '../lib/switcher'
  import Icon from '../lib/icons/Icon.svelte'

  let { onclose }: { onclose: () => void } = $props()
  let q = $state('')
  let sel = $state(0)
  let input: HTMLInputElement | undefined = $state()
  tick().then(() => input?.focus())

  let items = $derived.by(() => {
    const out: SwitchItem[] = [{ id: 'home', label: 'Home', detail: 'Overview', kind: 'home', go: () => { app.view = 'home'; app.homeView = { kind: 'overview' } } }]
    for (const s of app.servers) {
      if (s.status !== 'ready') continue
      out.push({ id: 's:' + s.hostPort, label: s.server.name, detail: 'Server', kind: 'server', go: () => { app.activeHost = s.hostPort; app.view = 'chat' } })
      for (const c of s.channels) {
        if (c.kind === 'category') continue
        out.push({ id: `c:${s.hostPort}:${c.id}`, label: c.name, detail: s.server.name, kind: c.kind === 'voice' ? 'voice' : 'channel', unread: !!s.unread[c.id],
          go: () => app.openChannel(s, c.id) })
      }
    }
    for (const f of Object.values(app.dm?.friends ?? {})) {
      if (f.state !== 'friend') continue
      out.push({ id: 'f:' + f.account, label: f.name, detail: 'Direct message', kind: 'friend', unread: f.unread > 0,
        go: () => { app.view = 'home'; app.homeView = { kind: 'dm', friend: f.account } } })
    }
    return out
  })
  let shown = $derived(rank(q, items))
  $effect(() => { q; sel = 0 })
  function pick(it: SwitchItem | undefined) { if (!it) return; onclose(); it.go() }
  function key(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') { e.preventDefault(); sel = Math.min(sel + 1, shown.length - 1) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); sel = Math.max(sel - 1, 0) }
    else if (e.key === 'Enter') { e.preventDefault(); pick(shown[sel]) }
    else if (e.key === 'Escape') { e.preventDefault(); onclose() }
  }
  const icon = { channel: 'hash', voice: 'speaker', friend: 'user', server: 'list', home: 'sparkle' } as const
</script>

<div class="scrim" role="presentation" onclick={onclose}></div>
<div class="qs" role="dialog" aria-modal="true" aria-label="Quick switcher">
  <input class="input" bind:this={input} bind:value={q} onkeydown={key} placeholder="Jump to a channel, friend or server" aria-label="Search" />
  <ul role="listbox">
    {#each shown as it, i (it.id)}
      <li role="option" aria-selected={i === sel}>
        <button class:sel={i === sel} onmouseenter={() => (sel = i)} onclick={() => pick(it)}>
          <Icon name={icon[it.kind]} size={16} /><span class="l">{it.label}</span>{#if it.unread}<span class="dot" title="Unread"></span>{/if}<span class="d faint">{it.detail}</span>
        </button>
      </li>
    {:else}
      <li class="none faint">Nothing matches.</li>
    {/each}
  </ul>
  <div class="hint faint">↑ ↓ to choose · Enter to open · Esc to close · Ctrl+K anywhere</div>
</div>

<style>
  .scrim { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.45); z-index: 80; }
  .qs { position: fixed; top: 14vh; left: 50%; transform: translateX(-50%); width: min(560px, calc(100vw - 32px)); z-index: 81;
    background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); box-shadow: var(--db-shadow); padding: 12px; }
  .qs .input { width: 100%; font-size: 1rem; }
  ul { list-style: none; margin: 8px 0 0; padding: 0; max-height: 50vh; overflow-y: auto; }
  li button { width: 100%; display: flex; align-items: center; gap: 10px; border: 0; background: none; color: var(--db-text); padding: 8px 10px; border-radius: var(--db-radius-sm); text-align: left; }
  li button.sel { background: var(--db-surface-3); }
  .l { font-weight: 600; }
  .d { margin-left: auto; font-size: 0.75rem; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--db-highlight); }
  .none { padding: 10px; }
  .hint { font-size: 0.7188rem; margin-top: 8px; text-align: center; }
</style>
