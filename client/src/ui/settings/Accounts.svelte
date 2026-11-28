<script lang="ts">
  import Explain from '../Explain.svelte'
  import { app } from '../../lib/state/app.svelte'
  import Icon from '../../lib/icons/Icon.svelte'

  let pass = $state(''), pass2 = $state('')
  let msg = $state(''), err = $state('')
  let busy = $state(false)

  async function exportBackup() {
    err = ''; msg = ''
    if (pass !== pass2) { err = 'The passphrases do not match.'; return }
    busy = true
    try {
      const text = await app.vault.exportBackup(pass)
      const a = document.createElement('a')
      a.href = URL.createObjectURL(new Blob([text], { type: 'application/json' }))
      a.download = `decibel-backup-${new Date().toISOString().slice(0, 10)}.json`
      a.click()
      URL.revokeObjectURL(a.href)
      app.set('backedUp', Date.now())
      msg = 'Backup saved. Keep the file and the passphrase somewhere safe: together they restore all your accounts.'
      pass = pass2 = ''
    } catch (e: any) { err = e.message }
    busy = false
  }
  async function importBackup(e: Event) {
    const f = (e.target as HTMLInputElement).files?.[0]
    if (!f) return
    const p = prompt('Backup passphrase')
    if (!p) return
    try { await app.vault.importBackup(await f.text(), p); msg = 'Accounts restored.' } catch (x: any) { err = x.message }
  }
  async function remove(id: string, label: string) {
    if (!confirm(`Delete the account "${label}" from this device? Without a backup it is gone forever.`)) return
    await app.vault.remove(id)
    app.connectAll()
  }
</script>

{#if msg}<div class="toast ok">{msg}</div>{/if}
{#if err}<div class="toast bad">{err}</div>{/if}
<h3>Accounts <Explain topic="identity" /></h3>
<p class="muted small">Each account is a separate identity. Switch with the button next to your name or Ctrl+Alt+A.</p>
<ul class="items">
  {#each app.accounts as a (a.id)}
    <li>
      <span class="badge">{a.label.slice(0, 1).toUpperCase()}</span>
      <span class="lbl"><b>{a.label}</b> <small class="faint">{a.servers.length} server{a.servers.length === 1 ? '' : 's'} · created {new Date(a.created).toLocaleDateString()}</small></span>
      {#if a.id === app.activeAccount?.id}<span class="tag">Active</span>{:else}<button class="btn small" onclick={() => app.switchAccount(a.id)}>Switch</button>{/if}
      <button class="btn small" onclick={() => { const n = prompt('New label', a.label); if (n) app.vault.rename(a.id, n) }}>Rename</button>
      <button class="btn small danger" onclick={() => remove(a.id, a.label)}>Delete</button>
    </li>
  {/each}
</ul>
<button class="btn" onclick={() => { const n = prompt('Label for the new account'); if (n) app.createAccount(n) }}><Icon name="plus" size={16} /> New account</button>

<h3>Devices</h3>
<p class="muted small">Where this account ({app.activeAccount?.label}) is used. To use it on another computer, export a backup here and restore it there: friends, groups and direct messages come over by themselves.</p>
{#if app.dm?.removed}<p class="error-text">This device was removed from the account on another device, so direct messages stop here.</p>{/if}
<ul class="items" data-testid="devices">
  {#each app.dm?.devices() ?? [] as d (d.id)}
    <li>
      <span class="badge"><Icon name={/app/.test(d.name ?? '') ? 'screen' : 'link'} size={16} /></span>
      <span class="lbl"><b>{d.name || 'Device'}</b> <small class="faint">{d.me ? 'this device' : d.at ? 'last seen ' + new Date(d.at).toLocaleDateString() : ''}</small></span>
      {#if d.me}<button class="btn small" onclick={() => { const n = prompt('Name for this device', d.name); if (n) app.dm?.renameDevice(n) }}>Rename</button>
      {:else}<button class="btn small danger" onclick={() => { if (confirm(`Remove "${d.name}"? It stops getting messages. Use this for a lost or old device.`)) app.dm?.removeDevice(d.id) }}>Remove</button>{/if}
    </li>
  {:else}<li class="faint">Set up as soon as a server with DM mailboxes is connected.</li>{/each}
</ul>

<h3>Backup</h3>
<p class="muted small">If this device breaks, a backup is the only way to get your accounts back. The file is encrypted with your passphrase; without it nobody (not even you) can open it.</p>
<p class="muted small" data-testid="backup-phish"><b>Never give the file or the passphrase to anyone.</b> Together they are your accounts. Decibel has no support team that would ask for them.</p>
<div class="row"><input class="input" type="password" placeholder="Passphrase (8+ characters)" bind:value={pass} /><input class="input" type="password" placeholder="Repeat passphrase" bind:value={pass2} />
  <button class="btn primary" disabled={busy || pass.length < 8} onclick={exportBackup}><Icon name="download" size={16} /> {busy ? 'Encrypting…' : 'Export backup'}</button></div>
<label class="btn"><Icon name="upload" size={16} /> Restore from backup<input type="file" hidden accept=".json" onchange={importBackup} /></label>

<style>
  h3 { margin: 24px 0 6px; }
  h3:first-of-type { margin-top: 4px; }
  .small { font-size: 0.8125rem; }
  .items { list-style: none; padding: 0; margin: 14px 0; display: grid; gap: 4px; }
  .items li { display: flex; gap: 10px; align-items: center; padding: 8px 10px; background: var(--db-surface); border-radius: var(--db-radius); }
  .badge { width: 32px; height: 32px; border-radius: var(--db-shape-avatar); display: grid; place-items: center; background: var(--db-surface-3); font: 700 0.875rem var(--db-font-name); }
  .lbl { flex: 1; }
  .row, .profiles { display: flex; gap: 8px; flex-wrap: wrap; margin: 8px 0 12px; }
  .row .input { width: 220px; }
  .toast { padding: 8px 12px; border-radius: var(--db-radius); margin-bottom: 12px; font-size: 0.875rem; }
  .toast.ok { background: rgba(82, 208, 140, 0.14); color: var(--db-ok); }
  .toast.bad { background: var(--db-danger-soft); color: var(--db-danger); }
</style>
