<script lang="ts">
  import { onMount } from 'svelte'
  import { app } from '../../lib/state/app.svelte'
  import { voice } from '../../lib/voice/voice.svelte'
  import { clearDrafts, draftCount } from '../../lib/drafts'
  import Icon from '../../lib/icons/Icon.svelte'
  import SettingRow from './SettingRow.svelte'

  let used = $state(''), drafts = $state(draftCount()), copied = $state(false)
  const mb = (n: number) => (n / 1048576 < 1 ? '<1' : Math.round(n / 1048576)) + ' MB'
  onMount(async () => {
    const e = await navigator.storage?.estimate?.().catch(() => null)
    if (e?.usage != null) used = mb(e.usage)
  })

  /** Plain text for a bug report: no message content, no keys, no tokens. */
  function diagnostics() {
    return [
      `Decibel ${__APP_VERSION__} (${(globalThis as any).__TAURI__?.core ? 'desktop' : 'web'}) on ${navigator.userAgent}`,
      `accounts: ${app.accounts.length}, servers: ${app.servers.length}`,
      ...app.servers.map((s) => `  ${s.server?.name || '?'} [${s.hostPort}]: ${s.status}, voice ${s.voiceEnabled ? 'on' : 'off'}, dm mailboxes ${s.dmMailboxes ? 'on' : 'off'}`),
      `voice: ${voice.status}, mode ${voice.settings.inputMode}`,
      `dm: ${app.dm ? `${app.dm.routes.length} inbox routes, requests ${app.dm.allowRequests ? 'on' : 'off'}` : 'none'}`,
      ...(app.dm?.reachability() ?? []).map((r) => `  reach ${r.host}: ${r.state} (${r.why})`),
      ...(app.dm?.log ?? []).slice(-15).map((l) => '  dm log ' + l),
    ].join('\n')
  }
  async function copy() { await navigator.clipboard.writeText(diagnostics()); copied = true; setTimeout(() => (copied = false), 2000) }
</script>

<SettingRow title="Copy diagnostics" desc="Version, connection states and recent errors as text, to paste into a bug report. Contains server names and addresses, never messages or keys.">
  <button class="btn small" onclick={copy}><Icon name={copied ? 'check' : 'copy'} size={14} /> {copied ? 'Copied' : 'Copy'}</button>
</SettingRow>
<SettingRow title="Debug panel" desc="Live details about connections, voice and profiles. Shortcut: Ctrl+Shift+D.">
  <button class="btn small" onclick={() => (app.debugOpen = true)}><Icon name="bug" size={14} /> Open</button>
</SettingRow>
<SettingRow title="Unsent drafts" desc={drafts ? `${drafts} channel${drafts === 1 ? ' has' : 's have'} text you typed but didn't send. It's kept on this device only.` : 'No unsent text is stored.'}>
  <button class="btn small" disabled={!drafts} onclick={() => { clearDrafts(); drafts = 0 }}>Clear</button>
</SettingRow>
<SettingRow title="Storage on this device" desc={used ? `Decibel uses about ${used} here for accounts, cached messages, files and settings.` : 'Your browser does not report how much space Decibel uses.'} />
