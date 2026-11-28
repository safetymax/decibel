<script lang="ts">
  // Desktop app: choose what to share (screens / windows with thumbnails) and the quality.
  // Under Wayland the system's own picker asks after "Share", so only the quality is chosen here.
  import { onDestroy } from 'svelte'
  import { app } from '../lib/state/app.svelte'
  import { voice } from '../lib/voice/voice.svelte'
  import { QUALITIES, type Quality } from '../lib/voice/screen-engine'
  import { listAudioApps, listSources, thumbUrl, type AudioApp, type ShareSource, type SourceInfo } from '../lib/voice/share-native'
  import Icon from '../lib/icons/Icon.svelte'
  import { screen } from '../lib/voice/screen.svelte'

  let { onpick, onclose }: { onpick: (q: Quality, s?: ShareSource, soundApp?: string | null) => void; onclose: () => void } = $props()
  // With sound (Windows): the system's share dialog picks the source, because it can capture the sound.
  let withSound = $derived(screen.canSound && screen.sound && !screen.soundApps)
  // With sound (Linux app): the sound of one app the sharer picks here (PipeWire). Not the whole computer:
  // that would send the voice chat back to everyone.
  let soundApps = $state<AudioApp[]>([])
  let soundApp = $state<string>('')
  let appsLoading = $state(false)
  async function loadApps() {
    appsLoading = true
    soundApps = (await listAudioApps()).apps
    if (soundApp && !soundApps.some((a) => a.key === soundApp)) soundApp = ''
    if (!soundApp && soundApps.length === 1) soundApp = soundApps[0].key
    appsLoading = false
  }
  $effect(() => { if (screen.soundApps && screen.sound) loadApps() })

  let portal = $state(false)
  let loading = $state(true)
  let error = $state('')
  let items = $state<(SourceInfo & { url: string })[]>([])
  let tab = $state<'screen' | 'window'>('screen')
  let chosen = $state<ShareSource | null>(null)
  let q = $state<Quality>('1080p30')

  function free() { for (const i of items) if (i.url) URL.revokeObjectURL(i.url) }
  async function load() {
    loading = true
    error = ''
    try {
      const r = await listSources(true)
      portal = r.portal
      free()
      items = r.sources.map((s) => ({ ...s, url: thumbUrl(s.thumb) }))
      if (!items.some((i) => i.source.kind === 'screen') && items.length) tab = 'window'
      if (chosen && !items.some((i) => same(i.source, chosen!))) chosen = null
    } catch (e) { error = 'Decibel could not list your screens and windows: ' + e }
    loading = false
  }
  load()
  onDestroy(free)

  const same = (a: ShareSource, b: ShareSource) => a.kind === b.kind && (a as any).id === (b as any).id
  let shown = $derived(items.filter((i) => i.source.kind === tab))
  let max = $derived(voice.server?.screenMaxKbps ?? 8000)

  function share() {
    if (withSound) { onpick(q); return }
    const src: ShareSource | null = portal ? { kind: 'portal' } : chosen
    if (src) onpick(q, src, screen.soundApps && screen.sound && soundApp ? soundApp : null)
  }
  function onkey(e: KeyboardEvent) { if (e.key === 'Escape') onclose() }
</script>

