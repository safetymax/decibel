<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import type { DmAttachment } from '../lib/dm/dm.svelte'
  import { inlineImage } from '../lib/dm/attach'
  import { saveLocal } from '../lib/net/desktop'
  import Icon from '../lib/icons/Icon.svelte'
  import VoiceNote from './VoiceNote.svelte'
  import ProgramFile from './ProgramFile.svelte'
  import { isProgramFile } from '../lib/filerisk'

  let { a, account, msgId, from = 'the sender' }: { a: DmAttachment; account: string; msgId: string; from?: string } = $props()
  let url = $state('')
  let note = $state('')
  let viewing = $state(false)
  let media = $derived(/^video\/(mp4|webm)$/.test(a.mime) ? 'video' : /^audio\/(mpeg|ogg|wave|wav|webm|mp4|aac|flac)$/.test(a.mime) ? 'audio' : '')
  const size = (n: number) => (n < 1024 ? `${n} B` : n < 1 << 20 ? `${(n / 1024).toFixed(0)} KB` : `${(n / (1 << 20)).toFixed(1)} MB`)

  $effect(() => {
    if (a.state !== 'ready' || !(inlineImage(a.mime) || media)) return
    let u = ''
    app.dm?.fileBytes(a.sha).then((f) => { if (f) url = u = URL.createObjectURL(new Blob([f.bytes as BlobPart], { type: a.mime })) })
    return () => { if (u) URL.revokeObjectURL(u) }
  })
  async function save() {
    note = ''
    const f = await app.dm?.fileBytes(a.sha)
    if (!f) { note = 'Not on this device.'; return }
    try { const p = await saveLocal(a.name, a.mime, f.bytes); note = p ? 'Saved to ' + p : '' } catch (e: any) { note = 'Could not save: ' + (e?.message ?? e) }
  }
</script>

{#if a.kind === 'voice' && a.state === 'ready'}
  <VoiceNote size={a.size} load={async () => (await app.dm?.fileBytes(a.sha))?.bytes ?? null} />
{:else if a.state === 'ready' && url && media === 'video'}
  <figure class="media"><video controls preload="metadata" src={url} aria-label={a.name}><track kind="captions" /></video>
    <figcaption class="faint"><span>{a.name} · {size(a.size)}</span><button class="icon-btn" title="Save" onclick={save}><Icon name="download" size={16} /></button></figcaption></figure>
{:else if a.state === 'ready' && url && media === 'audio'}
  <figure class="media audio"><figcaption><Icon name="speaker" size={16} /><span>{a.name}</span><small class="faint">{size(a.size)}</small><button class="icon-btn" title="Save" onclick={save}><Icon name="download" size={16} /></button></figcaption>
    <audio controls preload="metadata" src={url}></audio></figure>
{:else if a.state === 'ready' && url}
  <button class="img" onclick={() => (viewing = true)} title={a.name}><img src={url} alt={a.name} /></button>
{:else if a.state === 'ready' && isProgramFile(a.name)}
  <ProgramFile name={a.name} size={size(a.size)} {from} onsave={save} />
{:else}
  <div class="file" class:bad={a.state === 'failed'}>
    <Icon name="file" size={22} />
    <span class="nm">{a.name}<small class="faint">{size(a.size)}{#if a.state === 'pending'} · downloading…{:else if a.state === 'failed'} · {a.error ?? 'failed'}{/if}</small></span>
    {#if a.state === 'ready'}<button class="icon-btn" title="Save" onclick={save}><Icon name="download" size={18} /></button>
    {:else if a.state === 'failed' && a.error !== 'expired on the server'}<button class="btn small" onclick={() => { a.state = 'pending'; app.dm?.fetchAttachments(account, msgId) }}>Retry</button>{/if}
  </div>
{/if}
{#if note}<div class="faint small">{note}</div>{/if}
{#if viewing}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="viewer" onclick={() => (viewing = false)}>
    <img src={url} alt={a.name} />
    <div class="vbar" onclick={(e) => e.stopPropagation()}>
      <span class="vname">{a.name}</span>
      <button class="btn" onclick={save}><Icon name="download" size={16} /> Save</button>
      <button class="btn" onclick={() => (viewing = false)}>Close</button>
    </div>
  </div>
{/if}

<style>
  .img { display: block; border: 0; padding: 0; background: none; cursor: zoom-in; margin-top: 4px; }
  .img img { max-width: min(420px, 100%); max-height: 320px; border-radius: 8px; display: block; }
  .file { display: inline-flex; align-items: center; gap: 10px; margin-top: 4px; padding: 10px 12px; border-radius: var(--db-radius); background: var(--db-surface-2); max-width: 420px; }
  .file.bad { border: 1px solid var(--db-danger, #ff6b6b); }
  .nm { display: flex; flex-direction: column; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .nm small { font-size: 0.75rem; }
  .small { font-size: 0.75rem; }
  .viewer { position: fixed; inset: 0; z-index: 90; background: rgba(0, 0, 0, 0.82); display: grid; place-items: center; padding: 48px 24px 72px; }
  .viewer img { max-width: 100%; max-height: 100%; object-fit: contain; border-radius: 6px; }
  .vbar { position: fixed; bottom: 18px; left: 50%; transform: translateX(-50%); display: flex; gap: 10px; align-items: center; background: var(--db-surface); padding: 8px 12px; border-radius: 10px; }
  .vname { max-width: 40vw; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .media { margin: 4px 0; max-width: min(480px, 100%); border-radius: var(--db-radius); background: var(--db-surface-2); border: 1px solid var(--db-border); overflow: hidden; }
  .media video { display: block; width: 100%; max-height: 360px; background: #000; }
  .media figcaption { display: flex; align-items: center; gap: 8px; padding: 6px 10px; font-size: 0.8125rem; }
  .media figcaption span { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .media.audio { min-width: 300px; }
  .media audio { display: block; width: 100%; padding: 0 8px 8px; box-sizing: border-box; }
</style>
