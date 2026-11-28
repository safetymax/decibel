<script lang="ts">
  import { prepareClip, soundPlayer } from '../lib/soundboard'
  import Explain from './Explain.svelte'
  import { reachLabel, type ReachReport } from '../lib/reach'
  import { openAdminPanel } from '../lib/openadmin'
  import { formatFingerprint } from '../lib/crypto/ident'
  import { app } from '../lib/state/app.svelte'
  import type { ServerState, Role, Channel } from '../lib/state/server.svelte'
  import { P, PERM_LABELS } from '../lib/perm'
  import Icon from '../lib/icons/Icon.svelte'
  import { clone, dirtySections } from '../lib/dirty'
  import { channelTree } from '../lib/channels'
  import { ChannelDrag } from '../lib/drag.svelte'
  import WebhooksAdmin from './WebhooksAdmin.svelte'
  import ServerIcon from './ServerIcon.svelte'
  import ImageCrop from './ImageCrop.svelte'
  import { untrack } from 'svelte'
  import ImportedAdmin from './ImportedAdmin.svelte'
  import WelcomeAdmin from './WelcomeAdmin.svelte'
  import ReportsAdmin from './ReportsAdmin.svelte'

  let { server }: { server: ServerState } = $props()
  type Tab = 'overview' | 'safety' | 'limits' | 'channels' | 'roles' | 'invites' | 'webhooks' | 'emoji' | 'sounds' | 'bans' | 'audit' | 'imported' | 'reports' | 'welcome'
  const tabs: [Tab, string, bigint][] = [
    ['overview', 'Overview', P.MANAGE_SERVER], ['safety', 'Join & safety', P.MANAGE_SERVER], ['limits', 'Limits & storage', P.MANAGE_SERVER],
    ['channels', 'Channels', P.MANAGE_CHANNELS], ['roles', 'Roles', P.MANAGE_ROLES], ['invites', 'Invites', P.MANAGE_SERVER], ['welcome', 'Welcome', P.MANAGE_SERVER], ['webhooks', 'Webhooks', P.MANAGE_CHANNELS],
    ['emoji', 'Emoji', P.MANAGE_SERVER], ['sounds', 'Sounds', P.MANAGE_SERVER], ['reports', 'Reports', P.MANAGE_MESSAGES], ['bans', 'Bans', P.BAN], ['audit', 'Audit log', P.VIEW_AUDIT], ['imported', 'From Discord', P.MANAGE_SERVER],
  ]
  // 'From Discord' only shows on servers that have moved messages.
  let importedWriters = $state(0)
  if (server.can(P.MANAGE_SERVER)) server.conn.request<{ writers: unknown[] }>('imported.writers').then((r) => (importedWriters = r.writers.length)).catch(() => {})
  let visible = $derived(tabs.filter(([t, , b]) => server.can(b) && (t !== 'imported' || importedWriters > 0)))
  let tab = $state<Tab>('overview')
  $effect(() => { if (!visible.some(([t]) => t === tab) && visible[0]) tab = visible[0][0] })

  let cfg = $state<any>(null)
  let hasPassword = $state(false)
  let newPassword = $state('')
  let msg = $state(''); let err = $state('')
  let invites = $state<any[]>([]); let bans = $state<any[]>([]); let audit = $state<any[]>([])
  let reach = $state<ReachReport | null>(null)
  let reachBusy = $state(false)
  /** Hosting lives in the browser admin panel (UX review H5/P5); owners open it from here. */
  let adminNote = $state('')
  async function openPanel() { adminNote = await openAdminPanel(server) }
  async function checkReach() {
    reachBusy = true
    reach = await server.conn.request('server.reach').catch(() => null)
    reachBusy = false
  }
  // Server icon: pick -> fit (square, like avatars) -> upload -> part of the unsaved Overview changes.
  let iconFile = $state<File | null>(null)
  let iconBusy = $state(false)
  function pickIcon(e: Event) {
    const f = (e.target as HTMLInputElement).files?.[0]
    ;(e.target as HTMLInputElement).value = ''
    if (f) iconFile = f
  }
  async function iconCropped(b: Blob) {
    iconFile = null; iconBusy = true; err = ''
    try { const up = await server.upload(b, 'icon', 'icon'); cfg.server.icon = up.hash } catch (x: any) { err = 'Icon: ' + (x?.msg ?? x?.message ?? x) }
    iconBusy = false
  }
  let roleEdit = $state<Role | null>(null)
  let chanEdit = $state<Channel | null>(null)
  let overrideCh = $state<number | null>(null)

  async function call(t: string, d: any = {}, ok = 'Saved') {
    err = ''; msg = ''
    try { const r = await server.conn.request(t, d); msg = ok; setTimeout(() => (msg = ''), 2000); return r } catch (e: any) { err = e.msg ?? e.code }
  }
  async function load() {
    if (server.can(P.MANAGE_SERVER)) {
      // Once per opening (and the "Check again" button), not on every tab switch.
      if (!reach && !reachBusy) checkReach()
      // Never overwrite edits the host hasn't saved (switching tabs used to wipe them).
      if (!dirty.length) {
        const r = await server.conn.request('server.config.get').catch(() => null)
        if (r) { cfg = r.config; saved = clone(r.config); hasPassword = r.has_password }
      }
      invites = (await server.conn.request('invite.list').catch(() => ({ invites: [] }))).invites
    }
    if (server.can(P.BAN)) bans = (await server.conn.request('bans.list').catch(() => ({ bans: [] }))).bans ?? []
    if (server.can(P.VIEW_AUDIT)) audit = (await server.conn.request('audit.list').catch(() => ({ entries: [] }))).entries
  }
  // untrack: load() reads cfg/dirty/permissions and then rewrites cfg; tracking them made the panel reload
  // itself several times on open (reachability rechecking, invite list refreshing; Max 2026-11-25).
  $effect(() => { tab; untrack(load) })

  let adminTree = $derived(channelTree(server.channels))
  const drag = new ChannelDrag(() => server)
  let saved = $state<any>(null)
  // AutoMod words are edited as text (one per line) and turned into the list on save.
  let amWords = $state('')
  let amLoaded = false
  $effect(() => { if (cfg?.automod && !amLoaded) { amLoaded = true; amWords = (cfg.automod.words ?? []).join('\n') } })
  let dirty = $derived(dirtySections(cfg, saved))
  const sectionNames: Record<string, string> = { server: 'Overview', join: 'Join & safety', label: 'Transparency', limits: 'Limits',
    retention: 'Message history', chat: 'Chat features', automod: 'AutoMod', voice: 'Voice', dm: 'DM mailboxes', profiles: 'Profiles' }
  /** Something unsaved anywhere in the panel (config sections or an open role/channel editor). */
  function hasUnsaved() { return dirty.length > 0 || !!roleEdit || !!chanEdit }
  $effect(() => {
    app.leaveGuard = hasUnsaved
    return () => { if (app.leaveGuard === hasUnsaved) app.leaveGuard = null }
  })

  async function saveConfig(section: string) { await saveSections([section]) }
  async function saveSections(sections: string[]) {
    const patch: Record<string, unknown> = {}
    for (const k of sections) patch[k] = $state.snapshot(cfg[k])
    const r = await call('server.config.set', { patch })
    if (r) {
      // Keep other sections' unsaved edits: take the server's copy only for what was saved.
      const next = clone(r.config)
      for (const k of dirty) if (!sections.includes(k)) next[k] = $state.snapshot(cfg[k])
      saved = clone(r.config)
      cfg = next
    }
  }
  function discard() { cfg = clone(saved) }
  function closePanel() { app.closeView() }
  $effect(() => {
    if (!dirty.length) return
    const warn = (e: BeforeUnloadEvent) => { e.preventDefault() }
    addEventListener('beforeunload', warn)
    return () => removeEventListener('beforeunload', warn)
  })
  async function setPassword(clear = false) {
    const r = await call('server.config.set', { patch: {}, password: clear ? '' : newPassword }, clear ? 'Password removed' : 'Password set')
    if (r) { hasPassword = !clear; newPassword = '' }
  }
  const togglePerm = (r: Role, bit: bigint) => { const p = BigInt(r.perms); r.perms = ((p & bit) ? p & ~bit : p | bit).toString() }
  async function emojiUpload(e: Event) {
    const f = (e.target as HTMLInputElement).files?.[0]
    if (!f) return
    const name = prompt('Emoji name (a-z, 0-9, _)', f.name.replace(/\.[^.]+$/, '').toLowerCase().replace(/[^a-z0-9_]/g, '_').slice(0, 32))
    if (!name) return
    try { const up = await server.upload(f, 'emoji', f.name); await call('emoji.create', { name, hash: up.hash }, 'Emoji added') } catch (x: any) { err = x.msg ?? x.code }
  }
  let soundBusy = $state(false)
  async function soundUpload(e: Event) {
    const input = e.target as HTMLInputElement
    const f = input.files?.[0]
    input.value = ''
    if (!f) return
    const name = prompt('Name of the sound', f.name.replace(/\.[^.]+$/, '').replace(/[_-]+/g, ' ').slice(0, 32))
    if (!name) return
    soundBusy = true
    try {
      const { wav } = await prepareClip(f)
      const up = await server.upload(wav, 'sound', name + '.wav')
      await call('sound.create', { name, hash: up.hash }, 'Sound added')
    } catch (x: any) { err = x?.msg ?? x?.message ?? x?.code ?? 'Could not add the sound' }
    soundBusy = false
  }
  let ovState = $state<Record<string, { allow: bigint; deny: bigint }>>({})
  $effect(() => {
    const next: Record<string, { allow: bigint; deny: bigint }> = {}
    for (const o of server.overrides) next[`${o.channel_id}:${o.role_id}`] = { allow: BigInt(o.allow), deny: BigInt(o.deny) }
    ovState = next
  })
  const ovKey = (c: number, r: number) => `${c}:${r}`
  function ovCycle(c: number, r: number, bit: bigint) {
    const k = ovKey(c, r)
    const cur = ovState[k] ?? { allow: 0n, deny: 0n }
    // neutral -> allow -> deny -> neutral
    if (cur.allow & bit) ovState[k] = { allow: cur.allow & ~bit, deny: cur.deny | bit }
    else if (cur.deny & bit) ovState[k] = { allow: cur.allow, deny: cur.deny & ~bit }
    else ovState[k] = { allow: cur.allow | bit, deny: cur.deny }
  }
  async function saveOverride(c: number, r: number) {
    const v = ovState[ovKey(c, r)] ?? { allow: 0n, deny: 0n }
    await call('override.set', { channel_id: c, role_id: r, allow: v.allow.toString(), deny: v.deny.toString() })
  }
  const textPerms: bigint[] = [P.VIEW, P.SEND, P.ATTACH, P.REACT, P.MANAGE_MESSAGES]
  const voicePerms: bigint[] = [P.VIEW, P.CONNECT, P.SPEAK, P.STREAM, P.MUTE_MEMBERS, P.DEAFEN_MEMBERS, P.MOVE_MEMBERS]
