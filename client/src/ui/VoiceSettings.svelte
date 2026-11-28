<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { voice } from '../lib/voice/voice.svelte'
  import { bindingLabel, formatBinding } from '../lib/voice/gate'
  import { listDevices, nativeMicTest } from '../lib/voice/native'
  import { clampInputGain, type Device } from '../lib/voice/engine'
  import { micBoost } from '../lib/voice/browser'
  import Icon from '../lib/icons/Icon.svelte'
  import SettingRow from './settings/SettingRow.svelte'
  import Toggle from './settings/Toggle.svelte'
  import Seg from './settings/Seg.svelte'
  const desktopApp = typeof window !== 'undefined' && !!(window as any).__TAURI__?.core

  const s = voice.settings
  let inputs = $state<Device[]>([]), outputs = $state<Device[]>([])
  let native = $state(false)
  let recording = $state(false)
  let testing = $state(false)
  let testLevel = $state(-100)
  let stopTest: (() => void) | null = null

  onMount(async () => {
    const d = await listDevices()
    inputs = d.inputs; outputs = d.outputs; native = d.native
  })
  onDestroy(() => stopTest?.())

  // While in a call, the live meter comes from the call; otherwise from the mic test.
  let level = $derived(voice.status === 'connected' ? voice.level : testLevel)
  let pct = $derived(Math.max(0, Math.min(100, ((level + 100) / 100) * 100)))
  let thrPct = $derived(((s.vadThresholdDb + 100) / 100) * 100)

  function save() { voice.save() }
  let gainPct = $state(Math.round(clampInputGain(voice.settings.inputGain) * 100))
  /** Input volume: saved on release; a running mic test restarts so the meter shows the new level. */
  function saveGain() {
    s.inputGain = gainPct / 100
    save()
    if (testing) { toggleTest(); toggleTest() }
  }

  function record(e: KeyboardEvent) {
    if (!recording) return
    e.preventDefault()
    if (/^(Control|Alt|Shift|Meta|OS)/.test(e.code)) return
    if (e.code === 'Escape') { recording = false; return }
    s.pttKey = formatBinding(e)
    recording = false
    save()
  }

  async function toggleTest() {
    if (testing) { stopTest?.(); stopTest = null; testing = false; testLevel = -100; return }
    testing = true
    const n = await nativeMicTest(voice.engineOptions(), (db) => (testLevel = db))
    if (n) { stopTest = n; return }
    try {
      const st = await navigator.mediaDevices.getUserMedia({ audio: { deviceId: s.inputDevice ? { exact: s.inputDevice } : undefined, echoCancellation: s.echoCancellation, noiseSuppression: s.noiseSuppression, autoGainControl: s.autoGain } })
      const ctx = new AudioContext()
      const an = ctx.createAnalyser()
      an.fftSize = 1024
      micBoost(ctx, ctx.createMediaStreamSource(st), clampInputGain(s.inputGain)).connect(an)
      const buf = new Float32Array(an.fftSize)
      const t = setInterval(() => {
        an.getFloatTimeDomainData(buf)
        let sum = 0
        for (const v of buf) sum += v * v
        testLevel = Math.max(-100, 20 * Math.log10(Math.sqrt(sum / buf.length) || 1e-5))
      }, 50)
      stopTest = () => { clearInterval(t); st.getTracks().forEach((x) => x.stop()); ctx.close() }
      const ds = await listDevices()
      inputs = ds.inputs; outputs = ds.outputs
    } catch { testing = false; alert('Decibel could not open the microphone. Check that it is allowed.') }
  }
</script>

<svelte:window onkeydown={record} />


