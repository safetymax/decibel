<script lang="ts">
  import Mark from '../../lib/icons/Mark.svelte'
  const core = (globalThis as any).__TAURI__?.core
  // Desktop app: the hang watchdog writes here when the window stops responding for a while.
  let hangLog = $state<string | null>(null)
  if (core) core.invoke('hang_log_path').then((p: string | null) => (hangLog = p)).catch(() => {})
</script>

<div class="about">
  <Mark size={40} />
  <div>
    <b>Decibel {__APP_VERSION__}</b>
    <p class="muted">{(globalThis as any).__TAURI__?.core ? 'Desktop app' : 'Web client, running on this device'}</p>
  </div>
</div>
<ul class="pillars">
  <li><b>No company in the middle.</b> Every server is run by its host. Decibel has no central service, so nothing breaks if we disappear.</li>
  <li><b>Nothing phones home.</b> No analytics, no tracking, no ads, no paid tiers.</li>
  <li><b>Your identity is yours.</b> Your keys stay on this device and your profile is signed by you.</li>
  <li><b>Private where it matters.</b> Direct messages are end-to-end encrypted; a changed server key is always shown to you.</li>
</ul>
{#if hangLog}
  <p class="hang muted" data-testid="hang-log">
    The app stopped responding at least once. Notes about it are in <code>{hangLog}</code>. Nothing was sent anywhere; attach the file to a bug report if you like.
  </p>
{/if}
<style>
  .hang { font-size: 0.8125rem; margin-top: 12px; }
  .hang code { user-select: all; word-break: break-all; }
  .about { display: flex; gap: 14px; align-items: center; margin: 4px 0 14px; }
  .about p { margin: 2px 0 0; }
  .pillars { padding-left: 18px; display: grid; gap: 6px; color: var(--db-text-2); font-size: 0.875rem; }
</style>
