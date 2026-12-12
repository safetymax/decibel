<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import { voice, netQuality } from '../lib/voice/voice.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import Explain from './Explain.svelte'
  import { screen } from '../lib/voice/screen.svelte'
  import { QUALITIES, type Quality } from '../lib/voice/screen-engine'
  import SharePicker from './SharePicker.svelte'
  import SoundBoard from './SoundBoard.svelte'
  import type { ShareSource } from '../lib/voice/share-native'

  let picker = $state(false)
  let board = $state(false)
  const desktopApp = typeof window !== 'undefined' && !!(window as any).__TAURI__?.core
  function toggleOverlay() { voice.settings.overlay = !voice.settings.overlay; voice.save() }
  let watchingOthers = $derived(Object.keys(screen.watching))
  let ownPicker = $state(false)
  // voice clips: follow who allows them (people join, leave, change the setting)
  $effect(() => { void voice.server?.voice[voice.channelId]; void voice.settings.allowVoiceClips; if (voice.keepingVoice) voice.syncClipAllow() })
  function start(q: Quality, src?: ShareSource, soundApp?: string | null) { picker = false; ownPicker = false; screen.share(q, src, soundApp) }

  let ch = $derived(voice.server?.channels.find((c) => c.id === voice.channelId))
  let label = $derived({ idle: '', connecting: 'Connecting to voice…', connected: 'Voice connected', reconnecting: 'Reconnecting voice…', failed: 'Voice failed' }[voice.status])
  let quality = $derived({ good: 'good', weak: 'meh', bad: 'bad', '': '' }[netQuality(voice.stats.rttMs, voice.stats.lossPct)])
  function goto() {
    if (!voice.server) return
    app.activeHost = voice.server.hostPort
    app.view = 'chat'
  }
</script>

