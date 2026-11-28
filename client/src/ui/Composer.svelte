<script lang="ts">
  import { voice } from '../lib/voice/voice.svelte'
  import { matches, parseBinding } from '../lib/voice/gate'
  import { app } from '../lib/state/app.svelte'
  import type { ServerState, Channel } from '../lib/state/server.svelte'
  import type { Message } from '../lib/state/messages'
  import { P } from '../lib/perm'
  import { channelQuery, mentionQuery, suggestChannels, suggestMentions } from '../lib/mentions'
  import { tokenizeChannels, tokenizeMass } from '../lib/markdown'
  import Avatar from './Avatar.svelte'
  import EmojiPicker from './EmojiPicker.svelte'
  import PollDialog from './PollDialog.svelte'
  import VoiceRecorder from './VoiceRecorder.svelte'
  import SendLater from './SendLater.svelte'
  import { whenLabel } from '../lib/sendlater'
  import { VOICE_NAME } from '../lib/voicemsg'
  import Icon from '../lib/icons/Icon.svelte'
  import { untrack } from 'svelte'
  import { getDraft, setDraft } from '../lib/drafts'

  /** thread: replies go into the thread under that message (the thread panel's composer). */
  let { server, channel, replyTo = $bindable(), editing = $bindable(), thread = undefined, typeToFocus = false }: { server: ServerState; channel: Channel; replyTo: Message | null; editing: Message | null; thread?: number; /** typing anywhere in the view writes here (the channel's main box) */ typeToFocus?: boolean } = $props()

  // Type to write (Max 2026-11-27): a printable key pressed while nothing else takes typing goes into
  // the message box, without clicking it first.
  function typeAnywhere(e: KeyboardEvent) {
    if (!typeToFocus || !ta || ta.disabled || e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || e.isComposing) return
    if (e.key.length !== 1) return
    if (voice.status !== 'idle' && voice.settings.inputMode === 'ptt' && matches(parseBinding(voice.settings.pttKey), e)) return // push to talk
    const a = document.activeElement as HTMLElement | null
    if (a && (a.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(a.tagName))) return
    if (a && a !== document.body && (e.key === ' ' || a.closest('[role="menu"], [role="dialog"], .modal'))) return
    if (document.querySelector('[role="dialog"], .modal, [aria-modal="true"]')) return
    e.preventDefault()
    ta.focus()
    const at = ta.value.length
    ta.setRangeText(e.key, at, at, 'end')
    ta.dispatchEvent(new Event('input', { bubbles: true }))
  }
  let text = $state('')
  // Drafts: each channel keeps its own unsent text.
  let draftKey = $derived(`${server.hostPort}:${channel.id}${thread ? ':t' + thread : ''}`)
  let lastKey = ''
  $effect.pre(() => {
    const k = draftKey
    untrack(() => { if (lastKey) setDraft(lastKey, text); text = getDraft(k); lastKey = k; queueMicrotask(() => grow?.()) })
  })
  $effect(() => { const t = text; untrack(() => lastKey && setDraft(lastKey, t)) })
  let files = $state<{ name: string; hash?: string; error?: string; uploading: boolean }[]>([])
  let err = $state('')
  let waitUntil = $state(0)
  let now = $state(Date.now())
  let picking = $state(false)
  let emojiBtn = $state<HTMLButtonElement | null>(null)
  let polling = $state(false)
  let recording = $state(false)
  let later = $state(false)
  let showWaiting = $state(false)
  let waiting = $derived(server.scheduled.filter((m) => m.channel_id === channel.id && (thread ? m.thread_id === thread : !m.thread_id)))
  /** Send later: the server sends the text at that time; the box clears like a normal send. */
  async function scheduleAt(at: number) {
    later = false; err = ''
    const body = tokenizeChannels(canEveryone ? tokenizeMass(text) : text, taggable)
    try { await server.schedule(channel.id, body, at, thread); text = ''; queueMicrotask(grow); showWaiting = true }
    catch (e: any) { err = e?.msg ?? e?.code ?? 'Could not schedule it.' }
  }
  /** Upload the recording, then send it as a message of its own (kind 'voice'). */
  async function sendVoice(wav: Uint8Array) {
    err = ''
    const reply = replyTo
    try {
      const { hash } = await server.upload(new Blob([wav as BlobPart], { type: 'audio/wav' }), 'file', VOICE_NAME)
      replyTo = null
      await server.send(channel.id, '', [{ hash, name: VOICE_NAME, kind: 'voice' }], reply?.id, undefined, thread)
    } catch (e: any) { if (!e?.nonce) err = 'Voice message not sent: ' + (e?.msg ?? e?.message ?? e?.code ?? 'error') }
  }
  let ta: HTMLTextAreaElement | undefined = $state()
  let fileInput: HTMLInputElement | undefined = $state()
  let mq = $state<{ start: number; query: string; chan?: boolean } | null>(null)
  let sel = $state(0)
  let canEveryone = $derived(server.can(P.MENTION_EVERYONE, channel.id))
  // @everyone / @here first (only for people who may use them), then members.
  // '#': channels you can see (text and app channels) become tags.
  let taggable = $derived(server.channels.filter((c) => (c.kind === 'text' || c.kind === 'app') && server.can(P.VIEW, c.id)))
  let suggestions = $derived(mq?.chan ? suggestChannels(mq.query, taggable).map((c) => ({ token: 'ch:' + c.id, name: c.name })) : mq ? [
    ...(canEveryone ? [{ token: 'everyone', name: 'everyone' }, { token: 'here', name: 'here' }].filter((x) => x.name.startsWith(mq!.query.toLowerCase())) : []),
    ...suggestMentions(mq.query, Object.keys(server.members).map((t) => ({ token: t, name: server.displayName(t) }))),
  ].slice(0, 8) : [])
  $effect(() => { mq?.query; sel = 0 })

  function updateMention() {
    if (!ta) { mq = null; return }
    const caret = ta.selectionStart ?? text.length
    const c = channelQuery(text, caret)
    mq = c ? { ...c, chan: true } : mentionQuery(text, caret)
  }
  function pickMention(token: string) {
    if (!mq || !ta) return
    const caret = ta.selectionStart ?? text.length
    const ins = token.startsWith('ch:') ? `<#${token.slice(3)}> ` : `<@${token}> `
    text = text.slice(0, mq.start) + ins + text.slice(caret)
    const pos = mq.start + ins.length
    mq = null
    queueMicrotask(() => { ta?.focus(); ta?.setSelectionRange(pos, pos); grow() })
  }

  let canSend = $derived(server.can(P.SEND, channel.id) && server.status === 'ready')
  let canAttach = $derived(server.can(P.ATTACH, channel.id))
  let timedOut = $derived(server.isTimedOut())
  let wait = $derived(Math.max(0, Math.ceil((waitUntil - now) / 1000)))

  $effect(() => {
    if (!waitUntil) return
    const t = setInterval(() => { now = Date.now(); if (now >= waitUntil) waitUntil = 0 }, 250)
    return () => clearInterval(t)
  })
  $effect(() => { if (editing) { text = editing.body; ta?.focus() } })
  $effect(() => { channel.id; files = []; err = '' }) // text: the channel's draft (above)
  // Tell others we're typing, at most every 4 s, never for edits.
  let lastTyping = 0
  function typed() {
    if (editing || !text.trim() || Date.now() - lastTyping < 4000) return
    lastTyping = Date.now()
    if (app.settings.sendTyping !== false) server.conn.request('typing', { channel_id: channel.id }).catch(() => {})
  }

  function grow() { if (ta) { ta.style.height = 'auto'; ta.style.height = Math.min(ta.scrollHeight, 240) + 'px' } }

  async function addFiles(list: FileList | File[]) {
    for (const f of Array.from(list)) {
      const item = $state({ name: f.name, uploading: true } as { name: string; hash?: string; error?: string; uploading: boolean })
      files.push(item)
      try { item.hash = (await server.upload(f, 'file', f.name)).hash }
      catch (e: any) { item.error = e.msg ?? 'upload failed' }
      item.uploading = false
    }
  }

  async function submit() {
    err = ''
    if (editing) {
      try { await server.editMessage(editing, text); editing = null; text = '' }
      catch (e: any) { err = e.msg ?? e.code }
      return
    }
    const atts = files.filter((f) => f.hash).map((f) => ({ hash: f.hash!, name: f.name }))
    if (!text.trim() && atts.length === 0) return
    if (files.some((f) => f.uploading)) { err = 'Wait for uploads to finish.'; return }
    const body = tokenizeChannels(canEveryone ? tokenizeMass(text) : text, taggable), reply = replyTo, prevFiles = files
    // Optimistic: clear right away; the message shows as pending in the chat.
    text = ''; files = []; replyTo = null; mq = null
    queueMicrotask(grow)
    try {
      await server.send(channel.id, body, atts, reply?.id, undefined, thread)
    } catch (e: any) {
      if (e.retry_ms) {
        // Rate limited: nothing was sent, give the text back.
        waitUntil = Date.now() + e.retry_ms; now = Date.now()
        if (!text) { text = body; files = prevFiles; replyTo = reply; queueMicrotask(grow) }
      }
      // Other failures show on the message itself ("Not sent. Retry / Delete").
    }
  }

  function onKey(e: KeyboardEvent) {
    if (mq && suggestions.length) {
      if (e.key === 'ArrowDown') { e.preventDefault(); sel = (sel + 1) % suggestions.length; return }
      if (e.key === 'ArrowUp') { e.preventDefault(); sel = (sel - 1 + suggestions.length) % suggestions.length; return }
      if (e.key === 'Enter' || e.key === 'Tab') { e.preventDefault(); pickMention(suggestions[sel].token); return }
      if (e.key === 'Escape') { e.preventDefault(); mq = null; return }
    }
    if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); submit() }
    // Discord habits: ↑ in an empty box edits my last message; Esc with nothing to cancel marks read
    if (e.key === 'ArrowUp' && !text && !editing && !files.length) {
      const mine = [...(server.messages[thread ? -thread : channel.id] ?? [])].reverse().find((m) => m.author === server.you.token && m.id > 0 && !m.poll && m.body)
      if (mine) { e.preventDefault(); editing = mine; text = mine.body; queueMicrotask(() => { grow(); ta?.setSelectionRange(text.length, text.length) }) }
      return
    }
    if (e.key === 'Escape' && !text && !replyTo && !editing) { server.markRead(channel.id); return }
    if (e.key === 'Escape') { replyTo = null; if (editing) { editing = null; text = '' } }
  }
  function insert(s: string) { text = (text && !text.endsWith(' ') ? text + ' ' : text) + s + ' '; picking = false; ta?.focus() }
  const placeholder = $derived(timedOut ? 'You are timed out on this server' : !canSend ? 'You can’t send messages here' : thread ? 'Reply in the thread' : `Message #${channel.name}`)
