<script lang="ts">
  import MothReaction from './MothReaction.svelte'
  import VoiceRecorder from './VoiceRecorder.svelte'
  import { VOICE_NAME } from '../lib/voicemsg'
  import { isMothReaction } from '../lib/mothreact'
  import { Stick } from '../lib/stickscroll'
  import Explain from './Explain.svelte'
  import { fmtTime } from '../lib/time'
  import { tick } from 'svelte'
  import { app } from '../lib/state/app.svelte'
  import type { DmMessage } from '../lib/dm/dm.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import FriendAvatar from './FriendAvatar.svelte'
  import DmAttachment from './DmAttachment.svelte'
  import { MAX_FILES } from '../lib/dm/attach'
  import Markdown from './Markdown.svelte'
  import EmojiPicker from './EmojiPicker.svelte'
  import { parseMarkdown, type MdNode } from '../lib/markdown'
  import GroupMembers from './GroupMembers.svelte'

  // `friend` is a friend's account, or 'g:<id>' for a group DM.
  let { friend }: { friend: string } = $props()
  let dm = $derived(app.dm)
  let gid = $derived(friend.startsWith('g:') ? friend.slice(2) : '')
  let g = $derived(gid ? dm?.groups[gid] : undefined)
  let f = $derived(gid ? undefined : dm?.friends[friend])
  let title = $derived(g ? g.name : f?.name ?? '')
  let showMembers = $state(false)
  let list = $derived(dm?.messages[friend] ?? [])
  let text = $state('')
  let err = $state('')
  let scroller: HTMLDivElement | undefined = $state()
  let me = $derived(dm?.token ?? '')

  // Stick to the newest message while content (pictures, files) loads; see ChatView.
  const sticky = new Stick(() => scroller)
  let inner: HTMLDivElement | undefined = $state()
  const pin = sticky.pin
  $effect(() => { friend; sticky.reset() })
  $effect(() => { list.length; friend; if (gid) dm?.markGroupRead(gid); else dm?.markRead(friend); tick().then(pin) })
  $effect(() => {
    if (!inner || !scroller) return
    return sticky.observe(inner, scroller)
  })
  function onScroll() { sticky.update() }

  let showSafety = $state(false)
  let verified = $derived(!!dm && !!f && dm.isVerified(friend))
  let replyTo = $state<DmMessage | null>(null)
  let editing = $state<string | null>(null)
  let editText = $state('')
  const byId = (id?: string) => (id ? list.find((x) => x.id === id) : undefined)
  async function saveEdit(m: DmMessage) {
    const t = editText.trim()
    editing = null
    if (!t || !dm) return
    try { if (gid) await dm.groupAction(gid, m.id, { edit: t }); else await dm.editMessage(friend, m.id, t) } catch (e: any) { err = e?.message ?? 'Could not edit.' }
  }
  async function del(m: DmMessage) {
    if (!dm || !confirm(gid ? 'Delete this message for everyone in the group?' : 'Delete this message for both of you?')) return
    try { if (gid) await dm.groupAction(gid, m.id, { del: true }); else await dm.deleteMessage(friend, m.id) } catch (e: any) { err = e?.message ?? 'Could not delete.' }
  }
  let pending = $state<File[]>([])
  let recording = $state(false)
  /** Voice message: encrypted and sent like a file, marked kind 'voice' inside the encrypted message. */
  async function sendVoice(wav: Uint8Array) {
    if (!dm) return
    err = ''; busy = true
    const out = [{ name: VOICE_NAME, mime: 'audio/wav', bytes: wav, kind: 'voice' as const }]
    try { if (gid) await dm.sendGroupFiles(gid, out); else await dm.sendFiles(friend, out) }
    catch (e: any) { err = 'Voice message not sent: ' + (e?.message ?? e?.msg ?? 'error') }
    busy = false
  }
  let busy = $state(false)
  let picker: HTMLInputElement | undefined = $state()
  let dragging = $state(false)
  function addFiles(list: FileList | File[] | null | undefined) {
    const add = [...(list ?? [])]
    if (!add.length) return
    pending = [...pending, ...add].slice(0, MAX_FILES)
    if (add.length + pending.length > MAX_FILES) err = `At most ${MAX_FILES} files at a time.`
  }
  async function send() {
    const t = text.trim()
    if ((!t && !pending.length) || !dm || busy) return
    err = ''
    if (pending.length) {
      busy = true
      const files = pending
      try {
        const out = await Promise.all(files.map(async (f) => ({ name: f.name || 'file', mime: f.type || 'application/octet-stream', bytes: new Uint8Array(await f.arrayBuffer()) })))
        if (gid) await dm.sendGroupFiles(gid, out, t)
        else await dm.sendFiles(friend, out, t)
        pending = []; text = ''
      } catch (e: any) { err = e?.message ?? e?.msg ?? 'Could not send the files.' }
      busy = false
      return
    }
    text = ''
    const r = replyTo?.id
    replyTo = null
    try { if (gid) await dm.sendGroup(gid, t, r); else await dm.send(friend, t, r) } catch (e: any) { err = e?.message ?? 'Could not send.'; text = t }
  }
  const time = (t: number) => fmtTime(t)
  const day = (t: number) => new Date(t).toLocaleDateString([], { weekday: 'long', month: 'long', day: 'numeric' })
  function status(m: DmMessage) {
    if (m.from !== me) return ''
    if (m.status === 'failed') return 'Could not be delivered'
    if (m.status === 'queued' || !m.delivered) return 'Waiting to send…'
    if (gid) return m.routes && m.delivered < m.routes ? `Delivered to ${m.delivered} of ${m.routes} people` : 'Delivered to everyone'
    return m.routes && m.delivered < m.routes ? `Delivered to ${m.delivered} of ${m.routes} inboxes` : 'Delivered'
  }
  // Same formatting as channels (bold, code, spoilers, links); parsed once per message version.
  const mdCache = new Map<string, MdNode[]>()
  function md(m: DmMessage) {
    const k = m.id + ':' + (m.edited ?? 0)
    let n = mdCache.get(k)
    if (!n) { n = parseMarkdown(m.text); mdCache.set(k, n) }
    return n
  }
  const myName = $derived(app.myProfile?.main?.name || app.servers.find((s) => s.token === me)?.profiles[me]?.name || 'You')
  const name = (tok: string) => (tok === me ? myName : g ? g.members.find((x) => x.account === tok)?.name ?? dm?.friends[tok]?.name ?? 'Someone' : f?.name ?? '?')
  let picking = $state(false)
  let emojiBtn = $state<HTMLButtonElement | null>(null)
  let ta: HTMLTextAreaElement | undefined = $state()
  function insertEmoji(e: string) { text = (text && !text.endsWith(' ') ? text + ' ' : text) + e + ' '; picking = false; ta?.focus() }
  let reactFor = $state<string | null>(null)
  let reactAnchor = $state<HTMLButtonElement | null>(null)
  async function react(m: DmMessage, e: string) {
    try { if (gid) await dm?.groupAction(gid, m.id, { emoji: e }); else await dm?.react(friend, m.id, e) } catch (x: any) { err = x?.message ?? 'Could not react.' }
  }
