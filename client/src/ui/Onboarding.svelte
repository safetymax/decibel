<script lang="ts">
  import { labelLines, soundsOfficial } from '../lib/serverlabel'
  import Explain from './Explain.svelte'
  import { app } from '../lib/state/app.svelte'
  import { hostPort, type Invite } from '../lib/net/invite'
  import { formatFingerprint } from '../lib/crypto/ident'
  import type { ServerState } from '../lib/state/server.svelte'
  import { joinStatus } from '../lib/state/join-status'
  import Icon from '../lib/icons/Icon.svelte'
  import { isTauri } from '../lib/vault/tauri-store'
  import { netBase } from '../lib/net/desktop'
  import { fpMismatchFromBody } from '../lib/net/external'

  let { invite }: { invite: Invite } = $props()
  let label = $state<any>(null)
  let loadErr = $state('')
  let password = $state('')
  let accept = $state(false)
  let accountId = $state(app.activeAccount?.id ?? 'new')
  let newLabel = $state('')
  let joining = $state<ServerState | null>(null)
  let insecure = $derived(/^(127\.0\.0\.1|localhost)$/.test(invite.host) && location.protocol === 'http:')
  let base = $derived(!insecure && isTauri() ? netBase(hostPort(invite), invite.fp) : `${insecure ? 'http' : 'https'}://${hostPort(invite)}`)

  $effect(() => {
    fetch(base + '/api/label').then(async (r) => {
      if (!r.ok) {
        const seen = fpMismatchFromBody(await r.text())
        if (seen) { loadErr = `This server now has a different identity (${seen}) than the invite says. Do not join unless the host confirms the change and sends a new invite.`; throw 'handled' }
        throw new Error('HTTP ' + r.status)
      }
      return r.json()
    }).then((l) => {
      label = l
      if (l.fingerprint !== invite.fp) loadErr = 'The server answered with a different fingerprint than the invite. Do not join unless the host confirms.'
    }).catch((e) => (e === 'handled' ? null : loadErr = isTauri() || insecure
      ? `Can't reach ${hostPort(invite)}. Check the address, that the server is running, and (for Tailscale servers) that you are on the tailnet.`
      : `Can't open ${hostPort(invite)} here. If it uses its own certificate (most home servers do), open the invite in the Decibel desktop app: browsers only accept servers with a certificate from a known authority. Otherwise check the address, that the server is running, and (for Tailscale servers) that you are on the tailnet.`))
  })

  let already = $derived(app.accounts.find((a) => a.id === accountId)?.servers.some((s) => s.hostPort === hostPort(invite)))
  let st = $derived(joining?.status)
  let jerr = $derived(joining?.error)
  let status = $derived(joinStatus(st, jerr ?? null, joining?.mismatch ?? null))

  async function join() {
    let id = accountId
    if (id === 'new') id = (await app.vault.create(newLabel.trim() || label?.name || 'New account')).id
    joining = app.join(invite, id, { password, accept_rules: accept })
  }
  $effect(() => { if (st === 'ready') joining = null })
  function close() { joining?.stop(); app.pendingInvite = null }

  let lines = $derived(label ? labelLines(label) : [])
  // Ordinary path: the server answered with the invite's key and nothing is off. Only then does the full
  // fingerprint fold into a native disclosure; any mismatch, error or claim keeps it in plain view.
  let keyOk = $derived(!!label && !loadErr && label.fingerprint === invite.fp)
  let fpFolded = $derived(keyOk && !invite.setup)
  let title = $derived(label?.name ?? hostPort(invite))
</script>

{#snippet fingerprint()}
  <p class="faint small">Compare this with what the host sees. If it matches, you are talking to the real server. Decibel remembers it and warns you if it ever changes.</p>
  <div class="fp-grid">{#each formatFingerprint(invite.fp).split('-') as g}<span>{g}</span>{/each}</div>
{/snippet}

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); close() } }} />