<svelte:window onkeydown={onkey} />
<div class="overlay" role="presentation" onclick={(e) => e.target === e.currentTarget && onclose()}>
  <div class="modal picker" role="dialog" aria-modal="true" aria-label="Share your screen" data-testid="share-picker">
    <h2>Share your screen</h2>
    {#if screen.canSound}
      <label class="snd"><input type="checkbox" checked={screen.sound} onchange={(e) => screen.setSound((e.target as HTMLInputElement).checked)} /> <span><b>Share sound</b> <small class="faint">{screen.soundApps ? 'The sound of one app you pick below.' : 'The sound of what you share.'} Your microphone stays separate.</small></span></label>
    {/if}
    <label class="snd"><input type="checkbox" bind:checked={screen.clipsOk} /> <span><b>Let watchers save clips</b> <small class="faint">The last 30 seconds, kept on their computer. Everyone sees when someone does.</small></span></label>
    {#if screen.soundApps && screen.sound}
      <div class="from" data-testid="sound-from">
        <label for="sound-app"><b>Sound from</b></label>
        <select id="sound-app" bind:value={soundApp}>
          <option value="">{soundApps.length ? 'Pick an app' : appsLoading ? 'Looking for apps…' : 'No app is playing sound'}</option>
          {#each soundApps as a (a.key)}<option value={a.key}>{a.name}</option>{/each}
        </select>
        <button class="icon-btn" title="Look again" aria-label="Look again for apps playing sound" onclick={loadApps} disabled={appsLoading}><Icon name="refresh" size={14} /></button>
      </div>
      <p class="faint small">Only apps that play sound right now are listed: start the game or video first. Your microphone and the voice chat are never sent along.</p>
    {/if}
    {#if withSound}
      <p class="muted small">After you press Share, Windows asks what to share. Tick <b>Share system audio</b> (or tab audio) there to send the sound.</p>
    {:else if portal}
      <p class="muted small">After you press Share, your system asks which screen or window to share.</p>
    {:else}
      <div class="tabs" role="tablist">
        <button role="tab" aria-selected={tab === 'screen'} class:on={tab === 'screen'} onclick={() => (tab = 'screen')}><Icon name="screen" size={14} /> Screens</button>
        <button role="tab" aria-selected={tab === 'window'} class:on={tab === 'window'} onclick={() => (tab = 'window')}><Icon name="layers" size={14} /> Windows</button>
        <button class="icon-btn refresh" title="Refresh" aria-label="Refresh" onclick={load} disabled={loading}><Icon name="refresh" size={14} /></button>
      </div>
      {#if error}<p class="error-text">{error}</p>{/if}
      <div class="grid" aria-busy={loading}>
        {#if loading && !items.length}<p class="faint">Looking for screens and windows…</p>
        {:else if !shown.length}<p class="faint">{tab === 'screen' ? 'No screens found.' : 'No windows found.'}</p>{/if}
        {#each shown as it (it.source.kind + ':' + (it.source as any).id)}
          <button class="src" class:on={chosen && same(chosen, it.source)} onclick={() => (chosen = it.source)} ondblclick={() => { chosen = it.source; share() }} title={it.title}>
            <span class="thumb">{#if it.url}<img src={it.url} alt="" />{:else}<Icon name={tab === 'screen' ? 'screen' : 'layers'} size={24} />{/if}</span>
            <span class="t">{it.title}</span>
          </button>
        {/each}
        {#if app.debugOpen}
          <button class="src" class:on={chosen?.kind === 'test_pattern'} onclick={() => (chosen = { kind: 'test_pattern' })}><span class="thumb"><Icon name="bug" size={24} /></span><span class="t">Test pattern (debug)</span></button>
        {/if}
      </div>
    {/if}
    <fieldset class="qual">
      <legend>Quality</legend>
      {#each QUALITIES as x (x.id)}
        <label class:on={q === x.id}><input type="radio" name="q" value={x.id} bind:group={q} /> <b>{x.label}</b> <small class="faint">{x.hint}{x.kbps > max ? ' This server allows less, so it may look softer.' : ''}</small></label>
      {/each}
    </fieldset>
    <p class="faint small">Nobody gets your stream until they click Live next to your name.{#if !screen.canSound} Sound isn't sent from this app yet.{/if}</p>
    <div class="row">
      <button class="btn ghost" onclick={onclose}>Cancel</button>
      <button class="btn primary" disabled={!withSound && !portal && !chosen} onclick={share} data-testid="share-go">Share</button>
    </div>
  </div>
</div>

<style>
  .picker { width: min(720px, 100%); display: grid; gap: 12px; padding: 20px; max-height: 90vh; overflow-y: auto; }
  h2 { margin: 0; }
  .small { font-size: 0.8125rem; margin: 0; }
  .tabs { display: flex; gap: 2px; align-items: center; }
  .tabs button[role='tab'] { border: 0; background: none; padding: 5px 12px; border-radius: var(--db-radius-sm); color: var(--db-text-2); display: inline-flex; align-items: center; gap: 6px; }
  .tabs button.on { background: var(--db-surface-3); color: var(--db-text); }
  .refresh { margin-left: auto; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 10px; min-height: 120px; max-height: 340px; overflow-y: auto; padding: 2px; }
  .src { display: grid; gap: 6px; padding: 6px; border: 2px solid transparent; border-radius: var(--db-radius); background: var(--db-surface-2); color: var(--db-text); text-align: left; }
  .src:hover { background: var(--db-surface-3); }
  .src.on { border-color: var(--db-accent); }
  .thumb { aspect-ratio: 16 / 9; display: grid; place-items: center; background: var(--db-surface-1, #000); border-radius: var(--db-radius-sm); overflow: hidden; color: var(--db-text-3); }
  .thumb img { width: 100%; height: 100%; object-fit: contain; }
  .t { font-size: 0.8125rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .qual { border: 0; padding: 0; margin: 0; display: grid; gap: 4px; }
  .qual legend { font-weight: 600; margin-bottom: 4px; }
  .qual label { display: flex; gap: 8px; align-items: baseline; padding: 6px 8px; border-radius: var(--db-radius-sm); cursor: pointer; }
  .qual label.on { background: var(--db-surface-2); }
  .row { display: flex; justify-content: flex-end; gap: 8px; }
  .from { display: flex; align-items: center; gap: 8px; margin: 4px 0 2px; }
  .from select { flex: 1; min-width: 0; }
  .snd { display: flex; gap: 8px; align-items: center; margin: 4px 0; cursor: pointer; }
  .snd small { font-size: 0.75rem; }
</style>
