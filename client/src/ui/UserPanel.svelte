<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import Avatar from './Avatar.svelte'
  import AccountSwitcher from './AccountSwitcher.svelte'
  import { voice } from '../lib/voice/voice.svelte'

  /** Without a server (Home) it shows the account itself instead of your profile on that server. */
  let { server }: { server?: ServerState } = $props()
  let switching = $state(false)
  let label = $derived(app.activeAccount?.label ?? '')
  // Status: online / away / do not disturb (others see it; do not disturb also stops pop-ups).
  const STATUSES: ['' | 'idle' | 'dnd', string, string][] = [
    ['', 'Online', 'Pop-ups as you set them'],
    ['idle', 'Away', 'Others see you are away'],
    ['dnd', 'Do not disturb', 'No pop-ups; others see it'],
  ]
  let stMenu = $state(false)
  let stLabel = $derived(STATUSES.find(([v]) => v === (app.settings.status ?? ''))?.[1] ?? 'Online')
</script>

<div class="panel">
  <button class="me" title="Switch account (Ctrl+Alt+A)" onclick={() => (switching = !switching)}>
    {#if server}<Avatar {server} token={server.token} size={34} />{:else}<span class="acc-ico">{label.slice(0, 1).toUpperCase()}</span>{/if}
    <span class="who">
      <span class="n">{server ? server.displayName(server.token) : label}</span>
      <span class="faint acc">{server ? label : 'Switch account'}</span>
    </span>
  </button>
  <div class="stwrap">
    <button class="stbtn {app.settings.status ?? ''}" title="Status: {stLabel}" aria-label="Status: {stLabel}" aria-expanded={stMenu} onclick={() => (stMenu = !stMenu)}><i></i></button>
    {#if stMenu}
      <div class="stmenu menu-pop" role="menu">
        {#each STATUSES as [v, l, d] (v)}
          <button role="menuitemradio" aria-checked={(app.settings.status ?? '') === v} onclick={() => { app.setStatus(v); stMenu = false }}><i class="sd {v}"></i><span><b>{l}</b><small class="faint">{d}</small></span></button>
        {/each}
      </div>
    {/if}
  </div>
  <button class="icon-btn" class:off={voice.muted} title={voice.muted ? 'Unmute' : 'Mute'} aria-pressed={voice.muted} onclick={() => voice.toggleMute()}><Icon name={voice.muted ? 'mic-off' : 'mic'} size={18} /></button>
  <button class="icon-btn" class:off={voice.deafened} title={voice.deafened ? 'Undeafen' : 'Deafen'} aria-pressed={voice.deafened} onclick={() => voice.toggleDeafen()}><Icon name={voice.deafened ? 'headphones-off' : 'headphones'} size={18} /></button>
  <button class="icon-btn" title="Settings" onclick={() => (app.view = 'settings')}><Icon name="settings" size={18} /></button>
  {#if switching}<AccountSwitcher onclose={() => (switching = false)} />{/if}
</div>

<svelte:window onkeydown={(e) => { if (e.ctrlKey && e.altKey && e.key.toLowerCase() === 'a') { e.preventDefault(); switching = !switching } }} />

<style>
  .panel { position: relative; display: flex; align-items: center; gap: 2px; padding: 8px; background: var(--db-rail); border-top: 1px solid var(--db-border); }
  .me { flex: 1; min-width: 0; display: flex; align-items: center; gap: 8px; border: 0; background: none; padding: 2px 4px 2px 2px; border-radius: var(--db-radius); text-align: left; color: inherit; }
  .me:hover { background: var(--db-hover); }
  .acc-ico { width: 34px; height: 34px; flex: none; display: grid; place-items: center; border-radius: var(--db-shape-avatar); background: var(--db-surface-3); font: 600 0.875rem var(--db-font-name); }
  .who { flex: 1; min-width: 0; line-height: 1.2; display: flex; flex-direction: column; }
  .n { font-weight: 600; font-size: 0.875rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .off { color: var(--db-danger); }
  .acc { font-size: 0.75rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .stwrap { position: relative; }
  .stbtn { width: 28px; height: 28px; display: grid; place-items: center; border: 0; background: none; border-radius: var(--db-radius-sm); }
  .stbtn:hover { background: var(--db-hover); }
  .stbtn i, .sd { width: 12px; height: 12px; border-radius: 50%; background: var(--db-ok); display: block; flex: none; }
  .stbtn.idle i, .sd.idle { background: transparent; box-shadow: inset 0 0 0 3px var(--db-warn); }
  .stbtn.dnd i, .sd.dnd { background: var(--db-danger) linear-gradient(var(--db-rail), var(--db-rail)) center / 60% 22% no-repeat; }
  .stmenu { background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius); box-shadow: var(--db-shadow); position: absolute; bottom: calc(100% + 8px); left: -120px; width: 240px; z-index: 30; padding: 4px; }
  .stmenu button { display: flex; align-items: center; gap: 10px; width: 100%; padding: 6px 8px; border: 0; background: none; color: inherit; text-align: left; border-radius: var(--db-radius-sm); }
  .stmenu button:hover, .stmenu button[aria-checked='true'] { background: var(--db-hover); }
  .stmenu span { display: flex; flex-direction: column; line-height: 1.25; }
  .stmenu small { font-size: 0.75rem; }
</style>
