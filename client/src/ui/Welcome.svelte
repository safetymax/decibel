<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import Mascot from './Mascot.svelte'

  let label = $state('')
  let busy = $state(false)
  let mode = $state<'new' | 'import'>('new')
  let backupText = $state('')
  let pass = $state('')
  let err = $state('')

  async function create() {
    busy = true
    await app.createAccount(label.trim() || 'Me')
    busy = false
  }

  async function importFile(e: Event) {
    const f = (e.target as HTMLInputElement).files?.[0]
    if (f) backupText = await f.text()
  }

  async function restore() {
    busy = true; err = ''
    try {
      await app.vault.importBackup(backupText, pass)
      app.connectAll()
    } catch (e: any) { err = e.message }
    busy = false
  }
</script>

<div class="wrap">
  <div class="card">
    <!-- The moth perched on the card's edge, like on the website (UX review P8). -->
    <span class="perch" data-testid="welcome-moth"><Mascot pose="perched" size={64} /></span>
    <div class="brand">Decibel</div>
    {#if mode === 'new'}
      <h1>Create your account</h1>
      <p class="muted">Your account is a key stored on this device. There is no email, no phone number and no company in the middle. You can make as many accounts as you like and switch between them any time.</p>
      <label class="field"><span>What should we call this account?</span>
        <input class="input" bind:value={label} placeholder="e.g. Main, Gaming, Work" maxlength="40" onkeydown={(e) => e.key === 'Enter' && create()} />
        <small>Only you see this label. Each server gets its own display name later.</small>
      </label>
      <button class="btn primary big" onclick={create} disabled={busy}><Icon name="key" size={18} /> Create account</button>
      <button class="link" onclick={() => (mode = 'import')}>I have a backup file</button>
    {:else}
      <h1>Restore from backup</h1>
      <p class="muted">Pick the backup file you exported earlier and enter its passphrase.</p>
      <label class="field"><span>Backup file</span><input type="file" accept=".json,.decibel-backup" onchange={importFile} /></label>
      <label class="field"><span>Passphrase</span><input class="input" type="password" bind:value={pass} /></label>
      {#if err}<p class="error-text">{err}</p>{/if}
      <button class="btn primary big" onclick={restore} disabled={busy || !backupText || !pass}><Icon name="upload" size={18} /> {busy ? 'Decrypting…' : 'Restore'}</button>
      <button class="link" onclick={() => (mode = 'new')}>Create a new account instead</button>
    {/if}
  </div>
</div>

<style>
  .wrap { height: 100%; display: grid; place-items: center; padding: 16px; background: radial-gradient(1200px 600px at 20% 0%, #1b1d2a, var(--db-bg)); }
  .perch { position: absolute; top: -44px; right: 28px; pointer-events: none; }
  .card { position: relative; width: min(460px, 100%); background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); padding: 32px; box-shadow: var(--db-shadow); }
  .brand { font-weight: 700; letter-spacing: 0.18em; text-transform: uppercase; font-size: 0.75rem; color: var(--db-accent); margin-bottom: 18px; }
  h1 { margin: 0 0 8px; font-size: 1.5rem; }
  p { margin: 0 0 22px; }
  .big { width: 100%; justify-content: center; padding: 11px; }
  .link { display: block; margin: 14px auto 0; background: none; border: 0; color: var(--db-text-2); text-decoration: underline; font-size: 0.875rem; }
</style>
