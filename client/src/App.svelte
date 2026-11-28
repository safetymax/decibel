<script lang="ts">
  import { onMount } from 'svelte'
  import { app } from './lib/state/app.svelte'
  import Welcome from './ui/Welcome.svelte'
  import Shell from './ui/Shell.svelte'
  import Onboarding from './ui/Onboarding.svelte'
  import JoinDialog from './ui/JoinDialog.svelte'
  import FingerprintWarning from './ui/FingerprintWarning.svelte'
  import DebugPanel from './ui/DebugPanel.svelte'
  import UpdateBar from './ui/UpdateBar.svelte'
  import TitleBar from './ui/TitleBar.svelte'
  import WhatsNew from './ui/WhatsNew.svelte'
  import QuickSwitcher from './ui/QuickSwitcher.svelte'
  import { shortcut } from './lib/shortcuts'
  import { voice } from './lib/voice/voice.svelte'
  let switcher = $state(false)
  const desktop = typeof window !== 'undefined' && !!(window as any).__TAURI__?.core

  // Start-up normally takes a moment; after 5 s the boot screen says what it waits for.
  let slowBoot = $state(false)
  onMount(() => {
    const slow = setTimeout(() => (slowBoot = true), 5000)
    app.init().catch((e) => { app.bootError = String(e?.message ?? e); console.error('[boot]', e) }).finally(() => clearTimeout(slow))
    if (new URLSearchParams(location.search).has('dev')) app.debugOpen = true
    const onKey = (e: KeyboardEvent) => {
      // one table for every shortcut (lib/shortcuts.ts); 'Discord shortcuts' is a setting
      const a = shortcut(e, !!app.settings.discordKeys)
      if (!a) return
      if (a !== 'debug' && !app.accounts.length) return
      e.preventDefault()
      if (a === 'debug') app.debugOpen = !app.debugOpen
      else if (a === 'switcher') switcher = !switcher
      else if (a === 'settings') { if (app.view === 'settings') app.closeView(); else app.view = 'settings' }
      else if (a === 'shortcuts') app.openSettings('keys')
      else if (a === 'mute') { if (voice.status !== 'idle') voice.toggleMute() }
      else if (a === 'deafen') { if (voice.status !== 'idle') voice.toggleDeafen() }
      else app.stepChannel(a === 'prev' || a === 'prevUnread' ? -1 : 1, a === 'prevUnread' || a === 'nextUnread')
    }
    addEventListener('keydown', onKey)
    // Desktop: no webview menu (Reload / Inspect) on right-click, except where copy/paste helps.
    const onCtx = (e: MouseEvent) => {
      if (!desktop || e.defaultPrevented) return
      const t = e.target as HTMLElement | null
      if (t?.closest('input, textarea, [contenteditable="true"]')) return
      if (getSelection()?.toString()) return
      e.preventDefault()
    }
    addEventListener('contextmenu', onCtx)
    return () => { removeEventListener('keydown', onKey); removeEventListener('contextmenu', onCtx) }
  })

  let mismatched = $derived(app.servers.find((s) => s.status === 'fp_mismatch'))
</script>

<div class="frame">
{#if desktop}<TitleBar />{/if}
<div class="page">
{#if !app.ready}
  <div class="boot"><div>Decibel{#if slowBoot}<p class="why">Still starting: {app.bootStep}…</p>{/if}{#if app.bootError}<p class="why err">Start-up failed: {app.bootError}</p>{/if}</div></div>
{:else if app.accounts.length === 0}
  <Welcome />
{:else}
  <div class="root">
    <UpdateBar />
    <div class="body"><Shell /></div>
  </div>
{/if}

</div>
</div>

{#if app.ready && app.accounts.length > 0}
  {#if app.joinOpen}<JoinDialog />{/if}
  {#if app.pendingInvite}<Onboarding invite={app.pendingInvite} />{/if}
  {#if mismatched}<FingerprintWarning server={mismatched} />{/if}
  {#if app.whatsNew && !app.pendingInvite && !mismatched}<WhatsNew release={app.whatsNew} onclose={() => app.closeWhatsNew()} />{/if}
{/if}
{#if app.debugOpen}<DebugPanel />{/if}
{#if switcher}<QuickSwitcher onclose={() => (switcher = false)} />{/if}

<style>
  .frame { display: flex; flex-direction: column; height: 100%; }
  .page { flex: 1; min-height: 0; }
  .root { display: flex; flex-direction: column; height: 100%; }
  .body { flex: 1; min-height: 0; }
  .why { text-transform: none; letter-spacing: 0; margin-top: 10px; font-size: 0.8125rem; }
  .why.err { color: var(--db-danger); }
  .boot { height: 100%; display: grid; place-items: center; color: var(--db-text-3); letter-spacing: 0.2em; text-transform: uppercase; font-size: 0.8125rem; }
</style>