<div class="overlay">
  <div class="modal wide" role="dialog" aria-label="Join server">
    {#if !label && !loadErr}
      <div class="body pad muted">Contacting {hostPort(invite)}…</div>
    {:else}
      <header>
        <div class="kicker">{invite.setup ? 'Claim ownership of' : 'You are about to join'}</div>
        <h2 class="srvname">{#if label?.icon && /^[0-9a-f]{64}$/.test(label.icon)}<img class="sicon" src={`${base}/f/${label.icon}`} alt="" />{/if}<span class="tt">{invite.setup ? 'Claim' : 'Join'} {title}?</span></h2>
        {#if label?.description}<p class="muted desc">{label.description}</p>{/if}
        {#if keyOk}<p class="keyok"><Icon name="check" size={16} /> <span>Server key matches the invite. <span class="faint">That confirms you reached this server, not anything about the person who runs it.</span></span></p>{/if}
      </header>
      <div class="body">
        {#if loadErr}<div class="warnbox" role="alert"><Icon name="alert" /> <span>{loadErr}</span></div>{/if}
        {#if label?.name && !invite.setup && soundsOfficial(label.name)}<div class="warnbox" data-testid="official-warn"><Icon name="alert" /> <span>Decibel has no official servers and no support staff. This server is run by whoever hosts it, like every other. Never give anyone your backup file or its passphrase.</span></div>{/if}
        {#if invite.setup && label && !label.claimable}<div class="warnbox"><Icon name="alert" /> <span>This setup link was already used: the server has an owner. Ask the owner for an invite link instead.</span></div>{/if}
        {#if !fpFolded}
          <section>
            <h3>Server fingerprint <Explain topic="fingerprint" /></h3>
            {@render fingerprint()}
          </section>
        {/if}
        {#if label}
          {#if !invite.setup}
            <section class="trust">
              <div><h4>Channels{#if label.voice} and voice{/if}</h4><p>The host can read channel posts{#if label.voice} and can technically hear voice calls{/if}.</p></div>
              <div><h4>Direct and group messages</h4><p>End-to-end encrypted.{#if label.dm_mailboxes} The host can see mailbox timing and message counts.{/if}</p></div>
            </section>
          {/if}
          <section>
            <h3>About this server</h3>
            <ul class="label">{#each lines as l}<li class:warn={l.warn}><Icon name={l.icon} size={16} /> <span>{l.text}</span></li>{/each}</ul>
          </section>
          {#if fpFolded}
            <details class="fpd">
              <summary>Server fingerprint</summary>
              <div class="fpd-body"><Explain topic="fingerprint" /> {@render fingerprint()}</div>
            </details>
          {/if}
          {#if label.rules?.trim()}<section><h3>Rules</h3><div class="rules">{label.rules}</div></section>{/if}
          <section>
            <h3>Join as</h3>
            <label class="field"><span>Account</span>
              <select class="input" bind:value={accountId}>
                {#each app.accounts as a (a.id)}<option value={a.id}>{a.label}</option>{/each}
                <option value="new">New account just for this server</option>
              </select>
            </label>
            {#if accountId === 'new'}<label class="field"><span>New account label</span><input class="input" bind:value={newLabel} placeholder={label.name} /></label>{/if}
            <p class="faint small">{accountId === 'new' ? 'A new account is a fresh identity: this server can\'t link it to your other servers.' : 'You join as your main identity, so friends can recognise you across servers. To keep this server separate, pick "New account just for this server".'}</p>
            {#if label.join.password && !invite.setup}<label class="field"><span>Server password</span><input class="input" type="password" bind:value={password} /></label>{/if}
            {#if label.join.require_rules && label.rules?.trim() && !invite.setup}<label class="check"><input type="checkbox" bind:checked={accept} /> I have read and accept the rules.</label>{/if}
          </section>
          {#if already}<p class="warn small">This account is already a member here.</p>{/if}
          {#if st === 'joining' && !invite.setup}
            <div class="pow"><div class="muted small">Running the anti-spam check ({label.join.pow_bits}-bit proof of work)…</div><div class="bar"><i style:width="{Math.round((joining?.powProgress ?? 0) * 100)}%"></i></div></div>
          {:else if status.blocking}<div class="warnbox"><Icon name="shield-alert" /> <span>{status.text}</span></div>
          {:else if status.text}<p class:error-text={!!jerr} class:muted={!jerr} class="small">{status.text}</p>{/if}
        {/if}
      </div>
      <footer>
        <button class="btn ghost" onclick={close}>Cancel</button>
        {#if label}
          <button class="btn primary" onclick={join} disabled={!!joining && st !== 'error' || status.blocking || (label.join.require_rules && label.rules?.trim() && !accept && !invite.setup) || !!loadErr || (!!invite.setup && !label.claimable)}>
            <Icon name={invite.setup ? 'crown' : 'check'} size={18} /> {invite.setup ? 'Claim server' : 'Join server'}
          </button>
        {/if}
      </footer>
    {/if}
  </div>
</div>

<style>
  .wide { width: min(600px, 100%); }
  .pad { padding: 28px; }
  .small { font-size: 0.8125rem; }
  section { margin: 6px 0 18px; }
  h3 { font-size: 0.75rem; text-transform: uppercase; letter-spacing: 0.05em; color: var(--db-text-2); margin: 0 0 8px; }
  section p { margin: 0 0 10px; }
  .label { list-style: none; padding: 0; margin: 0; display: grid; gap: 6px; }
  .label li { display: flex; gap: 10px; align-items: flex-start; font-size: 0.875rem; color: var(--db-text-2); }
  .label li.warn { color: var(--db-warn); }
  .rules { white-space: pre-wrap; background: var(--db-bg); border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 10px 12px; max-height: 180px; overflow-y: auto; font-size: 0.875rem; }
  .warnbox { display: flex; gap: 10px; align-items: flex-start; background: var(--db-danger-soft); color: var(--db-danger); padding: 10px 12px; border-radius: var(--db-radius); margin-bottom: 14px; }
  .warn { color: var(--db-warn); }
  .bar { height: 6px; background: var(--db-bg); border-radius: 6px; overflow: hidden; margin-top: 6px; }
  .bar i { display: block; height: 100%; background: var(--db-accent); transition: width 200ms linear; }
  .srvname { display: flex; align-items: center; gap: 12px; margin: 2px 0 6px; font: 650 1.75rem/1.15 var(--db-font-display); letter-spacing: -0.02em; }
  .tt { min-width: 0; overflow-wrap: anywhere; }
  .sicon { width: 40px; height: 40px; flex: none; border-radius: var(--db-shape-server); object-fit: cover; }
  .kicker { font-size: 0.75rem; font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; color: var(--db-text-3); }
  .desc { margin: 0 0 8px; }
  .keyok { display: flex; gap: 8px; align-items: flex-start; margin: 4px 0 0; font-size: 0.875rem; color: var(--db-ok); }
  .keyok :global(svg) { flex: none; margin-top: 2px; }
  .keyok .faint { display: block; margin-top: 2px; }
  .trust { display: grid; gap: 10px; padding-bottom: 14px; border-bottom: 1px solid var(--db-border); }
  .trust h4 { margin: 0 0 2px; font-size: 0.9375rem; color: var(--db-text); }
  .trust p { margin: 0; font-size: 0.875rem; color: var(--db-text-2); line-height: 1.45; }
  .label li :global(svg) { flex: none; margin-top: 2px; }
  .fpd { margin: 0 0 18px; border-top: 1px solid var(--db-border); padding-top: 10px; }
  .fpd summary { cursor: pointer; font-weight: 600; font-size: 0.875rem; padding: 4px 0; min-height: 24px; }
  .fpd-body { padding-top: 8px; }
  .fpd-body p { margin: 4px 0 10px; }
</style>
