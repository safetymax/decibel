<script lang="ts">
  import BotTag from './BotTag.svelte'
  import { tileColor } from '../lib/tilecolor.svelte'
  import NameText from './NameText.svelte'
  // The voice channel in the main area (instead of the chat): everyone in the call as tiles,
  // screen shares as video tiles. Several streams can play at once; one can be focused big.
  import type { ServerState } from '../lib/state/server.svelte'
  import { voice } from '../lib/voice/voice.svelte'
  import { screen } from '../lib/voice/screen.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import Avatar from './Avatar.svelte'
  import SpeakingRing from './SpeakingRing.svelte'
  import { dbToAmp } from '../lib/voice/wavering'
  import StreamTile from './StreamTile.svelte'
  import { app } from '../lib/state/app.svelte'
  import { P } from '../lib/perm'
  import AppView from './AppView.svelte'
  import VoiceCard from './VoiceCard.svelte'

  let { server }: { server: ServerState } = $props()
  let ch = $derived(server.channels.find((c) => c.id === voice.channelId))
  let people = $derived(server.voice[voice.channelId] ?? [])
  let sharers = $derived(people.filter((p) => p.sharing))
  // "Jonas played Drum roll": a quiet note for 4 s after a soundboard sound, so you know who it was.
  let soundNote = $state('')
  $effect(() => {
    const ls = voice.lastSound
    if (!ls) return
    soundNote = `${server.displayName(ls.by)} played ${ls.name}`
    const t = setTimeout(() => (soundNote = ''), 4000)
    return () => clearTimeout(t)
  })
  let watched = $derived(sharers.filter((p) => p.token in screen.watching))
  // My own share as a tile too (local preview), unless I hid it.
  let mine = $derived(screen.sharing && screen.preview && screen.localView() ? server.token : null)
  let focus = $derived(screen.stage && (watched.some((p) => p.token === screen.stage) || screen.stage === mine) ? screen.stage : null)
  const me = (t: string) => t === server.token
  // Stage: speakers are heard, the audience listens (server internal/app/stage.go)
  let isStage = $derived(!!ch?.stage)
  let speakers = $derived(isStage ? people.filter((p) => !p.listener) : people)
  let audience = $derived(isStage ? people.filter((p) => p.listener).sort((a, b) => Number(!!b.hand) - Number(!!a.hand)) : [])
  let mine2 = $derived(people.find((p) => me(p.token)))
  let stageMod = $derived(isStage && server.can(P.MUTE_MEMBERS, voice.channelId))
  let stageErr = $state('')
  // Activities: an app (Watch Together, ...) running in this room for everyone in it.
  let act = $derived(server.voiceApps[voice.channelId])
  // Bots can pin a card in the room (the music bot's now playing).
  let cards = $derived(people.filter((p) => p.card))
  let actHidden = $state(false)
  let actMenu = $state(false)
  let actApps = $state<{ id: string; name: string; description: string }[] | null>(null)
  let canAct = $derived(server.can(P.START_ACTIVITY, voice.channelId))
  $effect(() => { act?.started_at; actHidden = false })
  async function openActMenu() {
    actMenu = !actMenu
    if (actMenu && !actApps) {
      try { actApps = ((await server.conn.request('apps.activities', {})) as any).apps ?? [] } catch { actApps = [] }
    }
  }
  async function startAct(id: string) {
    actMenu = false
    stageErr = ''
    try { await server.conn.request('voice.activity.start', { channel_id: voice.channelId, app: id }) } catch (e: any) { stageErr = e?.msg ?? 'That did not work.' }
  }
  async function stageCall(method: string, body: Record<string, unknown>) {
    stageErr = ''
    try { await server.conn.request(method, body) } catch (e: any) { stageErr = e?.msg ?? 'That did not work.' }
  }
</script>