</script>

{#if !f && !g}
  <div class="pad muted">This conversation is gone.</div>
{:else}
  <header class="top">
    {#if g}
      <span class="gicon"><Icon name="users" size={16} /></span>
      <h1>{g.name}</h1>
      <span class="e2e static"><Icon name="lock" size={14} /> End-to-end encrypted</span><Explain topic="groups" />
      <div class="grow"></div>
      <button class="btn small" class:on={showMembers} onclick={() => (showMembers = !showMembers)}><Icon name="users" size={14} /> {g.members.length} people</button>
    {:else if f}
    <FriendAvatar account={f.account} name={f.name} size={28} />
    <h1>{f.name}</h1>
    <button class="e2e" onclick={() => (showSafety = !showSafety)} title="Only you and {f.name} can read these messages. Click to verify.">
      <Icon name={verified ? 'check' : 'lock'} size={14} /> {verified ? 'Verified' : 'End-to-end encrypted'}</button><Explain topic="e2ee" />
    <div class="grow"></div>
    {/if}
  </header>
  {#if g && showMembers}<GroupMembers group={g} onclose={() => (showMembers = false)} />{/if}
  {#if showSafety && f}
    <div class="safety">
      <p><b>Safety number with {f.name}</b> <Explain topic="safety" /></p>
      <code class="num">{dm?.safety(friend) ?? 'Not available yet'}</code>
      <p class="faint small">Compare this number with {f.name} in person or on a call. If both of you see the same digits, nobody can read along. If it ever changes, {f.name} has a new device or someone is in the middle: check again.</p>
      <label class="check"><input type="checkbox" checked={verified} onchange={(e) => dm?.setVerified(friend, (e.target as HTMLInputElement).checked)} /> <span>We compared it and it matches</span></label>
    </div>
  {/if}
  <div class="scroll" bind:this={scroller} onscroll={onScroll}>
    <div bind:this={inner}>
    <div class="start">
      <h2>{title}</h2>
      <p class="muted">{g ? 'This is the start of the group. Messages are end-to-end encrypted for each person in it and carried by mailboxes on your servers, which can\'t read them.' : 'This is the start of your direct messages. They are end-to-end encrypted and carried by mailboxes on your servers, which can\'t read them.'}</p>
    </div>
    {#each list as m, i (m.id)}
      {@const prev = list[i - 1]}
      {@const newDay = !prev || day(prev.ts) !== day(m.ts)}
      {@const cont = !newDay && !m.reply_to && prev.from === m.from && m.ts - prev.ts < 5 * 60_000}
      {#if newDay}<div class="day"><span>{day(m.ts)}</span></div>{/if}
      {#if !m.from}<div class="sys faint"><Icon name="users" size={13} /> {m.text}</div>{:else}
      <div class="msg" class:cont class:mine={m.from === me} data-mid={m.id}>
        {#if !cont}
          {#if m.reply_to}{@const r = byId(m.reply_to)}<div class="reply faint"><Icon name="reply" size={12} /> {#if r}<b>{name(r.from)}</b> <span class="snip">{r.text.slice(0, 100) || 'a file'}</span>{:else}<i>Earlier message</i>{/if}</div>{/if}
          <span class="av"><FriendAvatar account={m.from} name={name(m.from)} size={app.settings.compact ? 28 : 40} /></span>
          <div class="meta"><b>{name(m.from)}</b> <time class="faint">{time(m.ts)}</time></div>
        {/if}
        {#if editing === m.id}
          <textarea class="input edit" rows="2" bind:value={editText} onkeydown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); saveEdit(m) } else if (e.key === 'Escape') editing = null }}></textarea>
          <div class="faint small">Enter to save · Esc to cancel</div>
        {:else if m.text}<div class="text"><Markdown nodes={md(m)} />{#if m.edited}<span class="faint small ed" title={new Date(m.edited).toLocaleString()}>(edited)</span>{/if}</div>{/if}
        {#each m.att ?? [] as a (a.sha + a.blob.id)}<DmAttachment {a} account={friend} msgId={m.id} from={m.from === me ? "" : name(m.from)} />{/each}
        {#if m.reactions && Object.keys(m.reactions).length}
          <div class="reacts">
            {#each Object.entries(m.reactions) as [e, who] (e)}
              <button class="react" class:on={who.includes(me)} title={who.map(name).join(', ')} onclick={() => react(m, e)}>{#if isMothReaction(e)}<MothReaction {e} />{:else}<span>{e}</span>{/if} {who.length}</button>
            {/each}
          </div>
        {/if}
        <div class="tools">
          <button class="icon-btn" title="Add reaction" onclick={(e) => { reactFor = reactFor === m.id ? null : m.id; reactAnchor = e.currentTarget as HTMLButtonElement }}><Icon name="smile" size={16} /></button>
          <button class="icon-btn" title="Reply" onclick={() => (replyTo = m)}><Icon name="reply" size={16} /></button>
          {#if m.from === me && m.text}<button class="icon-btn" title="Edit" onclick={() => { editing = m.id; editText = m.text }}><Icon name="edit" size={16} /></button>{/if}
          {#if m.from === me}<button class="icon-btn del" title="Delete" onclick={() => del(m)}><Icon name="trash" size={16} /></button>{/if}
          {#if reactFor === m.id}<EmojiPicker anchor={reactAnchor} onpick={(e) => { reactFor = null; react(m, e) }} onclose={() => (reactFor = null)} />{/if}
        </div>
        {#if status(m) && (i === list.length - 1 || m.status !== 'sent' || (m.routes ?? 0) > (m.delivered ?? 0))}<div class="st faint" class:warn={m.status !== 'sent'}>{status(m)}</div>{/if}
      </div>
      {/if}
    {/each}
    </div>
  </div>
  <form class="composer" class:drag={dragging} onsubmit={(e) => { e.preventDefault(); send() }}
    ondragover={(e) => { if (e.dataTransfer?.types.includes('Files')) { e.preventDefault(); dragging = true } }}
    ondragleave={() => (dragging = false)}
    ondrop={(e) => { e.preventDefault(); dragging = false; addFiles(e.dataTransfer?.files) }}>
    {#if err}<div class="error-text">{err}</div>{/if}
    {#if replyTo}
      <div class="replying"><Icon name="reply" size={14} /> Replying to <b>{name(replyTo.from)}</b><span class="faint snip">{replyTo.text.slice(0, 80)}</span><button type="button" class="icon-btn" title="Cancel reply" onclick={() => (replyTo = null)}><Icon name="x" size={14} /></button></div>
    {/if}
    {#if pending.length}
      <div class="pending">
        {#each pending as p, i}<span class="chip"><Icon name="file" size={14} /> {p.name}<button type="button" class="x" title="Remove" onclick={() => (pending = pending.filter((_, j) => j !== i))}><Icon name="x" size={12} /></button></span>{/each}
        <span class="faint small"><Icon name="lock" size={12} /> Encrypted before upload</span>
      </div>
    {/if}
    {#if recording}
    <VoiceRecorder onsend={(w) => sendVoice(w)} onclose={() => { recording = false; queueMicrotask(() => ta?.focus()) }} />
    {:else}
    <div class="box">
      <input type="file" multiple hidden bind:this={picker} onchange={(e) => { addFiles((e.target as HTMLInputElement).files); (e.target as HTMLInputElement).value = '' }} />
      <button class="icon-btn" type="button" title="Attach files" onclick={() => picker?.click()} disabled={busy}><Icon name="paperclip" size={18} /></button>
      <textarea rows="1" bind:this={ta} bind:value={text} placeholder={busy ? 'Encrypting and uploading…' : `Message ${title}`}
        onpaste={(e) => { if (e.clipboardData?.files.length) { e.preventDefault(); addFiles(e.clipboardData.files) } }}
        onkeydown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); send() } }}></textarea>
      <button bind:this={emojiBtn} class="icon-btn" type="button" title="Emoji" onclick={() => (picking = !picking)}><Icon name="smile" size={18} /></button>
      {#if picking}<EmojiPicker anchor={emojiBtn} onpick={insertEmoji} onclose={() => (picking = false)} />{/if}
      {#if !text.trim() && !pending.length}<button class="icon-btn" type="button" title="Record a voice message" disabled={busy} onclick={() => (recording = true)}><Icon name="mic" size={18} /></button>{/if}
      <button class="icon-btn" title="Send" type="submit"><Icon name="send" size={18} /></button>
    </div>
    {/if}
  </form>
{/if}

<style>
  .composer.drag .box { outline: 2px dashed var(--db-accent); outline-offset: 2px; }
  .pending { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; margin-bottom: 6px; }
  .chip { display: inline-flex; align-items: center; gap: 5px; padding: 3px 4px 3px 8px; border-radius: 999px; background: var(--db-surface-2); font-size: 0.8125rem; max-width: 240px; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .chip .x { border: 0; background: none; color: inherit; padding: 2px; display: grid; place-items: center; cursor: pointer; }
  .small { font-size: 0.75rem; }
  .pad { padding: 24px; }
  .top { height: 48px; flex: none; display: flex; align-items: center; gap: 10px; padding: 0 16px; border-bottom: 1px solid var(--db-border); }
  .av { width: 28px; height: 28px; display: grid; place-items: center; border-radius: var(--db-shape-avatar); background: var(--db-surface-3); font: 600 0.75rem var(--db-font-name); }
  h1 { font: 600 1.0625rem var(--db-font-display); margin: 0; }
  .e2e { display: inline-flex; align-items: center; gap: 5px; font-size: 0.75rem; color: var(--db-ok); padding: 2px 0 2px 10px; border: 0; border-left: 1px solid var(--db-border); background: none; cursor: pointer; }
  .e2e:hover { text-decoration: underline; }
  .safety { padding: 12px 16px; border-bottom: 1px solid var(--db-border); background: var(--db-surface); }
  .safety p { margin: 0 0 6px; }
  .num { display: inline-block; font: 600 1.0625rem var(--db-font-mono); letter-spacing: 0.06em; padding: 6px 10px; border-radius: var(--db-radius); background: var(--db-surface-2); margin-bottom: 6px; }
  .grow { flex: 1; }
  .scroll { flex: 1; overflow-y: auto; overflow-anchor: none; padding: 8px 0 10px; }
  .start { padding: 16px; }
  .start h2 { margin: 8px 0 4px; font: 600 1.5rem var(--db-font-display); }
  .start p { margin: 0; max-width: 620px; }
  .day { display: flex; align-items: center; gap: 10px; margin: 14px 16px 4px; color: var(--db-text-3); font-size: 0.75rem; }
  .day::before, .day::after { content: ''; flex: 1; height: 1px; background: var(--db-border); }
  /* Same layout as channel messages: picture on the left, name + time, follow-ups indented. */
  .msg { position: relative; padding: 1px 16px 1px 72px; margin-top: 8px; min-height: 22px; }
  .msg:not(.cont) { min-height: 44px; }
  .msg.cont { margin-top: 0; }
  .msg:hover { background: rgba(255, 255, 255, 0.025); }
  .av { position: absolute; left: 16px; top: 3px; z-index: 1; }
  .msg:has(> .reply) .av { top: 24px; }
  :global(html[data-compact]) .msg { padding-left: 56px; margin-top: 3px; }
  :global(html[data-compact]) .msg:not(.cont) { min-height: 30px; }
  :global(html[data-compact]) .msg.cont { margin-top: 0; }
  .tools { position: absolute; right: 16px; top: -14px; display: flex; visibility: hidden; opacity: 0; gap: 2px; background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 2px;
    transition: opacity var(--db-dur-fast) var(--db-ease), visibility 0s linear var(--db-dur-fast); }
  .msg:hover .tools, .msg:focus-within .tools, .tools:has(:global(.picker)) { visibility: visible; opacity: 1; transition-delay: 200ms, 0s; }
  .del:hover { color: var(--db-danger); }
  .reply { font-size: 0.7812rem; display: flex; gap: 5px; align-items: center; overflow: hidden; white-space: nowrap; margin-bottom: 2px; }
  .reply .snip { overflow: hidden; text-overflow: ellipsis; }
  .reacts { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 4px; }
  .react { display: inline-flex; align-items: center; gap: 4px; padding: 0 7px; border-radius: var(--db-radius-sm); border: 1px solid var(--db-border); background: var(--db-surface-2); color: var(--db-text); font-size: 0.8125rem; cursor: pointer; }
  .react.on { border-color: var(--db-accent); background: var(--db-accent-soft); }
  .edit { width: 100%; resize: vertical; }
  .ed { margin-left: 5px; }
  .replying { display: flex; align-items: center; gap: 6px; font-size: 0.8125rem; margin-bottom: 6px; }
  .replying .snip { flex: 1; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .meta b { font: 600 0.9375rem var(--db-font-name); }
  .meta time { font-size: 0.75rem; margin-left: 6px; }
  .text { white-space: pre-wrap; overflow-wrap: anywhere; }
  .text a { color: var(--db-info); }
  .st { font-size: 0.7188rem; }
  .st.warn { color: var(--db-warn); }
  .composer { padding: 0 16px 16px; }
  .box { display: flex; align-items: flex-end; gap: 6px; background: var(--db-surface-2); border-radius: var(--db-radius); padding: 6px 6px 6px 12px; }
  textarea { flex: 1; border: 0; background: none; resize: none; outline: none; color: var(--db-text); font: inherit; padding: 6px 0; max-height: 200px; }
  .gicon { width: 28px; height: 28px; display: grid; place-items: center; border-radius: var(--db-shape-avatar); background: var(--db-surface-3); color: var(--db-text-2); }
  .e2e.static { cursor: default; }
  .e2e.static:hover { text-decoration: none; }
  .sys { display: flex; align-items: center; justify-content: center; gap: 6px; font-size: 0.8125rem; margin: 10px 16px; }
  .btn.on { background: var(--db-active); }
</style>
