<script lang="ts">
  // Custom title bar (desktop app): keeps the theme edge to edge and leaves room for status.
  import { onMount } from 'svelte'
  import { app } from '../lib/state/app.svelte'
  import { voice } from '../lib/voice/voice.svelte'
  import Mark from '../lib/icons/Mark.svelte'
  import Icon from '../lib/icons/Icon.svelte'

  const W = () => (globalThis as any).__TAURI__?.window?.getCurrentWindow()
  let maximized = $state(false)
  onMount(() => {
    const w = W()
    if (!w) return
    const sync = async () => { maximized = await w.isMaximized().catch(() => false) }
    sync()
    let un: (() => void) | undefined
    w.onResized(sync).then((f: () => void) => (un = f))
    return () => un?.()
  })
  let ch = $derived(voice.server?.channels.find((c) => c.id === voice.channelId))
  function gotoVoice() { if (voice.server) { app.activeHost = voice.server.hostPort; app.view = 'chat' } }
</script>

<header class="tb" data-tauri-drag-region>
  <span class="brand" data-tauri-drag-region><Mark size={16} /> <span data-tauri-drag-region>Decibel</span></span>
  <div class="mid" data-tauri-drag-region>
    {#if voice.status !== 'idle'}
      <button class="pill" class:talk={voice.transmitting} class:muted={voice.muted || voice.deafened} onclick={gotoVoice} title="Go to your voice channel">
        <Icon name={voice.muted || voice.deafened ? 'mic-off' : 'mic'} size={13} />
        <span>{ch?.name ?? 'Voice'}</span><span class="faint">{voice.server?.server.name}</span>
      </button>
    {/if}
  </div>
  <div class="win">
    <button class="wb" title="Minimize" aria-label="Minimize" onclick={() => W()?.minimize()}>
      <svg width="12" height="12" viewBox="0 0 12 12"><path d="M2 6.5h8" stroke="currentColor" stroke-width="1.3" /></svg>
    </button>
    <button class="wb" title={maximized ? 'Restore' : 'Maximize'} aria-label={maximized ? 'Restore' : 'Maximize'} onclick={() => W()?.toggleMaximize()}>
      {#if maximized}
        <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.2"><rect x="2" y="4" width="6" height="6" rx="1" /><path d="M4 4V3a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1H8" /></svg>
      {:else}
        <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.2"><rect x="2" y="2" width="8" height="8" rx="1.2" /></svg>
      {/if}
    </button>
    <button class="wb close" title={app.settings.closeToTray !== false ? 'Close (keeps running in the tray)' : 'Close'} aria-label="Close" onclick={() => W()?.close()}>
      <svg width="12" height="12" viewBox="0 0 12 12"><path d="M2.5 2.5l7 7M9.5 2.5l-7 7" stroke="currentColor" stroke-width="1.3" /></svg>
    </button>
  </div>
</header>

<style>
  .tb { height: 32px; flex: none; display: flex; align-items: center; background: var(--db-rail); color: var(--db-text-2); user-select: none; -webkit-user-select: none; }
  .brand { display: flex; align-items: center; gap: 7px; padding: 0 12px; font: 600 0.8125rem var(--db-font-name); color: var(--db-text-2); }
  .mid { flex: 1; height: 100%; display: flex; align-items: center; justify-content: center; }
  .pill { display: flex; align-items: center; gap: 6px; height: 22px; padding: 0 10px; border: 0; border-radius: 11px; background: var(--db-surface-2); color: var(--db-ok); font-size: 0.75rem; max-width: 360px; }
  .pill span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .pill .faint { color: var(--db-text-3); }
  .pill.talk { box-shadow: inset 0 0 0 1.5px var(--db-ok); }
  .pill.muted { color: var(--db-danger); box-shadow: none; }
  .win { display: flex; height: 100%; }
  .wb { width: 46px; height: 100%; border: 0; background: none; color: var(--db-text-2); display: grid; place-items: center; }
  .wb:hover { background: var(--db-hover); color: var(--db-text); }
  .wb.close:hover { background: #c42b3c; color: #fff; }
</style>
