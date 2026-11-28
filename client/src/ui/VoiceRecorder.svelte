<script lang="ts">
  // The recording bar that replaces the composer box while recording a voice message.
  // Shows time, a calm level meter (no blinking), Cancel and Send. Enter sends, Esc cancels.
  import { onMount } from 'svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import { VoiceRecorder } from '../lib/voicerec.svelte'
  import { fmtDur, VOICE_MAX_MS } from '../lib/voicemsg'
  let { onsend, onclose }: { onsend: (wav: Uint8Array, ms: number) => void; onclose: () => void } = $props()
  const rec = new VoiceRecorder()
  let note = $state('')
  // the last 40 levels, right-aligned (newest on the right)
  let bars = $derived(Array.from({ length: 40 }, (_, i) => rec.levels[i - (40 - rec.levels.length)] ?? 0))
  let sendBtn: HTMLButtonElement | undefined = $state()
  function send() {
    const r = rec.stop()
    if (!r) { note = 'Too short. Hold on a little longer.'; setTimeout(onclose, 1200); return }
    onsend(r.wav, r.ms); onclose()
  }
  function cancel() { rec.cancel(); onclose() }
  onMount(() => { rec.start(send).then(() => sendBtn?.focus()); return () => rec.cancel() })
  function key(e: KeyboardEvent) { if (e.key === 'Escape') { e.preventDefault(); cancel() } }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="rec" onkeydown={key} role="group" aria-label="Recording a voice message">
  <button type="button" class="icon-btn" title="Cancel (Esc)" onclick={cancel}><Icon name="trash" size={18} /></button>
  {#if rec.state === 'error'}
    <span class="msg error-text">{rec.err}</span>
  {:else if note}
    <span class="msg faint">{note}</span>
  {:else}
    <span class="dot" class:on={rec.state === 'recording'} aria-hidden="true"></span>
    <span class="time">{fmtDur(rec.ms)}<small class="faint"> / {fmtDur(VOICE_MAX_MS)}</small></span>
    <span class="meter" aria-hidden="true">{#each bars as l, i (i)}<i style:height="{Math.max(8, l * 100)}%"></i>{/each}</span>
    <span class="hint faint">{rec.state === 'starting' ? 'Starting the microphone…' : 'Recording'}</span>
  {/if}
  <button type="button" class="icon-btn send" bind:this={sendBtn} title="Send voice message (Enter)" disabled={rec.state !== 'recording'} onclick={send}><Icon name="send" /></button>
</div>

<style>
  .rec { display: flex; align-items: center; gap: 10px; background: var(--db-surface-2); border-radius: var(--db-radius); padding: 6px; min-height: 44px; box-sizing: border-box; }
  .dot { width: 10px; height: 10px; border-radius: 50%; background: var(--db-text-3); flex: none; }
  .dot.on { background: var(--db-danger); }
  .time { font-variant-numeric: tabular-nums; font-size: 0.875rem; min-width: 76px; }
  .meter { display: flex; align-items: center; gap: 2px; height: 24px; flex: 1; max-width: 240px; }
  .meter i { flex: 1; min-width: 2px; border-radius: 2px; background: var(--db-accent); opacity: .8; transition: height .12s ease-out; }
  .hint { font-size: 0.8125rem; margin-right: auto; }
  .msg { flex: 1; font-size: 0.8125rem; }
  .send { color: var(--db-accent); }
  @media (prefers-reduced-motion: reduce) { .meter i { transition: none; } }
</style>