{#if voice.status !== 'idle'}
  <div class="bar" role="status">
    <div class="info">
      <div class="st {quality}" class:warn={voice.status !== 'connected'}>
        <Icon name="signal" size={14} stroke={2.2} />
        <span>{label}</span>
        {#if voice.stats.rttMs !== undefined}<span class="ping" title={`Round trip ${voice.stats.rttMs} ms · loss ${voice.stats.lossPct ?? 0}% · jitter ${voice.stats.jitterMs ?? 0} ms · sending ${voice.stats.sendKbps ?? 0} kbps`}>{voice.stats.rttMs} ms</span><Explain topic="voiceQuality" size={13} />{/if}
      </div>
      <button class="where" onclick={() => { goto(); screen.room = true }} title="Show the voice channel">{ch?.name ?? 'Voice'} / {voice.server?.server.name}</button>
      {#if voice.notice}<div class="notice">{voice.notice}</div>{/if}
      {#if voice.clipMsg}<div class="notice" role="status">{voice.clipMsg}</div>{/if}
    </div>
    <button class="icon-btn leave" title="Leave voice" onclick={() => voice.leave()}><Icon name="phone-off" size={18} /></button>
  </div>
  <div class="tools" role="toolbar" aria-label="Voice tools">
    <!-- Fixed order (UX review P4): Share, Soundboard, Voice clips, Overlay; PTT at the end. -->
    {#if screen.available || screen.sharing}
      {#if screen.sharing}
        <button class="icon-btn sharing" title="Stop sharing your screen" aria-label="Stop sharing your screen" onclick={() => screen.stopShare()}><Icon name="screen-off" size={18} /></button>
      {:else}
        <button class="icon-btn" title={screen.canShare ? 'Share your screen' : screen.unsupported} aria-label="Share your screen" aria-expanded={picker} disabled={screen.starting} onclick={() => { if (!screen.canShare) { screen.error = screen.unsupported; return } if (screen.ownPicker) ownPicker = true; else picker = !picker }}><Icon name="screen" size={18} /></button>
      {/if}
    {/if}
    {#if voice.server?.soundboard}
      <button class="icon-btn" class:on={board} title="Soundboard" aria-label="Soundboard" aria-expanded={board} onclick={() => (board = !board)}><Icon name="wave" size={18} /></button>
    {/if}
    {#if voice.canVoiceClip}
      <button class="icon-btn" class:on={voice.keepingVoice} data-testid="voice-clips" title={voice.keepingVoice ? 'Stop keeping voice clips (forgets what was kept)' : 'Keep voice clips: records the last 30 s on this computer, only the voices of people who allow it'} aria-label={voice.keepingVoice ? 'Stop keeping voice clips' : 'Keep voice clips'} aria-pressed={voice.keepingVoice} onclick={() => voice.keepVoiceClips(!voice.keepingVoice)}><Icon name="scissors" size={18} /></button>
      {#if voice.keepingVoice}<button class="icon-btn" data-testid="voice-clip-save" title="Save the last 30 seconds (to Downloads)" aria-label="Save the last 30 seconds of voice" onclick={() => voice.saveVoiceClip()}><Icon name="download" size={18} /></button>{/if}
    {/if}
    {#if desktopApp}
      <button class="icon-btn" class:on={!!voice.settings.overlay} title={voice.settings.overlay ? 'Hide the game overlay' : 'Show the game overlay (who is in voice, on top of games)'} aria-label="Game overlay" aria-pressed={!!voice.settings.overlay} onclick={toggleOverlay}><Icon name="layers" size={18} /></button>
    {/if}
    {#if voice.settings.inputMode === 'ptt'}
      <span class="ptt end" class:on={voice.pttHeld} title={voice.globalPttActive ? 'Push to talk works in every app' : 'Push to talk works while Decibel is focused'}>PTT</span>
    {/if}
    {#if board && voice.server?.soundboard}<SoundBoard onclose={() => (board = false)} />{/if}
  </div>
  {#if ownPicker}<SharePicker onpick={(q, s, a) => start(q, s, a)} onclose={() => (ownPicker = false)} />{/if}
  {#if picker}
    <div class="pick" role="menu" aria-label="Share quality">
      <div class="faint ph">Share your screen or a window</div>
      {#each QUALITIES as q (q.id)}
        {@const over = q.kbps > (voice.server?.screenMaxKbps ?? 8000)}
        <button role="menuitem" onclick={() => start(q.id)}><b>{q.label}</b><small>{q.hint}{over ? ` This server allows up to ${Math.round((voice.server?.screenMaxKbps ?? 8000) / 100) / 10} Mbit/s, so it may look softer.` : ''}</small></button>
      {/each}
      {#if screen.canSound}
        <label class="snd"><input type="checkbox" checked={screen.sound} onchange={(e) => screen.setSound((e.target as HTMLInputElement).checked)} /> <span><b>Share sound</b><small class="faint">The sound of the app or screen you pick (in the next window, tick "Share audio"). Your microphone stays separate.</small></span></label>
      {/if}
      <label class="snd"><input type="checkbox" bind:checked={screen.clipsOk} /> <span><b>Let watchers save clips</b><small class="faint">They can keep the last 30 seconds of your stream on their computer. Everyone sees when someone does.</small></span></label>
      <p class="faint ph">Nobody gets your stream until they click Live next to your name.{#if !screen.canSound} Sound isn't sent from this app yet.{/if}</p>
    </div>
  {/if}
  {#if voice.server?.voiceApps[voice.channelId] && !screen.room}
    <div class="sub" data-testid="activity-hint"><Icon name="app" size={14} /> <span class="w">{voice.server.voiceApps[voice.channelId].name} is running in this room.</span>
      <button class="btn small" onclick={() => (screen.room = true)}>Open</button></div>
  {/if}
  {#if voice.me()?.listener}
    <div class="sub"><Icon name="headphones" size={14} /> <span class="w">You're in the audience: only people on stage are heard.{#if voice.me()?.hand} Your hand is up.{/if}</span>
      <button class="btn small" onclick={() => voice.server?.conn.request('stage.hand', { up: !voice.me()?.hand }).catch(() => {})}>{voice.me()?.hand ? 'Lower hand' : 'Raise hand'}</button></div>
  {/if}
  {#if screen.sharing}
    <div class="sub sharing-line"><Icon name="screen" size={14} /> You're sharing · {screen.sharing}{#if screen.myStats.fps !== undefined} · {screen.myStats.width}×{screen.myStats.height} {screen.myStats.fps} fps {screen.myStats.kbps ?? 0} kbps{/if}{#if screen.myStats.limit} · {screen.myStats.limit === 'bandwidth' ? 'limited by your upload' : screen.myStats.limit === 'cpu' ? 'limited by your computer' : 'limited'}{/if}</div>
  {/if}
  {#if watchingOthers.length && !(screen.room && app.view === 'chat' && app.activeHost === voice.server?.hostPort)}
    <div class="sub"><Icon name="eye" size={14} /> <span class="w">Watching {watchingOthers.map((t) => voice.server?.displayName(t)).join(', ')}</span>
      <button class="btn small" onclick={() => { goto(); screen.room = true }}>Show</button></div>
  {/if}
  {#if screen.error}<div class="sub errline" role="alert">{screen.error} <button class="icon-btn" title="Dismiss" onclick={() => (screen.error = '')}><Icon name="x" size={14} /></button></div>{/if}
{:else if voice.error}
  <div class="bar err" role="alert">
    <span>{voice.error}</span>
    <button class="icon-btn" title="Dismiss" onclick={() => (voice.error = '')}><Icon name="x" size={16} /></button>
  </div>
{/if}

<style>
  .sharing { color: var(--db-accent); }
  .pick { background: var(--db-surface-2); border-top: 1px solid var(--db-border); padding: 6px; display: grid; gap: 2px; }
  .tools .icon-btn, .icon-btn.leave { min-width: 40px; min-height: 40px; }
  .pick button { border: 0; background: none; text-align: left; padding: 6px 8px; border-radius: var(--db-radius-sm); display: grid; gap: 1px; }
  .pick button:hover { background: var(--db-hover); }
  .pick small { color: var(--db-text-3); font-size: 0.75rem; }
  .ph { font-size: 0.75rem; padding: 2px 8px; margin: 0; }
  .sub { display: flex; align-items: center; gap: 6px; padding: 4px 8px 4px 10px; background: var(--db-rail); font-size: 0.75rem; color: var(--db-text-2); }
  .sub .w { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sharing-line { color: var(--db-accent); }
  .errline { color: var(--db-warn); justify-content: space-between; }
  .notice { font-size: 0.75rem; color: var(--db-warn); margin-top: 2px; }
  .bar { position: relative; display: flex; align-items: center; gap: 6px; padding: 8px 8px 8px 10px; background: var(--db-rail); border-top: 1px solid var(--db-border); }
  .info { flex: 1; min-width: 0; line-height: 1.25; }
  .st > span:not(.ping) { overflow: hidden; text-overflow: ellipsis; }
  /* Tool buttons get their own row under the status (they used to squeeze over it). */
  .tools { position: relative; display: flex; align-items: center; gap: 2px; min-height: 34px; padding: 0 8px 6px 6px; background: var(--db-rail); flex-wrap: wrap; }
  .tools .ptt.end { margin-left: auto; }
  .tools .ptt { margin: 0 4px; }
  .bar:has(+ .tools) { padding-bottom: 4px; }
  .st { display: flex; white-space: nowrap; min-width: 0; align-items: center; gap: 5px; font-weight: 700; font-size: 0.8125rem; color: var(--db-ok); }
  .st.meh { color: var(--db-warn); }
  .st.bad, .st.warn { color: var(--db-warn); }
  .ping { white-space: nowrap; margin-left: auto; font-weight: 400; color: var(--db-text-3); font-variant-numeric: tabular-nums; }
  .where { display: block; max-width: 100%; border: 0; background: none; padding: 0; color: var(--db-text-3); font-size: 0.75rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; text-align: left; }
  .where:hover { color: var(--db-text-2); text-decoration: underline; }
  .leave { color: var(--db-danger); }
  .leave:hover { background: color-mix(in srgb, var(--db-danger) 16%, transparent); }
  .ptt { font-size: 0.6875rem; font-weight: 700; padding: 2px 6px; border-radius: var(--db-radius-sm); background: var(--db-surface-2); color: var(--db-text-3); }
  .icon-btn.on { color: var(--db-accent); }
  .ptt.on { background: var(--db-ok); color: #0d2018; }
  .err { color: var(--db-warn); font-size: 0.8125rem; }
  .err span { flex: 1; }
  .snd { display: flex; gap: 8px; align-items: flex-start; padding: 8px 10px; border-top: 1px solid var(--db-border); cursor: pointer; }
  .snd span { display: flex; flex-direction: column; gap: 2px; }
  .snd small { font-size: 0.75rem; }
</style>
