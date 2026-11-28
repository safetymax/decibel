<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import { GROUPS, visibleSections } from '../lib/settings-sections'
  import SettingsSection from './settings/SettingsSection.svelte'

  const desktop = !!(globalThis as any).__TAURI__?.core
  let q = $state('')
  let shown = $derived(visibleSections(q, desktop))
  // Searching jumps to the first match, so Enter-less typing already shows something useful.
  $effect(() => { if (q && shown.length && !shown.some((s) => s.id === app.settingsTab)) app.settingsTab = shown[0].id })
</script>

<div class="settings">
  <nav aria-label="Settings sections">
    <div class="search"><Icon name="search" size={14} /><input placeholder="Search settings" aria-label="Search settings" bind:value={q} onkeydown={(e) => { if (e.key === 'Escape' && q) { e.stopPropagation(); q = '' } }} /></div>
    {#each GROUPS as g (g)}
      {@const items = shown.filter((s) => s.group === g)}
      {#if items.length}
        <div class="faint title">{g}</div>
        {#each items as s (s.id)}
          <button class:active={app.settingsTab === s.id} onclick={() => (app.settingsTab = s.id)}><Icon name={s.icon} size={15} /> {s.label}</button>
        {/each}
      {/if}
    {/each}
    {#if !shown.length}<p class="faint none">Nothing matches "{q}".</p>{/if}
    <button class="back" onclick={() => app.closeView()}><Icon name="x" size={16} /> Close <kbd>Esc</kbd></button>
  </nav>
  <section class="content">
    <SettingsSection id={app.settingsTab} go={(id) => { q = ''; app.settingsTab = id }} />
  </section>
</div>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && !e.defaultPrevented && !document.querySelector('.modal, [aria-modal="true"]')) app.closeView() }} />

<style>
  .settings { flex: 1; display: flex; min-width: 0; }
  nav { width: 230px; flex: none; background: var(--db-surface); padding: 16px 10px; display: flex; flex-direction: column; gap: 2px; overflow-y: auto; }
  .search { display: flex; align-items: center; gap: 6px; background: var(--db-surface-2); border-radius: var(--db-radius); padding: 0 8px; margin-bottom: 8px; color: var(--db-text-3); }
  .search input { flex: 1; min-width: 0; border: 0; background: none; padding: 7px 0; outline: none; }
  .search:focus-within { outline: 2px solid var(--db-accent); }
  .title { font-size: 0.75rem; text-transform: uppercase; letter-spacing: 0.05em; padding: 12px 10px 4px; }
  nav button { border: 0; background: none; text-align: left; padding: 6px 10px; border-radius: 6px; color: var(--db-text-2); display: flex; gap: 8px; align-items: center; }
  nav button:hover { background: var(--db-hover); color: var(--db-text); }
  nav button.active { background: var(--db-active); color: var(--db-text); }
  .none { padding: 8px 10px; font-size: 0.8125rem; }
  .back { margin-top: 18px; }
  .back kbd { margin-left: auto; font: 0.6875rem var(--db-font-mono); color: var(--db-text-3); }
  .content { flex: 1; overflow-y: auto; padding: 28px 36px 60px; max-width: 860px; }
</style>
