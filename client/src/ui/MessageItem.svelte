<script lang="ts">
  import MothReaction from './MothReaction.svelte'
  import VoiceNote from './VoiceNote.svelte'
  import { isMothReaction } from '../lib/mothreact'
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Message } from '../lib/state/messages'
  import { massMention, parseMarkdown } from '../lib/markdown'
  import { app } from '../lib/state/app.svelte'
  import { P } from '../lib/perm'
  import Markdown from './Markdown.svelte'
  import EmojiPicker from './EmojiPicker.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import LinkPreview from './LinkPreview.svelte'
  import PollCard from './PollCard.svelte'
  import MessageButtons from './MessageButtons.svelte'
  import ReportDialog from './ReportDialog.svelte'
  import ProgramFile from './ProgramFile.svelte'
  import { isProgramFile } from '../lib/filerisk'

  let { server, m, onreply, onedit, inThread = false }: { server: ServerState; m: Message; onreply: (m: Message) => void; onedit: (m: Message) => void; inThread?: boolean } = $props()
  const ago = (t: number) => { const s = (Date.now() - t) / 1000; return s < 60 ? 'just now' : s < 3600 ? `${Math.floor(s / 60)} min ago` : s < 86400 ? `${Math.floor(s / 3600)} h ago` : new Date(t).toLocaleDateString() }
  let picking = $state(false)
  let reporting = $state(false)
  let emojiBtn = $state<HTMLButtonElement | null>(null)
  let err = $state('')
  let emojiSet = $derived(new Set(server.emoji.map((e) => e.name)))
  let nodes = $derived(parseMarkdown(m.body, { emoji: emojiSet }))
  let mine = $derived(m.author === server.token)
  // Signed messages (lib/msgsig): a warning when the text was changed or the writer didn't sign it.
  let sigWarn = $derived(server.sigs[m.id])
  let canDelete = $derived(mine || server.can(P.MANAGE_MESSAGES, m.channel_id))
  let mentionsMe = $derived(m.body.includes(`<@${server.token}>`) || (massMention(m.body) && app.settings.notifyEveryone !== false))

  const desktop = typeof window !== 'undefined' && !!(window as any).__TAURI__?.core
  let viewing = $state<{ hash: string; name: string } | null>(null)
  let saved = $state('')
  async function save(a: { hash: string; name: string }) {
    saved = ''; err = ''
    try { const p = await server.saveFile(a.hash, a.name); saved = p ? 'Saved to ' + p : '' } catch (e: any) { err = 'Download failed: ' + (e?.message ?? e) }
  }

  async function react(e: string) {
    picking = false
    try { await server.conn.request('react.toggle', { message_id: m.id, emoji: e }) } catch (x: any) { err = x.msg ?? x.code }
  }
  async function del() {
    if (!confirm('Delete this message?')) return
    try { await server.conn.request('msg.delete', { id: m.id }) } catch (x: any) { err = x.msg ?? x.code }
  }
  // First link outside spoilers and code gets a preview (fetched by the server).
  let firstLink = $derived.by(() => {
    const plain = m.body.replace(/\|\|[\s\S]*?\|\|/g, '').replace(/```[\s\S]*?```/g, '').replace(/`[^`]*`/g, '')
    return plain.match(/https?:\/\/[^\s<>()]+[^\s<>().,!?:;'"]/)?.[0]
  })
  let history = $state<{ body: string; at: number }[] | null>(null)
  async function showHistory() {
    if (!server.editHistory) return
    try { history = (await server.conn.request<{ edits: { body: string; at: number }[] }>('msg.edits', { id: m.id })).edits } catch { history = [] }
  }
  async function pin() {
    try { await server.conn.request('pin.set', { id: m.id, pinned: !m.pinned }) } catch (x: any) { err = x.msg ?? x.code }
  }
  const emojiHash = (e: string) => server.emoji.find((x) => `:${x.name}:` === e)?.hash
  // Played inside the chat, only when clicked (no autoplay: no surprise sounds).
  const isVideo = (mime: string) => /^video\/(mp4|webm)$/.test(mime)
  const isAudio = (mime: string) => /^audio\/(mpeg|ogg|wave|wav|webm|mp4|aac|flac)$/.test(mime)
  const isImage = (mime: string) => /^image\/(png|jpeg|gif|webp|avif)$/.test(mime)
  const size = (n: number) => (n > 1 << 20 ? (n / (1 << 20)).toFixed(1) + ' MB' : Math.ceil(n / 1024) + ' KB')
</script>

<div class="msg" data-mid={m.id} class:mention={mentionsMe} class:pending={m.pending === 'sending'} class:failed={m.pending === 'failed'}>
  <div class="body">
    {#if m.body && !m.poll}<Markdown {nodes} {server} />{/if}
    {#if m.pinned}<span class="pinned faint" title="Pinned"><Icon name="pin" size={13} /></span>{/if}
    {#if sigWarn === 'bad'}<span class="sigwarn" data-testid="sig-bad" title="The signature doesn't match: this text was changed after {server.authorName(m)} wrote it, probably on the server."><Icon name="shield-alert" size={13} /> Not what {server.authorName(m)} wrote</span>
    {:else if sigWarn === 'unsigned'}<span class="sigwarn" data-testid="sig-missing" title="{server.authorName(m)} signs their messages, but this one has no signature. The server may have written it."><Icon name="shield-alert" size={13} /> Not signed by {server.authorName(m)}</span>{/if}
    {#if m.edited_at && !m.buttons?.length}{#if server.editHistory}<button class="faint edited lnk" title="Show earlier versions" onclick={showHistory}>(edited)</button>{:else}<span class="faint edited" title={new Date(m.edited_at).toLocaleString()}>(edited)</span>{/if}{/if}
  </div>
  {#if history}
    <div class="hist">
      <div class="hh"><b>Earlier versions</b><button class="icon-btn" title="Close" onclick={() => (history = null)}><Icon name="x" size={14} /></button></div>
      {#if history.length === 0}<div class="faint">No earlier versions were kept.</div>{/if}
      {#each history as h}<div class="hv"><small class="faint">until {new Date(h.at).toLocaleString()}</small><div>{h.body}</div></div>{/each}
    </div>
  {/if}
  {#if m.poll}<PollCard {server} {m} />{/if}
  {#if m.buttons?.length}<MessageButtons {server} {m} />{/if}
  {#if firstLink && !m.pending && !m.poll && !m.buttons?.length}<LinkPreview {server} url={firstLink} />{/if}
  {#if m.attachments.length}
    <div class="atts">
      {#each m.attachments as a (a.hash)}
        {#if a.kind === 'voice'}
          <VoiceNote size={a.size} load={async () => { const r = await fetch(server.fileUrl(a.hash)); return r.ok ? new Uint8Array(await r.arrayBuffer()) : null }} />
        {:else if isVideo(a.mime)}
          <figure class="media"><video controls preload="metadata" src={server.fileUrl(a.hash)} aria-label={a.name}><track kind="captions" /></video>
            <figcaption class="faint"><span>{a.name} · {size(a.size)}</span><button class="lnk dl" onclick={() => save(a)}><Icon name="download" size={14} /> Save</button></figcaption></figure>
        {:else if isAudio(a.mime)}
          <figure class="media audio"><figcaption><Icon name="speaker" size={16} /><span>{a.name}</span><small class="faint">{size(a.size)}</small><button class="icon-btn" title="Save" onclick={() => save(a)}><Icon name="download" size={16} /></button></figcaption>
            <audio controls preload="metadata" src={server.fileUrl(a.hash)}></audio></figure>
        {:else if isImage(a.mime)}
          <a href={server.fileUrl(a.hash)} target="_blank" rel="noopener noreferrer" onclick={(e) => { if (desktop) { e.preventDefault(); viewing = a } }}><img src={server.fileUrl(a.hash)} alt={a.name} loading="lazy" /></a>
        {:else if isProgramFile(a.name)}
          <ProgramFile name={a.name} size={size(a.size)} from={mine ? '' : server.authorName(m)} onsave={() => save(a)} />
        {:else}
          <a class="file" href={server.fileUrl(a.hash)} download={a.name} rel="noopener noreferrer" onclick={(e) => { if (desktop) { e.preventDefault(); save(a) } }}><Icon name="file" size={22} /><span>{a.name}<small class="faint">{size(a.size)}</small></span><Icon name="download" size={18} /></a>
        {/if}
      {/each}
    </div>
  {/if}
  {#if saved}<div class="faint small">{saved}</div>{/if}
  {#if viewing}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="viewer" onclick={() => (viewing = null)}>
      <img src={server.fileUrl(viewing.hash)} alt={viewing.name} />
      <div class="vbar" onclick={(e) => e.stopPropagation()}>
        <span class="vname">{viewing.name}</span>
        <button class="btn" onclick={() => viewing && save(viewing)}><Icon name="download" size={16} /> Download</button>
        <button class="btn" onclick={() => (viewing = null)}>Close</button>
      </div>
    </div>
  {/if}
  {#if m.reactions.length}
    <div class="reacts">
      {#each m.reactions as r (r.emoji)}
        {@const h = emojiHash(r.emoji)}
        <button class="react" class:mine={r.tokens.includes(server.token)} onclick={() => react(r.emoji)}
          title={r.tokens.map((t) => server.displayName(t)).join(', ')}>
          {#if isMothReaction(r.emoji)}<MothReaction e={r.emoji} />{:else if h}<img src={server.fileUrl(h)} alt={r.emoji} />{:else}<span>{r.emoji}</span>{/if} {r.count}
        </button>
      {/each}
    </div>
  {/if}
  {#if m.thread?.count && !inThread}
    <button class="threadlink" onclick={() => app.openThread(server, m.channel_id, m.id)}><Icon name="thread" size={14} /> {m.thread.count} {m.thread.count === 1 ? 'reply' : 'replies'} <span class="faint">· {ago(m.thread.last_at)}</span></button>
  {/if}
  {#if err}<div class="error-text">{err}</div>{/if}
  {#if m.pending === 'failed'}
    <div class="notsent"><Icon name="alert" size={14} /> Not sent.{#if m.failReason}{' '}{m.failReason}{/if}
      {#if m.failCode !== 'automod'}<button class="lnk" onclick={() => server.retry(m)}>Retry</button><span class="faint">/</span>{/if}<button class="lnk" onclick={() => server.discard(m)}>Delete</button></div>
  {/if}
  {#if !m.pending}
  <div class="tools">
    {#if server.can(P.REACT, m.channel_id)}<button bind:this={emojiBtn} class="icon-btn" title="Add reaction" onclick={() => (picking = !picking)}><Icon name="smile" size={18} /></button>{/if}
    <button class="icon-btn" title="Reply" onclick={() => onreply(m)}><Icon name="reply" size={18} /></button>
    {#if !m.thread_id && !inThread}<button class="icon-btn" title="Reply in a thread" onclick={() => app.openThread(server, m.channel_id, m.id)}><Icon name="thread" size={18} /></button>{/if}
    {#if mine}<button class="icon-btn" title="Edit" onclick={() => onedit(m)}><Icon name="edit" size={18} /></button>{/if}
    {#if server.can(P.MANAGE_MESSAGES, m.channel_id)}<button class="icon-btn" title={m.pinned ? 'Unpin' : 'Pin to channel'} onclick={pin}><Icon name="pin" size={18} /></button>{/if}
    {#if m.id > 0}{@const saved = server.savedIds.includes(m.id)}<button class="icon-btn" class:on={saved} title={saved ? 'Remove from saved' : 'Save message'} aria-pressed={saved} onclick={() => server.toggleSaved(m.id, !saved).catch(() => {})}><Icon name="bookmark" size={18} /></button>{/if}
    {#if !mine && m.id > 0}<button class="icon-btn" title="Report to moderators" onclick={() => (reporting = true)}><Icon name="flag" size={18} /></button>{/if}
    {#if canDelete}<button class="icon-btn del" title="Delete" onclick={del}><Icon name="trash" size={18} /></button>{/if}
    {#if picking}<EmojiPicker {server} anchor={emojiBtn} onpick={react} onclose={() => (picking = false)} />{/if}
  </div>
  {/if}
</div>
{#if reporting}<ReportDialog {server} {m} onclose={() => (reporting = false)} />{/if}

<style>
  .hist { max-width: 520px; margin: 4px 0; padding: 8px 10px; background: var(--db-surface); border-radius: var(--db-radius); font-size: 0.8438rem; display: grid; gap: 6px; }
  .hh { display: flex; justify-content: space-between; align-items: center; }
  .hv div { white-space: pre-wrap; color: var(--db-text-2); }
  button.edited { border: 0; background: none; padding: 0; font: inherit; font-size: inherit; cursor: pointer; }
  .pinned { display: inline-flex; vertical-align: -2px; margin-left: 4px; }
  :global(.msg.flash) { background: var(--db-accent-soft) !important; transition: background 1.2s ease; }
  .msg { position: relative; padding: 1px 16px 1px 72px; }
  .msg:hover { background: rgba(255, 255, 255, 0.025); }
  .msg.mention { background: var(--db-mention); box-shadow: inset 3px 0 var(--db-highlight); }
  .body { white-space: pre-wrap; overflow-wrap: anywhere; }
  .edited { font-size: 0.6875rem; margin-left: 4px; }
  .sigwarn { display: inline-flex; align-items: center; gap: 3px; margin-left: 6px; font-size: 0.6875rem; font-weight: 600; color: var(--db-warn); vertical-align: middle; cursor: help; }
  .atts { display: flex; flex-wrap: wrap; gap: 8px; margin: 6px 0 2px; }
  .atts img { max-width: min(420px, 100%); max-height: 320px; border-radius: var(--db-radius); display: block; }
  .file { display: flex; align-items: center; gap: 10px; padding: 10px 12px; background: var(--db-surface-2); border: 1px solid var(--db-border); border-radius: var(--db-radius); color: var(--db-text); text-decoration: none; min-width: 240px; }
  .file span { flex: 1; display: flex; flex-direction: column; line-height: 1.2; }
  .file small { font-size: 0.75rem; }
  .reacts { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 4px; }
  .react { display: inline-flex; align-items: center; gap: 4px; padding: 0 7px; border-radius: var(--db-radius-sm); border: 1px solid var(--db-border); background: var(--db-surface-2); font-size: 0.8125rem; }
  .react.mine { border-color: var(--db-accent); background: var(--db-accent-soft); }
  .react img { width: 18px; height: 18px; object-fit: contain; }
  .tools { position: absolute; right: 16px; top: -14px; display: flex; visibility: hidden; opacity: 0; background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 2px;
    transition: opacity var(--db-dur-fast) var(--db-ease), visibility 0s linear var(--db-dur-fast); }
  /* Appears after a short hover delay (not while the pointer just passes over during scroll), and on keyboard focus. */
  .msg:hover .tools, .msg:focus-within .tools, .tools:has(:global(.picker)) { visibility: visible; opacity: 1; transition-delay: 200ms, 0s; }
  .del:hover { color: var(--db-danger); }
  .msg.pending { opacity: 0.6; }
  .msg.failed .body { color: var(--db-text-3); }
  .notsent { display: flex; align-items: center; gap: 6px; font-size: 0.8125rem; color: var(--db-danger); }
  .lnk { border: 0; background: none; padding: 0; color: var(--db-danger); text-decoration: underline; font-size: 0.8125rem; }
  .viewer { position: fixed; inset: 0; z-index: 90; background: rgba(0, 0, 0, 0.82); display: grid; place-items: center; padding: 48px 24px 72px; }
  .viewer img { max-width: 100%; max-height: 100%; object-fit: contain; border-radius: 6px; }
  .vbar { position: fixed; bottom: 18px; left: 50%; transform: translateX(-50%); display: flex; gap: 10px; align-items: center; background: var(--db-surface); padding: 8px 12px; border-radius: 10px; }
  .vname { max-width: 40vw; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .media { margin: 0; max-width: min(480px, 100%); border-radius: var(--db-radius); background: var(--db-surface-2); border: 1px solid var(--db-border); overflow: hidden; }
  .media video { display: block; width: 100%; max-height: 360px; background: #000; }
  .media figcaption { display: flex; align-items: center; gap: 8px; padding: 6px 10px; font-size: 0.8125rem; }
  .media figcaption span { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .media.audio { min-width: 300px; }
  .media audio { display: block; width: 100%; padding: 0 8px 8px; box-sizing: border-box; }
  .lnk.dl { display: inline-flex; align-items: center; gap: 4px; color: var(--db-text-2); text-decoration: none; }
  .threadlink { display: inline-flex; align-items: center; gap: 5px; margin-top: 3px; padding: 2px 8px; border: 1px solid var(--db-border); border-radius: var(--db-radius-sm); background: var(--db-surface-2); color: var(--db-info, var(--db-text)); font-size: 0.8125rem; font-weight: 600; cursor: pointer; }
  .threadlink:hover { border-color: var(--db-accent); }
  .icon-btn.on { color: var(--db-accent); }
</style>