</script>

{#if iconFile}<ImageCrop file={iconFile} kind="icon" oncancel={() => (iconFile = null)} ondone={iconCropped} />{/if}

{#snippet chanRow(c: Channel, sub: boolean)}
          <li class="crow {drag.hintClass(c.kind === 'category' ? 'cat' : 'chan', c.id)}" class:sub class:lifted={drag.dragging === c.id} data-drop={(c.kind === 'category' ? 'cat:' : 'chan:') + c.id}>
            <button class="grip" title="Drag to move" aria-label={`Move ${c.name}`} onpointerdown={(e) => drag.start(e, c, (e.currentTarget as HTMLElement).closest('li')!)}><Icon name="grip" size={16} /></button>
            <span><Icon name={c.kind === 'category' ? 'list' : c.kind === 'voice' ? 'speaker' : 'hash'} size={16} /> {c.name}</span>
            {#if c.kind === 'voice'}<span class="faint small">{c.user_limit ? `${c.user_limit} people max` : 'no limit'} · {c.bitrate_kbps ? `${c.bitrate_kbps} kbps` : 'default quality'}</span>{/if}
            <span class="grow"></span>
            <button class="btn small" onclick={() => (chanEdit = { ...c })}>Edit</button>
            {#if c.kind === 'text' || c.kind === 'voice' || c.kind === 'app'}<button class="btn small" onclick={() => (overrideCh = overrideCh === c.id ? null : c.id)}>Permissions</button>{/if}
            <button class="btn small danger" onclick={() => confirm(`Delete ${c.name}? Its messages are deleted too.`) && call('channel.delete', { id: c.id }, 'Deleted')}>Delete</button>
          </li>
          {#if overrideCh === c.id}
            {@const chanPerms = c.kind === 'voice' ? voicePerms : textPerms}
            <li class="ov">
              <p class="faint small">Click to cycle: inherit, allow, deny. Saves per role.</p>
              <table><thead><tr><th>Role</th>{#each chanPerms as b}<th>{PERM_LABELS.find(([k]) => P[k] === b)?.[1]}</th>{/each}<th></th></tr></thead>
                <tbody>{#each server.roles as r (r.id)}{@const v = ovState[ovKey(c.id, r.id)] ?? { allow: 0n, deny: 0n }}
                  <tr><td>{r.name}</td>{#each chanPerms as b}<td><button class="tri" class:allow={v.allow & b} class:deny={v.deny & b} onclick={() => ovCycle(c.id, r.id, b)}>{v.allow & b ? 'Allow' : v.deny & b ? 'Deny' : '–'}</button></td>{/each}
                    <td><button class="btn small" onclick={() => saveOverride(c.id, r.id)}>Save</button></td></tr>{/each}</tbody></table>
            </li>
          {/if}
{/snippet}

<div class="admin">
  <nav>
    <div class="faint title">{server.server.name}</div>
    {#each visible as [t, label]}<button class:active={tab === t} onclick={() => (tab = t)}>{label}{#if t === 'reports' && server.reportsOpen}<span class="rbadge" title="Reports waiting">{server.reportsOpen}</span>{/if}</button>{/each}
    <button class="back" onclick={closePanel}><Icon name="x" size={16} /> Close</button>
  </nav>
  <section class="content">
    {#if dirty.length}
      <div class="unsaved" role="status">
        <Icon name="edit" size={16} />
        <span>Unsaved changes: <b>{dirty.map((k) => sectionNames[k] ?? k).join(', ')}</b></span>
        <button class="btn ghost small" onclick={discard}>Discard</button>
        <button class="btn primary small" onclick={() => saveSections(dirty)}>Save all</button>
      </div>
    {/if}
    {#if msg}<div class="toast ok">{msg}</div>{/if}
    {#if err}<div class="toast bad">{err}</div>{/if}

    {#if tab === 'overview' && cfg}
      <h2>Overview</h2>
      <div class="field"><span>Server icon</span>
        <div class="iconrow">
          <ServerIcon {server} size={64} url={cfg.server.icon ? server.fileUrl(cfg.server.icon) : null} />
          <label class="btn small"><Icon name="image" size={14} /> {cfg.server.icon ? 'Change' : 'Choose a picture'}<input type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden onchange={pickIcon} /></label>
          {#if cfg.server.icon}<button class="btn small" onclick={() => (cfg.server.icon = '')}>Remove</button>{/if}
          {#if iconBusy}<span class="faint small">Uploading…</span>{/if}
        </div>
        <small>Shown in everyone's server list. Without one, the server shows its initials.</small>
      </div>
      <label class="field"><span>Server name</span><input class="input" bind:value={cfg.server.name} maxlength="64" /></label>
      <label class="field"><span>Description</span><textarea class="input" rows="3" bind:value={cfg.server.description}></textarea><small>Shown on the join page.</small></label>
      <button class="btn primary" onclick={() => saveConfig('server')}>Save</button>
      <p class="faint small hosting" data-testid="hosting-line">Channels, roles and rules are set here. Hosting (port, backups, updates) is in the admin panel on the server's computer.
        {#if server.you.owner}<button class="btn small" onclick={openPanel} data-testid="open-admin-panel">Open the admin panel</button>{/if}</p>
      {#if adminNote}<p class="muted small">{adminNote}</p>{/if}
      <h3>Fingerprint <Explain topic="fingerprint" /></h3>
      <p class="muted small">Share this with members so they can check they joined the real server.</p>
      <div class="fp-grid" data-testid="server-fp">{#each formatFingerprint(server.fp.replace(/[^0-9a-fA-F]/g, '').toUpperCase()).split('-') as g}<span>{g}</span>{/each}</div>
      <h3>Reachable from the internet <Explain topic="reachability" /></h3>
      {#if reach}
        {@const l = reachLabel(reach.verdict)}
        <div class="reach" data-testid="reach">
          <div class="reach-head"><span class="reach-word {l.tone}">{l.text}</span>
            <button class="btn small" disabled={reachBusy} onclick={checkReach}>{reachBusy ? 'Checking…' : 'Check again'}</button></div>
          {#if server.you.owner}
            {#each reach.checks as c}<div class="muted small">{c.name}: {c.result}</div>{/each}
            {#each reach.fix ?? [] as f}<p class="small">{f}</p>{/each}
            {#if reach.verdict === 'no' || reach.verdict === 'probably'}<p class="small">Fixes are in the admin panel's Reachability page. <button class="btn small" onclick={openPanel}>Open the admin panel</button></p>{/if}
          {/if}
        </div>
      {:else}
        <p class="muted small">{reachBusy ? 'Checking…' : 'Not checked yet.'}</p>
      {/if}

    {:else if tab === 'safety' && cfg}
      <h2>Join & safety</h2>
      <label class="check"><input type="checkbox" bind:checked={cfg.join.invite_only} /> <span><b>Invite only</b><br /><small class="faint">New members need a valid invite link.</small></span></label>
      <label class="check"><input type="checkbox" bind:checked={cfg.join.require_rules} /> <span><b>Members must accept the rules</b></span></label>
      <label class="field"><span>Rules</span><textarea class="input" rows="6" bind:value={cfg.join.rules}></textarea></label>
      <label class="field"><span>Anti-spam strength (proof of work): {cfg.join.pow_bits} bits</span>
        <input type="range" min="0" max="22" bind:value={cfg.join.pow_bits} />
        <small>Every new member's device solves a small puzzle before joining. Higher values slow down mass account creation. 18 takes about a second, 22 up to half a minute on slow phones.</small></label>
      <button class="btn primary" onclick={() => saveConfig('join')}>Save</button>
      <h3>Server password</h3>
      <p class="muted small">{hasPassword ? 'A password is set. New members must enter it.' : 'No password. Anyone with a valid invite can join.'}</p>
      <div class="row"><input class="input" type="password" placeholder="New password" bind:value={newPassword} /><button class="btn" disabled={!newPassword} onclick={() => setPassword()}>Set password</button>{#if hasPassword}<button class="btn danger" onclick={() => setPassword(true)}>Remove</button>{/if}</div>
      <h3>Raid lock</h3>
      <p class="muted small">Blocks all new joins immediately, even with valid invites.</p>
      <button class="btn" class:danger={!server.raid} onclick={() => call('server.raid', { on: !server.raid }, server.raid ? 'Raid lock off' : 'Raid lock on')}>{server.raid ? 'Turn raid lock off' : 'Turn raid lock on'}</button>
      <h3>Transparency</h3>
      <label class="check"><input type="checkbox" bind:checked={cfg.label.mod_log_public} /> <span><b>Make the moderation log public</b><br /><small class="faint">Every member can read the audit log.</small></span></label>
      <button class="btn primary" onclick={() => saveConfig('label')}>Save</button>
      {#if cfg.automod}
        <h3>AutoMod</h3>
        <p class="muted small">Simple rules the server checks before a message is posted. Moderators (Manage messages) are not checked. A blocked message is not posted; the writer sees why, and the audit log notes it.</p>
        <label class="field"><span>Blocked words and phrases (one per line)</span>
          <textarea class="input" rows="4" aria-label="Blocked words" bind:value={amWords}></textarea>
          <small>Only whole words count: blocking "ass" doesn't block "class". Upper and lower case don't matter.</small></label>
        <div class="grid2">
          <label class="field"><span>No links from new members for (minutes, 0 = off)</span><input class="input" type="number" min="0" aria-label="No links for new members (minutes)" bind:value={cfg.automod.links_new_minutes} /><small>Spam accounts usually post links right after joining.</small></label>
          <label class="field"><span>Most people mentioned in one message (0 = no limit)</span><input class="input" type="number" min="0" aria-label="Most mentions per message" bind:value={cfg.automod.max_mentions} /><small>Stops mass-pinging.</small></label>
        </div>
        <button class="btn primary" onclick={() => { cfg.automod.words = amWords.split('\n').map((w) => w.trim()).filter(Boolean); saveConfig('automod') }}>Save AutoMod</button>
      {/if}

    {:else if tab === 'limits' && cfg}
      <h2>Limits & storage</h2>
      <div class="grid2">
        <label class="field"><span>Max message length</span><input class="input" type="number" bind:value={cfg.limits.max_message_chars} /></label>
        <label class="field"><span>Max upload size (MB)</span><input class="input" type="number" bind:value={cfg.limits.upload_max_mb} /></label>
        <label class="field"><span>Total storage (GB)</span><input class="input" type="number" step="0.5" bind:value={cfg.limits.storage_quota_gb} /></label>
        <label class="field"><span>Message burst</span><input class="input" type="number" bind:value={cfg.limits.msg_burst} /><small>Messages someone can send in a quick row.</small></label>
        <label class="field"><span>Messages per second</span><input class="input" type="number" step="0.1" bind:value={cfg.limits.msg_per_sec} /></label>
        <label class="field"><span>New member period (minutes)</span><input class="input" type="number" bind:value={cfg.limits.new_member_minutes} /></label>
        <label class="field"><span>New member messages per second</span><input class="input" type="number" step="0.05" bind:value={cfg.limits.new_member_msg_per_sec} /></label>
      </div>
      <button class="btn primary" onclick={() => saveConfig('limits')}>Save limits</button>
      <h3>Message history</h3>
      <label class="field"><span>Delete messages after (days, 0 = keep)</span><input class="input" type="number" bind:value={cfg.retention.message_days} /></label>
      <button class="btn primary" onclick={() => saveConfig('retention')}>Save</button>

      <h3>Chat features</h3>
      <label class="check"><input type="checkbox" bind:checked={cfg.chat.link_previews} /> <span><b>Link previews</b><br /><small class="faint">This server fetches the title, text and image of links, so members' addresses aren't sent to the linked sites.</small></span></label>
      <label class="check"><input type="checkbox" bind:checked={cfg.chat.keep_edit_history} /> <span><b>Keep edit history</b><br /><small class="faint">Members can see earlier versions of edited messages. Shown on the server label before people join.</small></span></label>
      <button class="btn primary" onclick={() => saveConfig('chat')}>Save</button>

      <h3>Voice</h3>
      <label class="check"><input type="checkbox" bind:checked={cfg.voice.enabled} /> <span><b>Voice channels</b><br /><small class="faint">Uses UDP on the same port as the server. Turning it on after the server started needs a restart.</small></span></label>
      <label class="field"><span>Default quality (kbps; 64 clear speech, 128 rich, 510 studio music)</span><input class="input" type="number" min="8" max="510" bind:value={cfg.voice.default_bitrate_kbps} /><small>Voice channels can set their own maximum.</small></label>
      <button class="btn primary" onclick={() => saveConfig('voice')}>Save</button>

      <h3>Direct message mailboxes <Explain topic="mailboxes" /></h3>
      <p class="muted small">Members' friends can leave end-to-end encrypted messages and files here while they are offline. You can't read them or see who sent them; you see only sizes and times.</p>
      <label class="check"><input type="checkbox" bind:checked={cfg.dm.mailboxes} /> <span><b>Keep DM mailboxes for members</b></span></label>
      <div class="grid2">
        <label class="field"><span>Members with mailboxes (max)</span><input class="input" type="number" min="0" bind:value={cfg.dm.max_mailbox_owners} /></label>
        <label class="field"><span>Storage per member (MB)</span><input class="input" type="number" min="1" bind:value={cfg.dm.quota_mb_per_owner} /></label>
        <label class="field"><span>Keep undelivered messages (days)</span><input class="input" type="number" min="1" max="365" bind:value={cfg.dm.keep_days} /></label>
        <label class="field"><span>Largest attachment (MB)</span><input class="input" type="number" min="1" bind:value={cfg.dm.blob_max_mb} /></label>
      </div>
      <button class="btn primary" onclick={() => saveConfig('dm')}>Save</button>

    {:else if tab === 'channels'}
      <h2>Channels</h2>
      <div class="row"><button class="btn" onclick={() => { const n = prompt('Channel name'); if (n) call('channel.create', { kind: 'text', name: n.toLowerCase().replace(/\s+/g, '-') }, 'Channel created') }}><Icon name="hash" size={16} /> New text channel</button>
        <button class="btn" onclick={() => { const n = prompt('Voice channel name'); if (n) call('channel.create', { kind: 'voice', name: n }, 'Voice channel created') }}><Icon name="speaker" size={16} /> New voice channel</button>
        <button class="btn" onclick={() => { const n = prompt('Category name'); if (n) call('channel.create', { kind: 'category', name: n }, 'Category created') }}><Icon name="list" size={16} /> New category</button></div>
      <ul class="items">
        {#if adminTree.loose.length}<li class="grp faint">No category</li>{/if}
        {#each adminTree.loose as c (c.id)}{@render chanRow(c, false)}{/each}
        {#each adminTree.cats as g (g.cat.id)}
          {@render chanRow(g.cat, false)}
          {#each g.items as c (c.id)}{@render chanRow(c, true)}{/each}
        {/each}
      </ul>
      {#if chanEdit}
        <div class="editor">
          <h3>Edit {chanEdit.name}</h3>
          <label class="field"><span>Name</span><input class="input" bind:value={chanEdit.name} /></label>
          {#if chanEdit.kind === 'text'}
            <label class="field"><span>Topic</span><input class="input" bind:value={chanEdit.topic} /></label>
            <label class="field"><span>Category</span><select class="input" bind:value={chanEdit.parent_id}><option value={null}>None</option>{#each server.channels.filter((x) => x.kind === 'category') as k}<option value={k.id}>{k.name}</option>{/each}</select></label>
            <label class="field"><span>Slowmode (seconds, 0 = off)</span><input class="input" type="number" bind:value={chanEdit.slowmode_sec} /></label>
          {/if}
          {#if chanEdit.kind === 'voice'}
            <label class="field"><span>Category</span><select class="input" bind:value={chanEdit.parent_id}><option value={null}>None</option>{#each server.channels.filter((x) => x.kind === 'category') as k}<option value={k.id}>{k.name}</option>{/each}</select></label>
            <label class="field"><span>User limit (0 = no limit, max 99)</span><input class="input" type="number" min="0" max="99" bind:value={chanEdit.user_limit} /></label>
            <label class="field"><span>Maximum quality in kbps (0 = server default; 64 is clear speech, 510 is studio music)</span><input class="input" type="number" min="0" max="510" bind:value={chanEdit.bitrate_kbps} /></label>
          {/if}
          <div class="row"><button class="btn primary" onclick={async () => { await call('channel.update', $state.snapshot(chanEdit)); chanEdit = null }}>Save</button><button class="btn ghost" onclick={() => (chanEdit = null)}>Cancel</button></div>
        </div>
      {/if}

    {:else if tab === 'roles'}
      <h2>Roles</h2>
      <p class="muted small">Roles higher in the list outrank lower ones. You can only manage roles below your own highest role. Admins can also give out roles at their own level, but only someone higher (or the owner) can take them away.</p>
      <button class="btn" onclick={() => { const n = prompt('Role name'); if (n) call('role.create', { name: n, position: 1, color: '' }, 'Role created') }}><Icon name="plus" size={16} /> New role</button>
      <ul class="items">
        {#each [...server.roles].sort((a, b) => b.position - a.position) as r (r.id)}
          <li><span class="dot" style:background={r.color || 'var(--db-text-3)'}></span><span>{r.name}</span><span class="faint small">position {r.position}</span><span class="grow"></span>
            <button class="btn small" onclick={() => (roleEdit = { ...r })}>Edit</button>
            {#if r.id !== 0}<button class="btn small danger" onclick={() => confirm(`Delete role ${r.name}?`) && call('role.delete', { id: r.id }, 'Deleted')}>Delete</button>{/if}</li>
        {/each}
      </ul>
      {#if roleEdit}
        <div class="editor">
          <h3>Edit {roleEdit.name}</h3>
          {#if roleEdit.id !== 0}
            <div class="grid2">
              <label class="field"><span>Name</span><input class="input" bind:value={roleEdit.name} /></label>
              <label class="field"><span>Color</span><input class="input" type="color" bind:value={roleEdit.color} /></label>
              <label class="field"><span>Position</span><input class="input" type="number" min="1" bind:value={roleEdit.position} /></label>
            </div>
          {/if}
          <div class="perms">
            {#each PERM_LABELS as [k, label, desc]}
              <label class="check"><input type="checkbox" checked={(BigInt(roleEdit.perms) & P[k]) !== 0n} onchange={() => togglePerm(roleEdit!, P[k])} /> <span><b>{label}</b><br /><small class="faint">{desc}</small></span></label>
            {/each}
          </div>
          <div class="row"><button class="btn primary" onclick={async () => { await call('role.update', $state.snapshot(roleEdit)); roleEdit = null }}>Save role</button><button class="btn ghost" onclick={() => (roleEdit = null)}>Cancel</button></div>
        </div>
      {/if}

    {:else if tab === 'invites'}
      <h2>Invites</h2>
      <ul class="items">
        {#each invites as i (i.code)}
          <li><span class="mono">{i.code}</span><span class="faint small">{i.uses}{i.max_uses ? `/${i.max_uses}` : ''} uses{i.expires_at ? `, expires ${new Date(i.expires_at).toLocaleString()}` : ''}</span><span class="grow"></span>
            <button class="btn small" onclick={() => navigator.clipboard.writeText(i.link)}><Icon name="copy" size={14} /> Copy</button>
            <button class="btn small danger" onclick={async () => { await call('invite.delete', { code: i.code }, 'Revoked'); load() }}>Revoke</button></li>
        {:else}<li class="faint">No invites yet. Create one from the server menu.</li>{/each}
      </ul>

    {:else if tab === 'webhooks'}
      <WebhooksAdmin {server} />

    {:else if tab === 'welcome'}
      <WelcomeAdmin {server} />

    {:else if tab === 'reports'}
      <ReportsAdmin {server} />

    {:else if tab === 'imported'}
      <ImportedAdmin {server} onwriters={(n) => (importedWriters = n)} />

    {:else if tab === 'emoji'}
      <h2>Custom emoji</h2>
      <p class="muted small">Members can use these in messages and reactions as <code>:name:</code>. Images up to {server.server.profiles?.emoji_max_kb ?? 256} KB.</p>
      <label class="btn"><Icon name="upload" size={16} /> Upload emoji<input type="file" accept="image/png,image/gif,image/webp,image/jpeg" hidden onchange={emojiUpload} /></label>
      <div class="emojis">
        {#each server.emoji as e (e.name)}
          <div class="em"><img src={server.fileUrl(e.hash)} alt={e.name} /><span class="mono small">:{e.name}:</span><button class="icon-btn" title="Delete" onclick={() => call('emoji.delete', { name: e.name }, 'Deleted')}><Icon name="trash" size={16} /></button></div>
        {/each}
      </div>

    {:else if tab === 'sounds'}
      <h2>Soundboard</h2>
      <p class="muted small">People in voice can play short sounds. Each listener hears them from their own app at their own volume, and can turn them off. Decibel shortens clips to 5 seconds and evens out their loudness, so nothing blasts.</p>
      {#if cfg}<label class="check"><input type="checkbox" bind:checked={cfg.voice.soundboard} /> <span><b>Soundboard</b><br /><small class="faint">Off until you turn it on. Save to apply.</small></span></label>{/if}
      <label class="btn" class:disabled={soundBusy}><Icon name="upload" size={16} /> {soundBusy ? 'Preparing…' : 'Add a sound'}<input type="file" accept="audio/*,.mp3,.ogg,.wav,.flac,.opus,.m4a" hidden disabled={soundBusy} onchange={soundUpload} /></label>
      <div class="sounds">
        {#each server.sounds as snd (snd.id)}
          <div class="sndrow"><button class="icon-btn" title="Preview (only you hear it)" onclick={() => soundPlayer.play(server.fileUrl(snd.hash), snd.hash, 0.6)}><Icon name="speaker" size={16} /></button><span class="sname">{snd.name}</span><span class="faint small">{(snd.duration_ms / 1000).toFixed(1)} s</span><button class="icon-btn" title="Delete" onclick={() => call('sound.delete', { id: snd.id }, 'Deleted')}><Icon name="trash" size={16} /></button></div>
        {:else}
          <p class="faint small">No sounds yet.</p>
        {/each}
      </div>
    {:else if tab === 'bans'}
      <h2>Bans</h2>
      <ul class="items">
        {#each bans as b}
          <li><span class="mono small">{b.token.slice(0, 24)}…</span><span class="faint small">{b.reason || 'no reason'} · {new Date(b.at).toLocaleDateString()}</span><span class="grow"></span>
            <button class="btn small" onclick={async () => { await call('mod.unban', { token: b.token }, 'Unbanned'); load() }}>Unban</button></li>
        {:else}<li class="faint">Nobody is banned.</li>{/each}
      </ul>

    {:else if tab === 'audit'}
      <h2>Audit log</h2>
      <ul class="items audit">
        {#each audit as a (a.id)}
          <li><span class="faint small">{new Date(a.at).toLocaleString()}</span><b>{server.displayName(a.actor)}</b><span>{a.action}</span>
            {#if a.target}<span class="muted">{a.target.startsWith('db1-') ? server.displayName(a.target) : a.target}</span>{/if}<span class="faint small">{a.detail}</span></li>
        {:else}<li class="faint">Nothing logged yet.</li>{/each}
      </ul>
    {:else if !cfg && ['overview', 'safety', 'limits'].includes(tab)}
      <p class="muted">Loading…</p>
    {/if}
  </section>
</div>

<style>
  .rbadge { margin-left: 6px; min-width: 18px; height: 18px; padding: 0 5px; border-radius: 9px; background: var(--db-highlight); color: var(--db-mention); font-size: 0.6875rem; font-weight: 700; display: inline-grid; place-items: center; }
  .items li.sub { padding-left: 30px; }
  .grip { border: 0; background: none; padding: 2px; color: var(--db-text-3); cursor: grab; touch-action: none; display: inline-grid; place-items: center; border-radius: 4px; }
  .grip:hover { color: var(--db-text); background: var(--db-hover); }
  .crow.lifted { opacity: 0.35; }
  .crow.dropbefore { box-shadow: inset 0 2px 0 var(--db-accent); }
  .crow.dropafter { box-shadow: inset 0 -2px 0 var(--db-accent); }
  .crow.dropin { box-shadow: inset 0 0 0 2px var(--db-accent); }
  .items li.grp { font-size: 0.75rem; text-transform: uppercase; letter-spacing: 0.04em; }
  .unsaved { position: sticky; top: 0; z-index: 5; display: flex; align-items: center; gap: 10px; margin: -4px 0 14px; padding: 10px 14px;
    background: var(--db-surface-2); border: 1px solid var(--db-warn, #f3d67a); border-radius: var(--db-radius); }
  .unsaved span { flex: 1; }
  .admin { flex: 1; display: flex; min-width: 0; }
  nav { width: 220px; flex: none; background: var(--db-surface); padding: 20px 10px; display: flex; flex-direction: column; gap: 2px; overflow-y: auto; }
  .title { font-size: 0.75rem; text-transform: uppercase; letter-spacing: 0.05em; padding: 0 10px 8px; }
  nav button { border: 0; background: none; text-align: left; padding: 7px 10px; border-radius: 6px; color: var(--db-text-2); }
  nav button:hover { background: var(--db-hover); color: var(--db-text); }
  nav button.active { background: var(--db-active); color: var(--db-text); }
  .back { margin-top: 18px; display: flex; gap: 6px; align-items: center; }
  .content { flex: 1; overflow-y: auto; padding: 28px 36px 60px; max-width: 860px; position: relative; }
  h2 { margin: 0 0 18px; }
  h3 { margin: 28px 0 8px; font-size: 0.9375rem; }
  .small { font-size: 0.8125rem; }
  .row { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; margin: 8px 0; }
  .grid2 { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 0 16px; }
  .items { list-style: none; padding: 0; margin: 14px 0; display: grid; gap: 4px; }
  .items li { display: flex; gap: 10px; align-items: center; padding: 8px 10px; background: var(--db-surface); border-radius: var(--db-radius); flex-wrap: wrap; }
  .items li span { display: inline-flex; gap: 6px; align-items: center; }
  .grow { flex: 1; }
  .dot { width: 12px; height: 12px; border-radius: 50%; }
  .editor { margin-top: 18px; padding: 16px; border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); background: var(--db-surface); }
  .editor h3 { margin-top: 0; }
  .perms { display: grid; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); gap: 0 16px; margin-bottom: 10px; }
  .toast { position: sticky; top: 0; z-index: 5; padding: 8px 12px; border-radius: var(--db-radius); margin-bottom: 12px; font-size: 0.875rem; }
  .toast.ok { background: rgba(82, 208, 140, 0.14); color: var(--db-ok); }
  .toast.bad { background: var(--db-danger-soft); color: var(--db-danger); }
  .ov { display: block !important; }
  table { border-collapse: collapse; width: 100%; font-size: 0.8125rem; }
  th, td { padding: 4px 6px; text-align: left; }
  th { color: var(--db-text-3); font-weight: 600; }
  .tri { border: 1px solid var(--db-border); background: var(--db-bg); border-radius: 6px; padding: 2px 8px; min-width: 52px; color: var(--db-text-3); }
  .tri.allow { color: var(--db-ok); border-color: var(--db-ok); }
  .tri.deny { color: var(--db-danger); border-color: var(--db-danger); }
  .sounds { display: grid; gap: 4px; margin-top: 14px; max-width: 560px; }
  .sndrow { display: flex; align-items: center; gap: 8px; padding: 4px 8px; background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius); }
  .sname { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }
  .emojis { display: grid; grid-template-columns: repeat(auto-fill, minmax(180px, 1fr)); gap: 8px; margin-top: 14px; }
  .em { display: flex; align-items: center; gap: 8px; background: var(--db-surface); padding: 6px 8px; border-radius: var(--db-radius); }
  .em img { width: 32px; height: 32px; object-fit: contain; }
  .em span { flex: 1; }
  .audit li { font-size: 0.875rem; }
  .iconrow { display: flex; align-items: center; gap: 10px; margin: 4px 0; }
  .reach { border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 10px 12px; max-width: 640px; }
  .reach-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 4px; }
  .reach-word { font: 600 0.9375rem var(--db-font-name); }
  .hosting { margin-top: 16px; display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .reach-word.ok { color: var(--db-ok); }
  .reach-word.warn { color: var(--db-warn); }
  .reach-word.bad { color: var(--db-danger); }
  .reach p { margin: 6px 0 0; }
</style>