<h3 class="first">Devices</h3>
<div class="grid">
  <label><span>Microphone</span>
    <select class="input" bind:value={s.inputDevice} onchange={save}>
      <option value="">System default</option>
      {#each inputs as d (d.id)}<option value={d.id}>{d.label}</option>{/each}
    </select>
  </label>
  <label><span>Speaker or headphones</span>
    <select class="input" bind:value={s.outputDevice} onchange={save}>
      <option value="">System default</option>
      {#each outputs as d (d.id)}<option value={d.id}>{d.label}</option>{/each}
    </select>
  </label>
</div>
<SettingRow title="Input volume" desc="Makes your voice louder or quieter for everyone in the call. Turn it up if friends keep raising your volume. Loud peaks are softened, not clipped. Check the meter below.">
  <label class="inline gain"><input type="range" min="25" max="400" step="5" bind:value={gainPct} onchange={saveGain} aria-label="Input volume" /> <b>{gainPct}%</b>{#if gainPct !== 100}<button class="btn small" onclick={() => { gainPct = 100; saveGain() }}>Reset</button>{/if}</label>
</SettingRow>
{#if !native && !inputs.some((d) => d.label && !/^Microphone \d/.test(d.label))}<p class="faint small">Device names show up after you allow the microphone once (use the mic test).</p>{/if}

<h3>Input mode</h3>
<div class="seg" role="radiogroup">
  <button role="radio" aria-checked={s.inputMode === 'vad'} class:on={s.inputMode === 'vad'} onclick={() => { s.inputMode = 'vad'; save() }}>Voice activity</button>
  <button role="radio" aria-checked={s.inputMode === 'ptt'} class:on={s.inputMode === 'ptt'} onclick={() => { s.inputMode = 'ptt'; save() }}>Push to talk</button>
</div>

{#if s.inputMode === 'vad'}
  <p class="muted small">Your mic opens when you are louder than the line. Drag the line just above your background noise.</p>
{:else}
  <div class="ptt">
    <span>Key</span>
    <button class="btn key" class:rec={recording} onclick={() => (recording = !recording)}>{recording ? 'Press a key… (Esc cancels)' : bindingLabel(s.pttKey)}</button>
    <label class="inline"><span>Release delay</span>
      <input type="range" min="0" max="800" step="20" bind:value={s.pttReleaseMs} onchange={save} /> <b>{s.pttReleaseMs} ms</b></label>
  </div>
  <p class="faint small">{native ? 'In the desktop app the key works in every program (on Linux Wayland only while Decibel is focused).' : 'In the browser the key only works while this tab is focused.'}</p>
{/if}

<!-- B2 (Max 2026-11-26): a dB scale; in voice-activity mode the butter line is where your mic opens. Drag it
     (it is a real slider laid over the scale, so keyboard and screen readers work too). -->
<div class="dbmeter" class:vad={s.inputMode === 'vad'}>
  <div class="scale">
    <div role="meter" aria-label="Microphone level" aria-valuemin={-100} aria-valuemax={0} aria-valuenow={Math.round(level)} class="fill" class:open={s.inputMode !== 'vad' || level >= s.vadThresholdDb} style:width="{pct}%"></div>
    {#if s.inputMode === 'vad'}<div class="thr" style:left="{thrPct}%"><span>opens here</span></div>{/if}
    {#if s.inputMode === 'vad'}
      <input class="thr-slider" type="range" min="-90" max="-10" step="1" bind:value={s.vadThresholdDb} onchange={save} aria-label="Your mic opens at this level (dB)" />
    {/if}
  </div>
  <div class="ticks" aria-hidden="true"><span>-100 dB</span><span>-80</span><span>-60</span><span>-40</span><span>-20</span><span>0</span></div>
  <p class="faint small">{level > -99 ? `${Math.round(level)} dB` : 'quiet'}{s.inputMode === 'vad' ? ` · your mic opens at ${s.vadThresholdDb} dB` : ''}</p>
</div>
<button class="btn" onclick={toggleTest} disabled={voice.status === 'connected'}><Icon name="mic" size={16} /> {testing ? 'Stop mic test' : voice.status === 'connected' ? 'Live level from your call' : 'Test my microphone'}</button>

<h3>Sound processing</h3>
<SettingRow title="Noise suppression" desc="Filters fans, keyboards and street noise.">
  <Toggle label="Noise suppression" disabled={s.musicMode} checked={s.noiseSuppression} onchange={(on) => { s.noiseSuppression = on; save() }} />
</SettingRow>
<SettingRow title="Echo cancellation" desc="Needed when you use speakers instead of headphones, so others don't hear themselves.">
  <Toggle label="Echo cancellation" disabled={s.musicMode} checked={s.echoCancellation} onchange={(on) => { s.echoCancellation = on; save() }} />
</SettingRow>
<SettingRow title="Automatic volume" desc="Evens out a quiet or loud microphone.">
  <Toggle label="Automatic volume" disabled={s.musicMode} checked={s.autoGain} onchange={(on) => { s.autoGain = on; save() }} />
</SettingRow>
{#if desktopApp}
<SettingRow title="Overlay for games" desc="A small list of who is in your voice channel, with the person talking highlighted. It floats above games in windowed or borderless mode; clicks go through it. Not injected into games.">
  <Toggle label="Overlay for games" checked={!!s.overlay} onchange={(on) => { s.overlay = on; save() }} />
</SettingRow>
{#if s.overlay}
<SettingRow title="Overlay corner" desc="Where on your main screen it appears.">
  <Seg label="Overlay corner" value={s.overlayCorner ?? 'top-right'} options={[['top-left', 'Top left'], ['top-right', 'Top right'], ['bottom-left', 'Bottom left'], ['bottom-right', 'Bottom right']]} onchange={(v: any) => { s.overlayCorner = v; save() }} />
</SettingRow>
{/if}
{/if}
<SettingRow title="Soundboard sounds" desc="Short sounds people play in voice. You hear them from your own app at this volume; 0 turns them off.">
  <label class="inline gain"><input type="range" min="0" max="100" step="5" value={Math.round((s.soundboardVolume ?? 0.5) * 100)} onchange={(e) => { s.soundboardVolume = Number((e.target as HTMLInputElement).value) / 100; save() }} aria-label="Soundboard volume" /> <b>{(s.soundboardVolume ?? 0.5) === 0 ? 'Off' : Math.round((s.soundboardVolume ?? 0.5) * 100) + '%'}</b></label>
</SettingRow>
<SettingRow title="Allow voice clips" desc="Others in the desktop app may keep the last 30 seconds of the voice channel on their computer, with your voice in it. Off: you are silent in their clips. Everyone sees when someone saves a clip.">
  <Toggle label="Allow voice clips" checked={!!s.allowVoiceClips} onchange={(on) => voice.setAllowVoiceClips(on)} />
</SettingRow>
<SettingRow title="Music mode" desc="Stereo, full quality, all processing off. For instruments and music. Use headphones. The channel's limit still applies.">
  <Toggle label="Music mode" checked={s.musicMode} onchange={(on) => { s.musicMode = on; save() }} />
</SettingRow>

<h3>Quality</h3>
<label class="inline wide"><span>Bitrate you send</span>
  <input type="range" min="16" max="510" step="8" bind:value={s.bitrateKbps} onchange={save} disabled={s.musicMode} /> <b>{s.musicMode ? 'max' : s.bitrateKbps + ' kbps'}</b></label>
<p class="faint small">64 kbps sounds clear for speech. Each voice channel has a maximum set by the host; you never send more than that.</p>

<h3>Sounds</h3>
<SettingRow title="Soft join and leave sounds" desc="Quiet two-note cues when you or others join, leave, mute or unmute.">
  <Toggle label="Soft join and leave sounds" checked={s.sounds} onchange={(on) => { s.sounds = on; save() }} />
</SettingRow>

<style>
  h3 { margin: 26px 0 8px; }
  h3.first { margin-top: 0; }
  .small { font-size: 0.8125rem; }
  .grid { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .grid label { display: grid; gap: 4px; font-size: 0.8125rem; color: var(--db-text-2); }
  .seg { display: inline-flex; background: var(--db-surface-2); border-radius: var(--db-radius); padding: 3px; gap: 2px; }
  .seg button { border: 0; background: none; padding: 6px 14px; border-radius: 6px; color: var(--db-text-2); }
  .seg button.on { background: var(--db-surface-3); color: var(--db-text); font-weight: 600; }
  .ptt { display: flex; gap: 12px; align-items: center; flex-wrap: wrap; margin-top: 12px; }
  .key { min-width: 120px; font-variant-numeric: tabular-nums; }
  .key.rec { outline: 2px solid var(--db-accent); }
  .inline { display: flex; gap: 8px; align-items: center; font-size: 0.8125rem; color: var(--db-text-2); }
  .inline input { accent-color: var(--db-accent); }
  .wide input { width: 260px; }
  .dbmeter { max-width: 520px; margin: 16px 0 10px; }
  .scale { position: relative; height: 26px; border-radius: 6px; background: var(--db-surface-2); }
  .fill { height: 100%; border-radius: 6px; background: color-mix(in srgb, var(--db-text-3) 70%, transparent); transition: width 60ms linear; }
  .fill.open { background: linear-gradient(90deg, color-mix(in srgb, var(--db-ok) 60%, transparent), var(--db-ok)); }
  :global([data-reduce-motion]) .fill { transition: none; }
  .thr { position: absolute; top: -4px; bottom: -4px; width: 3px; margin-left: -1px; border-radius: 2px; background: var(--db-highlight); pointer-events: none; }
  .thr span { position: absolute; top: -18px; left: 50%; transform: translateX(-50%); font-size: 0.6875rem; color: var(--db-highlight); white-space: nowrap; }
  .dbmeter.vad .scale { margin-top: 20px; }
  /* The slider covers -90..-10 dB = 10%..90% of the scale; only its thumb is visible (as a grab area on the line). */
  .thr-slider { position: absolute; left: 10%; width: 80%; top: 0; height: 100%; margin: 0; appearance: none; -webkit-appearance: none; background: transparent; cursor: ew-resize; outline: none; }
  .thr-slider::-webkit-slider-runnable-track { background: transparent; height: 100%; }
  .thr-slider::-moz-range-track { background: transparent; }
  .thr-slider::-webkit-slider-thumb { -webkit-appearance: none; width: 16px; height: 34px; background: transparent; border: 0; }
  .thr-slider::-moz-range-thumb { width: 16px; height: 34px; background: transparent; border: 0; }
  /* Keyboard focus: outline the butter line itself. */
  .scale:has(.thr-slider:focus-visible) .thr { outline: 2px solid var(--db-text); outline-offset: 2px; }
  .ticks { display: flex; justify-content: space-between; font-size: 0.6875rem; color: var(--db-text-3); font-variant-numeric: tabular-nums; margin-top: 4px; }
</style>
