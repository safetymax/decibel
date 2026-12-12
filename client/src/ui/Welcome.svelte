<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import { hostPort } from '../lib/net/invite'
  import Icon from '../lib/icons/Icon.svelte'
  import PosterLockup from './PosterLockup.svelte'

  let label = $state('')
  let busy = $state(false)
  let mode = $state<'new' | 'import'>('new')
  let backupText = $state('')
  let pass = $state('')
  let err = $state('')
  // An incoming invite stays in view through account creation; the server details come right after.
  let invite = $derived(app.pendingInvite)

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
  <section class="poster" aria-label="Decibel">
    <PosterLockup testid="welcome-moth" />
    <div class="p-copy">
      <p class="p-kicker">Self-hosted voice and chat</p>
      <p class="p-line">Your server. Your sound.</p>
      <p class="p-lead">One friend runs the server. Everyone else joins with an invite. Talk, chat and share your screen on Decibel.</p>
    </div>
  </section>

  <div class="side">
    <div class="card">
      {#if invite}
        <p class="inv" data-testid="welcome-invite"><Icon name="link" size={16} /> <span>{invite.setup ? 'You opened a setup link for' : 'You have an invite to'} <b>{hostPort(invite)}</b>. Create or restore an account first. Next you see the server’s key, what the host can read and its rules, before anything is joined.</span></p>
      {/if}
      {#if mode === 'new'}
        <h1>Create your account</h1>
        <p class="muted">Your account is a key stored on this device. There is no email, no phone number and no company in the middle. You can make as many accounts as you like and switch between them any time.</p>
        <label class="field"><span>What should we call this account?</span>
          <input class="input" bind:value={label} placeholder="e.g. Main, Gaming, Work" maxlength="40" onkeydown={(e) => e.key === 'Enter' && create()} />
          <small>Only you see this label. Each server gets its own public display name later.</small>
        </label>
        <button class="btn primary big" onclick={create} disabled={busy}><Icon name="key" size={18} /> Create account</button>
        <div class="alt">
          <span class="faint">Used Decibel before?</span>
          <button class="btn ghost restore" onclick={() => (mode = 'import')}><Icon name="upload" size={16} /> I have a backup file</button>
        </div>
        <p class="faint small">Back up the account after you create it. Without a backup file it can’t be recovered if this device breaks.</p>
      {:else}
        <h1>Restore from backup</h1>
        <p class="muted">Pick the backup file you exported earlier and enter its passphrase.</p>
        <label class="field"><span>Backup file</span><input type="file" accept=".json,.decibel-backup" onchange={importFile} /></label>
        <label class="field"><span>Passphrase</span><input class="input" type="password" bind:value={pass} onkeydown={(e) => e.key === 'Enter' && backupText && pass && !busy && restore()} /></label>
        {#if err}<p class="error-text" role="alert">{err}</p>{/if}
        <button class="btn primary big" onclick={restore} disabled={busy || !backupText || !pass}><Icon name="upload" size={18} /> {busy ? 'Decrypting…' : 'Restore'}</button>
        <div class="alt"><button class="btn ghost restore" onclick={() => (mode = 'new')}>Create a new account instead</button></div>
      {/if}
    </div>
  </div>
</div>

<style>
  .wrap { height: 100%; overflow-y: auto; display: grid; grid-template-columns: minmax(0, 1.15fr) minmax(340px, 1fr); background: var(--db-bg); }
  /* Full Poster: one flat coral field, plum ink, the oversized italic name and the waving Rosie. */
  .poster {
    --pc: var(--db-poster, #ff8069); --pi: var(--db-poster-ink, #29162a);
    background: var(--pc); color: var(--pi); padding: clamp(20px, 5.5%, 64px);
    display: flex; flex-direction: column; justify-content: center; gap: 12px; min-width: 0;
  }
  .p-copy { max-width: 44ch; display: grid; gap: 10px; }
  .p-kicker { margin: 0; font-size: 0.8125rem; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; }
  .p-line { margin: 0; font: 650 clamp(1.5rem, 2.6vw, 2.25rem)/1.15 var(--db-font-display); letter-spacing: -0.02em; }
  .p-lead { margin: 0; font-size: 1.0625rem; line-height: 1.45; }
  .side { display: grid; place-items: center; padding: 24px; min-width: 0; }
  .card { width: min(440px, 100%); background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); padding: 28px; }
  h1 { margin: 0 0 8px; font: 650 1.75rem/1.2 var(--db-font-display); letter-spacing: -0.02em; }
  .card > p { margin: 0 0 20px; line-height: 1.45; }
  .big { width: 100%; justify-content: center; padding: 11px; min-height: 44px; font-weight: 700; }
  .alt { display: flex; align-items: center; justify-content: center; gap: 8px; flex-wrap: wrap; margin: 14px 0 0; font-size: 0.875rem; }
  .restore { border: 1px solid var(--db-border); }
  .small { font-size: 0.8125rem; }
  .card > p.small { margin: 16px 0 0; text-align: center; }
  .inv { display: flex; gap: 10px; align-items: flex-start; padding: 10px 12px; border-radius: var(--db-radius); background: var(--db-surface-2); color: var(--db-text-2); font-size: 0.875rem; }
  .inv b { color: var(--db-text); overflow-wrap: anywhere; }
  .inv :global(svg) { flex: none; margin-top: 2px; color: var(--db-info); }
  @media (max-width: 820px) {
    .wrap { grid-template-columns: 1fr; align-content: start; }
    .poster { padding: 20px 20px 24px; }
    .p-lead { display: none; }
    .side { padding: 20px 16px 32px; }
  }
</style>
