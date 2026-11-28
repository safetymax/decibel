<script lang="ts">
  // Home > Safety: one place that says plainly who can see what, what you share, and what to do when
  // someone bothers you. Nothing here is new data: each server's own label, your settings, your links.
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import { labelLines, type LabelLine } from '../lib/serverlabel'
  import Icon from '../lib/icons/Icon.svelte'
  import { voice } from '../lib/voice/voice.svelte'

  let ready = $derived(app.servers.filter((s) => s.status === 'ready'))
  let labels = $state<Record<string, LabelLine[] | 'error'>>({})
  let open = $state('')
  async function load(s: ServerState) {
    if (labels[s.hostPort]) return
    try { const r = await fetch(s.baseUrl() + '/api/label'); labels[s.hostPort] = labelLines(await r.json()) } catch { labels[s.hostPort] = 'error' }
  }
  function toggle(s: ServerState) { open = open === s.hostPort ? '' : s.hostPort; if (open) load(s) }

  let shares = $derived([
    { on: app.settings.shareActivity === true, text: 'What you play (game activity)', sec: 'activity' as const },
    { on: app.settings.sendTyping !== false, text: '"… is typing" while you write', sec: 'privacy' as const },
    { on: !!voice.settings.allowVoiceClips, text: "Your voice in other people's voice clips", sec: 'voice' as const },
    { on: app.settings.linkPreviews !== false, text: 'Link previews (fetched by the server, not by you)', sec: 'privacy' as const },
  ])
</script>

<header class="top">
  <Icon name="shield" size={20} /><h1>Safety</h1>
  <span class="faint">Who can see what, and what to do if someone bothers you.</span>
</header>
<div class="body" data-testid="safety">
  <section>
    <h2>Your account</h2>
    <p>Your account is a key on this device. No company has a copy, and nobody can reset it for you: keep a backup (Settings &gt; Accounts &amp; backup).</p>
    <p>Direct messages with friends are end-to-end encrypted. Servers carry them sealed: they can't read them or see who sent them. Compare safety numbers with a friend once to be sure nobody is in between.</p>
  </section>
  <section>
    <h2>Servers you are in</h2>
    <p class="faint">Each server is run by its host, not by Decibel. Hosts can read messages in their channels. Here is what each one says about itself.</p>
    {#if !ready.length}<p class="faint">You aren't in any server right now.</p>{/if}
    <ul class="srv">
      {#each ready as s (s.hostPort)}
        <li>
          <button class="row" aria-expanded={open === s.hostPort} onclick={() => toggle(s)}><Icon name={open === s.hostPort ? 'chevron' : 'chevron-right'} size={14} /> <b>{s.server.name}</b> <span class="faint small">{s.hostPort}</span></button>
          {#if open === s.hostPort}
            {@const ls = labels[s.hostPort]}
            {#if !ls}<p class="faint small pad">Asking the server…</p>
            {:else if ls === 'error'}<p class="faint small pad">The server didn't answer.</p>
            {:else}
              <ul class="lines">{#each ls as l (l.text)}<li class:warn={l.warn}><Icon name={l.icon} size={14} /> {l.text}</li>{/each}</ul>
            {/if}
          {/if}
        </li>
      {/each}
    </ul>
  </section>
  <section>
    <h2>What you share</h2>
    <ul class="shares">
      {#each shares as x (x.text)}
        <li><span class="dot" class:on={x.on}></span><span>{x.text}: <b>{x.on ? 'on' : 'off'}</b></span><button class="btn small ghost" onclick={() => app.openSettings(x.sec)}>Change</button></li>
      {/each}
    </ul>
  </section>
  <section>
    <h2>If someone bothers you</h2>
    <ul class="help">
      <li><b>Report a message:</b> point at it and press the flag. That server's moderators see it; the writer never learns who reported.</li>
      <li><b>In direct messages:</b> remove them as a friend (Home &gt; Friends). New friend requests can be turned off in Settings &gt; Privacy.</li>
      <li><b>Leave a server</b> from its menu at any time. You can turn off pop-ups for a server or a channel with the bell.</li>
      <li><b>Nobody from Decibel will contact you.</b> There are no official servers and no support staff. Anyone asking for your backup file or passphrase wants to take your account.</li>
      <li><b>Moderation is local:</b> every server's own moderators decide. There is no central team at Decibel that can read or remove anything.</li>
      <li><b>If someone is in danger,</b> contact local emergency services first.</li>
    </ul>
  </section>
</div>

<style>
  .top { height: 48px; flex: none; display: flex; align-items: center; gap: 10px; padding: 0 16px; border-bottom: 1px solid var(--db-border); min-width: 0; }
  .top .faint { font-size: 0.8125rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  h1 { font: 600 1.0625rem var(--db-font-display); margin: 0 8px 0 0; }
  .body { flex: 1; overflow-y: auto; padding: 18px 24px 40px; max-width: 760px; }
  section { margin-bottom: 22px; }
  h2 { font: 600 1rem var(--db-font-display); margin: 0 0 6px; }
  p { margin: 0 0 8px; font-size: 0.875rem; color: var(--db-text-2); }
  ul { list-style: none; padding: 0; margin: 0; }
  .srv > li { border-radius: var(--db-radius); background: var(--db-surface-2); margin-bottom: 4px; }
  .row { width: 100%; display: flex; align-items: center; gap: 6px; padding: 8px 10px; border: 0; background: none; color: var(--db-text); text-align: left; }
  .lines { padding: 0 12px 10px 30px; display: grid; gap: 4px; font-size: 0.8125rem; color: var(--db-text-2); }
  .lines li { display: flex; gap: 6px; align-items: flex-start; }
  .lines li.warn { color: var(--db-text); }
  .pad { padding: 0 12px 10px 30px; }
  .shares li { display: flex; align-items: center; gap: 8px; padding: 6px 0; font-size: 0.875rem; border-bottom: 1px solid var(--db-border); }
  .shares li span:nth-child(2) { flex: 1; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--db-text-3); flex: none; }
  .dot.on { background: var(--db-accent); }
  .help { display: grid; gap: 6px; font-size: 0.875rem; color: var(--db-text-2); }
  .small { font-size: 0.75rem; }
</style>
