<script lang="ts">
  // A voice message player: play/pause, a waveform drawn from the WAV itself (lib/voicemsg.ts), click
  // or arrow keys on the waveform to seek. Loads the file only when it scrolls into view.
  // load(): the WAV bytes (server file or decrypted DM file).
  import { onMount } from 'svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import { parseWav, peaks, fmtDur, durFromSize } from '../lib/voicemsg'
  let { load, size, label = 'Voice message' }: { load: () => Promise<Uint8Array | null>; size: number; label?: string } = $props()
  const N = 48
  let bars = $state<number[]>([])
  let dur = $state(durFromSize(size))
  let pos = $state(0)
  let playing = $state(false)
  let failed = $state(false)
  let url = $state('')
  let audio: HTMLAudioElement | undefined = $state()
  let el: HTMLElement
  let raf = 0

  async function fetchIt() {
    try {
      const b = await load()
      const w = b && parseWav(b)
      if (!b || !w) { failed = !b; bars = new Array(N).fill(0.15); return }
      bars = peaks(w.samples, N); dur = (w.samples.length / w.rate) * 1000
      url = URL.createObjectURL(new Blob([b as BlobPart], { type: 'audio/wav' }))
      if (audio) audio.src = url
    } catch (e) { console.warn('voice message', e); failed = true }
  }
  onMount(() => {
    const io = new IntersectionObserver((es) => { if (es.some((e) => e.isIntersecting)) { io.disconnect(); fetchIt() } }, { rootMargin: '200px' })
    io.observe(el)
    return () => { io.disconnect(); cancelAnimationFrame(raf); audio?.pause(); if (url) URL.revokeObjectURL(url) }
  })
  function tick() { if (audio) pos = audio.currentTime * 1000; if (playing) raf = requestAnimationFrame(tick) }
  async function toggle() {
    if (!audio || !url) return
    if (playing) { audio.pause(); return }
    // only one voice message plays at a time
    document.querySelectorAll<HTMLAudioElement>('audio.vn-audio').forEach((a) => { if (a !== audio) a.pause() })
    try { await audio.play() } catch { failed = true }
  }
  function seekTo(frac: number) { if (!audio || !url) return; audio.currentTime = Math.max(0, Math.min(1, frac)) * (dur / 1000); pos = audio.currentTime * 1000 }
  function key(e: KeyboardEvent) {
    if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') { e.preventDefault(); seekTo((pos + (e.key === 'ArrowRight' ? 5000 : -5000)) / dur) }
    if (e.key === ' ' || e.key === 'Enter') { e.preventDefault(); toggle() }
  }
  let frac = $derived(dur ? pos / dur : 0)
</script>

<div class="vn" bind:this={el} aria-label={label}>
  <button type="button" class="play" title={playing ? 'Pause' : 'Play'} aria-label={playing ? 'Pause' : 'Play'} disabled={!url && !failed} onclick={toggle}>
    <Icon name={playing ? 'pause' : 'play'} size={16} />
  </button>
  <div class="wave" role="slider" tabindex="0" aria-label="Position" aria-valuemin={0} aria-valuemax={Math.round(dur / 1000)} aria-valuenow={Math.round(pos / 1000)}
    onclick={(e) => { const r = (e.currentTarget as HTMLElement).getBoundingClientRect(); seekTo((e.clientX - r.left) / r.width) }} onkeydown={key}>
    {#each (bars.length ? bars : new Array(N).fill(0.12)) as b, i}
      <span class:done={(i + 0.5) / N <= frac} style:height="{Math.max(10, b * 100)}%"></span>
    {/each}
  </div>
  <span class="t faint">{failed ? 'Not available' : playing || pos > 0 ? `${fmtDur(pos)} / ${fmtDur(dur)}` : fmtDur(dur)}</span>
  <audio class="vn-audio" bind:this={audio} preload="none" onplay={() => { playing = true; tick() }} onpause={() => (playing = false)} onended={() => { playing = false; pos = 0 }}></audio>
</div>

<style>
  .vn { display: inline-flex; align-items: center; gap: 10px; padding: 6px 12px 6px 6px; border-radius: 999px; background: var(--db-surface-2); border: 1px solid var(--db-border); max-width: 100%; }
  .play { width: 32px; height: 32px; flex: none; border-radius: 50%; border: 0; background: var(--db-accent); color: var(--db-accent-text); display: grid; place-items: center; cursor: pointer; }
  .play:disabled { opacity: .5; cursor: default; }
  .wave { display: flex; align-items: center; gap: 2px; height: 28px; width: 200px; max-width: 40vw; cursor: pointer; border-radius: 4px; }
  .wave:focus-visible { outline: 2px solid var(--db-accent); outline-offset: 2px; }
  .wave span { flex: 1; min-width: 1px; border-radius: 2px; background: var(--db-text-3); opacity: .55; }
  .wave span.done { background: var(--db-accent); opacity: 1; }
  .t { font-size: 0.75rem; font-variant-numeric: tabular-nums; min-width: 34px; }
</style>