</script>

<svelte:window onkeydown={typeAnywhere} />

<div class="composer" role="group" ondragover={(e) => { if (canAttach) e.preventDefault() }} ondrop={(e) => { e.preventDefault(); if (canAttach && e.dataTransfer?.files) addFiles(e.dataTransfer.files) }}>
  {#if replyTo}<div class="bar">Replying to <b>{server.displayName(replyTo.author)}</b><button class="icon-btn" title="Cancel reply" onclick={() => (replyTo = null)}><Icon name="x" size={16} /></button></div>{/if}
  {#if editing}<div class="bar">Editing a message. Enter saves, Esc cancels.<button class="icon-btn" title="Cancel edit" onclick={() => { editing = null; text = '' }}><Icon name="x" size={16} /></button></div>{/if}
  {#if files.length}
    <div class="files">
      {#each files as f, i}
        <span class="chip" class:bad={f.error}><Icon name={f.uploading ? 'upload' : 'file'} size={14} /> {f.name}{f.error ? `: ${f.error}` : ''}
          <button class="x" title="Remove" onclick={() => files.splice(i, 1)}><Icon name="x" size={12} /></button></span>
      {/each}
    </div>
  {/if}
  {#if mq && suggestions.length}
    <div class="mentions" role="listbox" aria-label={mq.chan ? 'Tag a channel' : 'Mention someone'}>
      {#each suggestions as c, i (c.token)}
        <button role="option" aria-selected={i === sel} class:sel={i === sel} onmousedown={(e) => { e.preventDefault(); pickMention(c.token) }} onmouseenter={() => (sel = i)}>
          {#if c.token.startsWith('ch:')}<span class="mass"><Icon name="hash" size={14} /></span><span>{c.name}</span>
          {:else if c.token === 'everyone' || c.token === 'here'}<span class="mass"><Icon name="users" size={14} /></span><span>@{c.name}</span><small class="faint">{c.token === 'everyone' ? 'Everyone who can see this channel' : 'Everyone online who can see this channel'}</small>
          {:else}<Avatar {server} token={c.token} size={20} /><span>{c.name}</span>{/if}
        </button>
      {/each}
    </div>
  {/if}
  {#if recording}
  <VoiceRecorder onsend={(w) => sendVoice(w)} onclose={() => { recording = false; queueMicrotask(() => ta?.focus()) }} />
  {:else}
  <div class="box" class:disabled={!canSend || timedOut}>
    {#if canAttach && !editing}
      <button class="icon-btn" title="Attach files" disabled={!canSend} onclick={() => fileInput?.click()}><Icon name="paperclip" /></button>
      <input type="file" multiple hidden bind:this={fileInput} onchange={(e) => { const t = e.target as HTMLInputElement; if (t.files) addFiles(t.files); t.value = '' }} />
    {/if}
    <textarea bind:this={ta} bind:value={text} class:empty={!text} rows="1" {placeholder} disabled={!canSend || timedOut} oninput={() => { grow(); updateMention(); typed() }} onkeydown={onKey} onkeyup={(e) => { if (e.key === 'ArrowLeft' || e.key === 'ArrowRight' || e.key === 'Home' || e.key === 'End') updateMention() }} onclick={updateMention} onblur={() => setTimeout(() => (mq = null), 120)}
      onpaste={(e) => { const fs = e.clipboardData?.files; if (fs?.length && canAttach) { e.preventDefault(); addFiles(fs) } }}></textarea>
    <div class="pick">
      {#if !thread}<button class="icon-btn" title="Create a poll" disabled={!canSend} onclick={() => (polling = true)}><Icon name="list" /></button>{/if}
      <button bind:this={emojiBtn} class="icon-btn" title="Emoji" disabled={!canSend} onclick={() => (picking = !picking)}><Icon name="smile" /></button>
      {#if picking}<EmojiPicker {server} anchor={emojiBtn} onpick={insert} onclose={() => (picking = false)} />{/if}
    </div>
    {#if canAttach && !editing && !text.trim() && !files.length}
      <button class="icon-btn" title="Record a voice message" disabled={!canSend || wait > 0} onclick={() => (recording = true)}><Icon name="mic" /></button>
    {/if}
    {#if !editing && text.trim() && !files.length}
      <button class="icon-btn" title="Send later" disabled={!canSend} onclick={() => (later = !later)}><Icon name="clock" /></button>
      {#if later}<SendLater onpick={scheduleAt} onclose={() => (later = false)} />{/if}
    {/if}
    <button class="icon-btn send" title="Send (Enter)" disabled={!canSend || wait > 0} onclick={submit}><Icon name="send" /></button>
  </div>
  {/if}
  {#if waiting.length}
    <div class="waiting">
      <button class="lnk" onclick={() => (showWaiting = !showWaiting)}><Icon name="clock" size={13} /> {waiting.length === 1 ? '1 message' : `${waiting.length} messages`} waiting to be sent</button>
      {#if showWaiting}
        <ul>{#each waiting as m (m.id)}<li><span class="when">{whenLabel(m.send_at)}</span><span class="txt">{m.body}</span><button class="btn small ghost" onclick={() => server.unschedule(m.id)}>Cancel</button></li>{/each}</ul>
      {/if}
    </div>
  {/if}
  {#if server.scheduledNote}<div class="note warn">{server.scheduledNote} <button class="lnk" onclick={() => (server.scheduledNote = '')}>OK</button></div>{/if}
  {#if wait > 0}<div class="note warn">Slow down: you can send again in {wait}s.</div>
  {:else if err}<div class="note error-text">{err}</div>{/if}
</div>

{#if polling}<PollDialog {server} {channel} onclose={() => (polling = false)} />{/if}

<style>
  .composer { position: relative; padding: 0 16px 12px; flex: none; }
  .mentions { position: absolute; left: 16px; right: 16px; bottom: calc(100% - 4px); z-index: 10; background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 4px; box-shadow: var(--db-shadow); display: grid; gap: 1px; max-height: 280px; overflow-y: auto; }
  .mentions button { display: flex; align-items: center; gap: 8px; height: 30px; padding: 0 8px; border: 0; background: none; border-radius: var(--db-radius-sm); text-align: left; color: var(--db-text-2); }
  .mentions button.sel { background: var(--db-active); color: var(--db-text); }
  .mass { width: 20px; height: 20px; display: grid; place-items: center; border-radius: var(--db-shape-avatar); background: var(--db-surface-3); }
  .mentions small { margin-left: auto; font-size: 0.75rem; }
  .mentions span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .bar { display: flex; align-items: center; justify-content: space-between; background: var(--db-surface-2); padding: 4px 4px 4px 12px; border-radius: var(--db-radius) var(--db-radius) 0 0; font-size: 0.8125rem; color: var(--db-text-2); }
  .box { display: flex; align-items: flex-end; gap: 4px; background: var(--db-surface-2); border-radius: var(--db-radius); padding: 6px; }
  .bar + .box, .files + .box { border-top-left-radius: 0; border-top-right-radius: 0; }
  .box.disabled { opacity: 0.6; }
  /* the text box hides its own outline; the whole box shows where typing goes (keyboard users) */
  .box:has(textarea:focus-visible) { box-shadow: 0 0 0 2px color-mix(in srgb, var(--db-accent) 55%, transparent); }
  /* An empty box keeps its placeholder on one line (narrow windows). */
  textarea.empty { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  textarea { flex: 1; resize: none; border: 0; outline: none; background: transparent; padding: 6px 4px; max-height: 240px; line-height: 1.4; }
  .pick { position: relative; }
  .send { color: var(--db-accent); }
  .files { display: flex; flex-wrap: wrap; gap: 6px; padding: 8px; background: var(--db-surface-2); border-radius: var(--db-radius) var(--db-radius) 0 0; border-bottom: 1px solid var(--db-border); }
  .chip { display: inline-flex; align-items: center; gap: 6px; background: var(--db-surface-3); border-radius: 6px; padding: 3px 4px 3px 8px; font-size: 0.8125rem; }
  .chip.bad { color: var(--db-danger); }
  .x { border: 0; background: none; display: grid; place-items: center; padding: 2px; color: var(--db-text-2); }
  .note { font-size: 0.8125rem; padding: 6px 4px 0; }
  .warn { color: var(--db-warn); }
  .waiting { font-size: 0.8125rem; padding: 6px 4px 0; color: var(--db-text-2); }
  .waiting .lnk, .note .lnk { border: 0; background: none; color: inherit; padding: 0; cursor: pointer; display: inline-flex; align-items: center; gap: 5px; text-decoration: underline; text-underline-offset: 2px; }
  .waiting ul { list-style: none; margin: 6px 0 0; padding: 0; display: grid; gap: 4px; }
  .waiting li { display: flex; align-items: center; gap: 10px; background: var(--db-surface-2); border-radius: var(--db-radius-sm); padding: 4px 4px 4px 10px; }
  .when { flex: none; color: var(--db-text); font-variant-numeric: tabular-nums; }
  .txt { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