<section class="room" aria-label={`Voice channel ${ch?.name ?? ''}`}>
  <header>
    <Icon name={isStage ? 'stage' : 'speaker'} size={18} />
    <h1>{ch?.name ?? 'Voice'}</h1>{#if isStage}<span class="stagetag">Stage</span>{/if}
    <span class="faint">{people.length} {people.length === 1 ? 'person' : 'people'}{sharers.length ? ` · ${sharers.length} sharing` : ''}</span>
    {#if soundNote}<span class="sound-note" role="status"><Icon name="wave" size={14} /> {soundNote}</span>{/if}
    {#if screen.clipNote}<span class="sound-note" role="status"><Icon name="scissors" size={14} /> {screen.clipNote}</span>{/if}
    <span class="grow"></span>
    {#if isStage && mine2}
      {#if mine2.listener}
        <button class="btn small" class:on={mine2.hand} aria-pressed={!!mine2.hand} onclick={() => stageCall('stage.hand', { up: !mine2?.hand })}><Icon name="hand" size={14} /> {mine2.hand ? 'Lower hand' : 'Raise hand'}</button>
      {:else}
        <button class="btn small" onclick={() => stageCall('stage.speaker', { token: server.token, on: false })}><Icon name="users" size={14} /> Step down</button>
      {/if}
    {/if}
    {#if act}
      <button class="btn small" data-testid="activity-toggle" onclick={() => (actHidden = !actHidden)}><Icon name="app" size={14} /> {actHidden ? `Show ${act.name}` : `Hide ${act.name}`}</button>
      {#if canAct}<button class="btn small" data-testid="activity-stop" onclick={() => stageCall('voice.activity.stop', { channel_id: voice.channelId })}>Stop</button>{/if}
    {:else if canAct && mine2}
      <span class="actwrap">
        <button class="btn small" data-testid="activities" aria-expanded={actMenu} onclick={openActMenu}><Icon name="app" size={14} /> Activities</button>
        {#if actMenu}
          <div class="actmenu" role="menu">
            {#if actApps === null}<p class="faint">Loading…</p>
            {:else if !actApps.length}<p class="faint">This server has no activities.</p>
            {:else}{#each actApps as a (a.id)}<button role="menuitem" onclick={() => startAct(a.id)}><b>{a.name}</b><span class="faint">{a.description}</span></button>{/each}{/if}
          </div>
        {/if}
      </span>
    {/if}
    {#if watched.length + (mine ? 1 : 0) > 1}<button class="btn small" onclick={() => (screen.stage = focus ? null : (watched[0]?.token ?? mine))}><Icon name={focus ? 'list' : 'expand'} size={14} /> {focus ? 'Show all' : 'Focus one'}</button>{/if}
    <button class="btn small" class:on={app.panel === 'voicechat'} onclick={() => (app.panel = app.panel === 'voicechat' ? 'members' : 'voicechat')}>
      <Icon name="thread" size={14} /> Room chat{#if server.unread[voice.channelId] && app.panel !== 'voicechat'}<i class="newdot" title="New messages"></i>{/if}</button>
    <button class="btn small" onclick={() => (screen.room = false)}><Icon name="hash" size={14} /> Back to chat</button>
  </header>

  {#snippet person(p: (typeof people)[number], small = false)}
    <div class="tile person" class:small class:speaking={p.speaking && !p.muted && !p.server_muted} style:--tile={tileColor(server, p.token)} data-testid="voice-tile">
      <SpeakingRing speaking={p.speaking && !p.muted && !p.server_muted} size={small ? 40 : 88} level={me(p.token) && voice.transmitting ? dbToAmp(voice.level) : undefined}><Avatar {server} token={p.token} size={small ? 40 : 88} /></SpeakingRing>
      <span class="nm"><NameText {server} token={p.token} />{me(p.token) ? ' (you)' : ''}<BotTag {server} token={p.token} /></span>
      <span class="marks">
        {#if p.hand}<span class="handmark" title="Raised a hand"><Icon name="hand" size={14} /></span>{/if}
        {#if p.net}<span class="net {p.net}" title={p.net === 'bad' ? 'Bad connection: their voice cuts out or lags' : 'Weak connection: their voice may cut out'}><Icon name="signal" size={14} /></span>{/if}
        {#if p.muted || p.server_muted}<Icon name="mic-off" size={14} />{/if}
        {#if (p.deafened && !server.profiles[p.token]?.bot) || p.server_deafened}<Icon name="headphones-off" size={14} />{/if}
      </span>
      {#if stageMod && p.listener && !me(p.token)}<button class="btn small" onclick={() => stageCall('stage.speaker', { token: p.token, on: true })}>Invite to speak</button>{/if}
      {#if p.sharing && !(p.token in screen.watching)}
        {#if me(p.token)}<span class="note">You are sharing{screen.sharing ? ` · ${screen.sharing}` : ''}</span>
          {#if !mine && screen.localView()}<button class="btn small" onclick={() => (screen.preview = true)}><Icon name="eye" size={14} /> Show my preview</button>{/if}
        {:else}<button class="btn small primary watch" onclick={() => screen.watch(p.token, watched.length === 0)}><Icon name="screen" size={14} /> Watch stream</button>{/if}
      {/if}
    </div>
  {/snippet}

  {#each cards as p (p.token)}<VoiceCard {server} channelId={voice.channelId} bot={p.token} id={p.card!} />{/each}
  {#if act && !actHidden}
    {#if stageErr}<p class="error-text stage-err" role="alert">{stageErr}</p>{/if}
    <div class="focus">
      <div class="actbox" data-testid="activity"><AppView {server} voice channelId={voice.channelId} /></div>
      <div class="strip">
        {#if mine}<div class="mini"><StreamTile {server} token={mine} quality={screen.sharing ?? ''} self /></div>{/if}
        {#each watched as p (p.token)}<div class="mini"><StreamTile {server} token={p.token} quality={p.share_quality} /></div>{/each}
        {#each people as p (p.token)}{@render person(p, true)}{/each}
      </div>
    </div>
  {:else if focus}
    <div class="focus">
      <StreamTile {server} token={focus} quality={sharers.find((p) => p.token === focus)?.share_quality} big self={focus === mine} />
      <div class="strip">
        {#if mine && focus !== mine}<div class="mini"><StreamTile {server} token={mine} quality={screen.sharing ?? ''} self /></div>{/if}
        {#each watched.filter((p) => p.token !== focus) as p (p.token)}<div class="mini"><StreamTile {server} token={p.token} quality={p.share_quality} /></div>{/each}
        {#each people as p (p.token)}{@render person(p, true)}{/each}
      </div>
    </div>
  {:else if isStage}
    {#if stageErr}<p class="error-text stage-err" role="alert">{stageErr}</p>{/if}
    <div class="grid stage-grid" aria-label="On stage">
      {#each watched as p (p.token)}<StreamTile {server} token={p.token} quality={p.share_quality} />{/each}
      {#each speakers as p (p.token)}{@render person(p)}{/each}
      {#if !speakers.length}<p class="faint empty-stage">Nobody is on stage yet.</p>{/if}
    </div>
    <div class="audience" aria-label="Audience">
      <div class="faint alabel">Audience · {audience.length}{#if audience.some((p) => p.hand)} · {audience.filter((p) => p.hand).length} raised a hand{/if}</div>
      <div class="arow">{#each audience as p (p.token)}{@render person(p, true)}{/each}</div>
    </div>
  {:else}
    {@const tiles = watched.length + (mine ? 1 : 0) + people.length}
    <div class="grid" class:many={tiles > 4} class:four={tiles === 4} class:trio={tiles === 3}>
      {#if mine}<StreamTile {server} token={mine} quality={screen.sharing ?? ''} self />{/if}
      {#each watched as p (p.token)}<StreamTile {server} token={p.token} quality={p.share_quality} />{/each}
      {#each people as p (p.token)}{@render person(p)}{/each}
    </div>
  {/if}
</section>

<style>
  .room { container-type: inline-size; flex: 1; min-height: 0; display: flex; flex-direction: column; background: var(--db-rail); }
  header { min-height: 48px; padding-block: 4px; flex-wrap: wrap; flex: none; display: flex; align-items: center; gap: 8px; padding: 0 14px; border-bottom: 1px solid var(--db-border); background: var(--db-bg); color: var(--db-text-2); }
  h1 { overflow-wrap: anywhere; min-width: 0; margin: 0; font: 600 1.0625rem var(--db-font-display); color: var(--db-text); }
  .grow { flex: 1; }
  .grid { flex: 1; min-height: 0; overflow: auto; padding: 14px; display: grid; gap: 10px; grid-template-columns: repeat(auto-fit, minmax(min(204px, 100%), 1fr)); grid-auto-rows: minmax(160px, 280px); align-content: center; justify-content: center; }
  .grid.four { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .grid.many { grid-auto-rows: 198px; align-content: start; }
  @container (max-width: 659px) {
    .grid.trio { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .grid.trio > :global(:last-child) { grid-column: 1 / -1; width: calc(50% - 5px); justify-self: center; }
  }
  @container (max-width: 370px) {
    .grid.trio, .grid.four { grid-template-columns: 1fr; }
    .grid.trio > :global(:last-child) { width: 100%; }
  }
  .tile { border-radius: var(--db-radius); min-width: 0; min-height: 0; }
  /* Each person's tile takes a soft tint of their picture's edge color (Max), so tiles feel like them. */
  .person { position: relative; background: linear-gradient(160deg, color-mix(in srgb, var(--tile, var(--db-surface-2)) 34%, var(--db-surface-2)), color-mix(in srgb, var(--tile, var(--db-surface-2)) 14%, var(--db-surface-2))); display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 20px; padding: 12px; /* room for the speaking ring above the name */ box-shadow: inset 0 0 0 2px transparent;  }
  .person.speaking { box-shadow: inset 0 0 0 2px var(--db-ok); }
  .net { display: inline-flex; }
  .net.weak { color: var(--db-warn); }
  .net.bad { color: var(--db-danger); }

  .nm { font: 600 0.9375rem var(--db-font-name); color: var(--db-text); text-align: center; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .marks { position: absolute; top: 8px; right: 10px; display: flex; gap: 4px; color: var(--db-danger); }
  .note { font-size: 0.75rem; color: var(--db-accent); }
  .focus { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 10px; padding: 12px; }
  .focus > :global(.tile.big) { flex: 1; }
  .strip { flex: none; height: 130px; display: flex; gap: 8px; overflow-x: auto; }
  .strip .mini, .strip .person { flex: none; width: 200px; height: 100%; }
  .person.small { gap: 10px; padding: 6px; }
  .person.small .nm { font-size: 0.8125rem; }
  .newdot { width: 8px; height: 8px; border-radius: 50%; background: var(--db-accent); display: inline-block; margin-left: 2px; }
  .btn.on { background: var(--db-active); }
  .stagetag { font-size: 0.6875rem; font-weight: 700; text-transform: uppercase; letter-spacing: .05em; padding: 1px 6px; border-radius: 4px; background: var(--db-active); color: var(--db-text-2); }
  .handmark { color: var(--db-highlight, var(--db-warn)); display: inline-flex; }
  .stage-grid { flex: 1 1 auto; }
  .empty-stage { align-self: center; justify-self: center; }
  .audience { flex: none; border-top: 1px solid var(--db-border); padding: 8px 14px 12px; background: var(--db-bg); }
  .alabel { font-size: 0.75rem; margin-bottom: 6px; }
  .arow { display: flex; gap: 8px; overflow-x: auto; }
  .arow :global(.person) { flex: none; width: 150px; height: 110px; }
  .stage-err { margin: 8px 14px 0; }
  .actbox { flex: 1; min-height: 0; display: flex; flex-direction: column; border-radius: var(--db-radius); overflow: hidden; background: var(--db-bg); border: 1px solid var(--db-border); }
  .actwrap { position: relative; }
  .actmenu { position: absolute; right: 0; top: calc(100% + 6px); z-index: 20; width: 280px; padding: 6px; border-radius: var(--db-radius); background: var(--db-surface); border: 1px solid var(--db-border); box-shadow: 0 8px 24px rgb(0 0 0 / .3); }
  .actmenu p { margin: 6px 8px; font-size: 0.8125rem; }
  .actmenu button { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; width: 100%; text-align: left; padding: 8px 10px; border: 0; border-radius: var(--db-radius-sm); background: none; color: var(--db-text); cursor: pointer; font: inherit; }
  .actmenu button:hover { background: var(--db-active); }
  .actmenu button .faint { font-size: 0.75rem; }
  .sound-note { display: inline-flex; align-items: center; gap: 5px; font-size: 0.8125rem; color: var(--db-text-2); background: var(--db-surface-2); border-radius: var(--db-radius-sm); padding: 2px 8px; }
</style>
