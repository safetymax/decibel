<script lang="ts">
  // The soundboard popover in the voice bar: the server's sounds as buttons. Playing sends a short
  // note; everyone in the channel hears it from their own app, at their own soundboard volume.
  import { voice } from '../lib/voice/voice.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import { P } from '../lib/perm'
  let { onclose }: { onclose: () => void } = $props()

  let server = $derived(voice.server)
  let err = $state('')
  let busy = $state<number | null>(null)
  let vol = $state(Math.round((voice.settings.soundboardVolume ?? 0.5) * 100))
  let canManage = $derived(!!server?.can(P.MANAGE_SERVER))

  async function play(id: number) {
    if (!server) return
    err = ''
    busy = id
    try { await server.conn.request('sound.play', { id }) } catch (e: any) { err = e?.msg ?? e?.code ?? 'Could not play the sound.' }
    busy = null
  }
  function saveVol() { voice.settings.soundboardVolume = vol / 100; voice.save() }
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape') onclose() }} />
<div class="board" role="dialog" aria-label="Soundboard">
  <div class="head"><b>Soundboard</b><button class="icon-btn" title="Close" aria-label="Close" onclick={onclose}><Icon name="x" size={16} /></button></div>
  {#if !server?.sounds.length}
    <p class="faint small">No sounds yet.{canManage ? ' Add some in Server settings > Sounds.' : ' Server admins can add some.'}</p>
  {:else}
    <div class="grid">
      {#each server.sounds as s (s.id)}
        <button class="snd" disabled={voice.muted || busy !== null} onclick={() => play(s.id)} title={`${s.name} · ${(s.duration_ms / 1000).toFixed(1)} s`}>{s.name}</button>
      {/each}
    </div>
  {/if}
  {#if voice.muted}<p class="faint small">Unmute yourself to play sounds.</p>{/if}
  {#if err}<p class="err small">{err}</p>{/if}
  <label class="vol small"><span>Sounds for you</span>
    <input type="range" min="0" max="100" step="5" bind:value={vol} onchange={saveVol} aria-label="Soundboard volume for you" />
    <b>{vol === 0 ? 'Off' : vol + '%'}</b></label>
  <p class="faint small note">Everyone in the channel hears a sound from their own app, at their own volume, and can turn sounds off.</p>
</div>

<style>
  .board { position: absolute; bottom: calc(100% + 6px); left: 8px; right: 8px; z-index: 20; background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); box-shadow: var(--db-shadow); padding: 10px 12px; display: grid; gap: 8px; }
  .head { display: flex; align-items: center; justify-content: space-between; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(96px, 1fr)); gap: 6px; max-height: 220px; overflow-y: auto; }
  .snd { padding: 8px 6px; border: 1px solid var(--db-border); border-radius: var(--db-radius); background: var(--db-surface-2); color: var(--db-text); font: 600 0.8125rem var(--db-font); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; cursor: pointer; }
  .snd:hover:not(:disabled) { background: var(--db-surface-3); border-color: var(--db-accent); }
  .snd:disabled { opacity: 0.5; cursor: default; }
  .vol { display: flex; align-items: center; gap: 8px; white-space: nowrap; }
  .vol input { flex: 1; }
  .vol b { min-width: 3em; text-align: right; font-weight: 600; }
  .err { color: var(--db-danger); margin: 0; }
  .small { font-size: 0.8125rem; margin: 0; }
  .note { line-height: 1.35; }
</style>
