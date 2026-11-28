<script lang="ts">
  import { isTauri } from '../lib/vault/tauri-store'
  let updMsg = $state('')
  import { app } from '../lib/state/app.svelte'
  import { validateDEF } from '../lib/def/validate'
  import Icon from '../lib/icons/Icon.svelte'
  import { voice } from '../lib/voice/voice.svelte'
  let srvStats = $state('')
  async function relayStats() {
    try { srvStats = JSON.stringify((await voice.server!.conn.request<any>('voice.stats', {})).peers, null, 1) } catch (e: any) { srvStats = e?.msg ?? String(e) }
  }
  import { screen } from '../lib/voice/screen.svelte'
  let shStats = $state('')
  async function shareStats() {
    try { shStats = JSON.stringify((await voice.server!.conn.request<any>('voice.screen.stats', {})).shares, null, 1) } catch (e: any) { shStats = e?.msg ?? String(e) }
  }
  let defText = $state('')
  let defResult = $derived.by(() => { if (!defText.trim()) return ''; try { const r = validateDEF(JSON.parse(defText)); return r.ok ? 'valid' : `${r.error}: ${r.msg}` } catch (e: any) { return 'JSON: ' + e.message } })
  let tick = $state(0)
  $effect(() => { const t = setInterval(() => tick++, 1000); return () => clearInterval(t) })
</script>

<aside class="dbg" aria-label="Debug panel">
  <header><b>Debug</b><span class="faint">Ctrl+Shift+D</span><button class="icon-btn" onclick={() => (app.debugOpen = false)} title="Close"><Icon name="x" size={16} /></button></header>
  {#if isTauri()}
    <div class="row upd-row"><button class="btn small" onclick={async () => (updMsg = 'Checking…', updMsg = await app.checkUpdate())}>Check for updates now</button><span class="faint">{updMsg}</span></div>
  {/if}
  {#key tick}
    {#each app.servers as s (s.hostPort)}
      <section>
        <div><b>{s.server.name || s.hostPort}</b> <span class="tag">{s.status}</span></div>
        <div class="mono small">host {s.hostPort}<br />fp {s.fp}<br />me {s.token.slice(0, 24)}…<br />session {s.conn.sessionToken ? 'yes' : 'no'} · members {Object.keys(s.members).length} · online {s.online.length}</div>
        {#if s.error}<div class="error-text small">{s.error.code}: {s.error.msg}</div>{/if}
        <div class="row"><button class="btn small" onclick={() => s.conn.simulateKeyChange()}>Simulate key change</button><button class="btn small" onclick={() => { s.stop(); s.start() }}>Reconnect</button></div>
        <details><summary class="small">Last frames</summary><pre class="mono">{s.conn.recent.slice(-30).join('\n')}</pre></details>
      </section>
    {/each}
  {/key}
  {#key tick}
    <section>
      <b>Voice</b>
      <pre class="mono">{JSON.stringify(voice.debug(), null, 1)}</pre>
      <label class="small"><input type="checkbox" bind:checked={voice.settings.testTone} onchange={() => voice.save()} /> Send a test tone instead of the microphone</label>
      {#if voice.server}<div class="row"><button class="btn small" onclick={relayStats}>Relay stats (admins)</button></div>{/if}
      {#if srvStats}<pre class="mono">{srvStats}</pre>{/if}
      <details><summary class="small">Voice log</summary><pre class="mono">{voice.log.slice(-30).join('\n')}</pre></details>
    </section>
    <section>
      <b>Screen share</b>
      <pre class="mono">{JSON.stringify(screen.debug(), null, 1)}</pre>
      {#if voice.server}<div class="row"><button class="btn small" onclick={shareStats}>Relay share stats (admins)</button></div>{/if}
      {#if shStats}<pre class="mono">{shStats}</pre>{/if}
    </section>
  {/key}
  <section>
    <b>Effect validator</b>
    <textarea class="input mono" rows="5" placeholder="Paste DEF JSON" bind:value={defText}></textarea>
    {#if defResult}<div class="small" class:error-text={defResult !== 'valid'}>{defResult}</div>{/if}
  </section>
</aside>

<style>
  .dbg { position: fixed; right: 12px; bottom: 12px; z-index: 200; width: 380px; max-height: 70vh; overflow-y: auto; background: #090a0d; border: 1px solid var(--db-border); border-radius: var(--db-radius); box-shadow: var(--db-shadow); font-size: 0.8125rem; }
  header { display: flex; gap: 8px; align-items: center; padding: 6px 6px 6px 12px; border-bottom: 1px solid var(--db-border); position: sticky; top: 0; background: #090a0d; }
  header .faint { flex: 1; font-size: 0.75rem; }
  section { padding: 10px 12px; border-bottom: 1px solid var(--db-border); display: grid; gap: 6px; }
  .small { font-size: 0.75rem; }
  .row { display: flex; gap: 6px; }
  pre { margin: 4px 0 0; font-size: 0.6875rem; white-space: pre-wrap; max-height: 200px; overflow-y: auto; }
</style>
