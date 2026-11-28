<script lang="ts">
  import BotTag from './BotTag.svelte'
  import NameText from './NameText.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Participant } from '../lib/voice/voice.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import Avatar from './Avatar.svelte'
  import SpeakingRing from './SpeakingRing.svelte'
  import { dbToAmp } from '../lib/voice/wavering'
  import { voice } from '../lib/voice/voice.svelte'
  import { screen } from '../lib/voice/screen.svelte'
  import { app } from '../lib/state/app.svelte'

  let { server, p, channel, onopen }: { server: ServerState; p: Participant; channel: number; onopen: (e: MouseEvent) => void } = $props()
  let mine = $derived(p.token === server.token)
  /** Watch: join the channel first if needed (streams are for people in the channel). */
  async function watch() {
    if (mine) return
    if (!screen.canWatch) { screen.error = screen.unsupported; return }
    if (voice.server !== server || voice.channelId !== channel) await voice.join(server, channel)
    if (voice.status !== 'connected') return
    app.activeHost = server.hostPort
    app.view = 'chat'
    screen.watch(p.token)
  }
  let muted = $derived(p.muted || p.server_muted)
  let deaf = $derived((p.deafened && !server.profiles[p.token]?.bot) || p.server_deafened) // bots only send: no mark
</script>

<div class="row">
<button class="peer" class:speaking={p.speaking && !muted} onclick={onopen} oncontextmenu={(e) => { e.preventDefault(); onopen(e) }}>
  <SpeakingRing speaking={p.speaking && !muted} size={22} level={mine && voice.transmitting ? dbToAmp(voice.level) : undefined}><Avatar {server} token={p.token} size={22} /></SpeakingRing>
  <span class="n" style:color={server.roleColor(p.token) || null}><NameText {server} token={p.token} fallbackColor={server.roleColor(p.token) || null} /></span><BotTag {server} token={p.token} />
  {#if server.activities[p.token]}<span class="st game" title={'Playing ' + server.activities[p.token].name}><Icon name="gamepad" size={14} /></span>{/if}
  {#if p.net}<span class="st net {p.net}" title={p.net === 'bad' ? 'Bad connection: their voice cuts out or lags' : 'Weak connection: their voice may cut out'}><Icon name="signal" size={14} /></span>{/if}
  {#if p.hand}<span class="st hand" title="Raised a hand"><Icon name="hand" size={14} /></span>{/if}
  {#if p.listener}<span class="st" title="In the audience (listening)"><Icon name="headphones" size={14} /></span>{/if}
  {#if p.server_muted}<span class="st srv" title="Muted by a moderator"><Icon name="mic-off" size={14} /></span>
  {:else if p.muted}<span class="st" title="Muted"><Icon name="mic-off" size={14} /></span>{/if}
  {#if p.server_deafened}<span class="st srv" title="Deafened by a moderator"><Icon name="headphones-off" size={14} /></span>
  {:else if deaf}<span class="st" title="Deafened"><Icon name="headphones-off" size={14} /></span>{/if}
</button>
{#if p.sharing}
  <button class="live" class:on={screen.stage === p.token} disabled={mine} onclick={watch}
    title={mine ? 'You are sharing your screen' : !screen.canWatch ? screen.unsupported : `Watch ${server.displayName(p.token)}'s screen`}>Live</button>
{/if}
</div>

<style>
  .row { display: flex; align-items: center; gap: 4px; }
  .net.weak { color: var(--db-warn); }
  .net.bad { color: var(--db-danger); }
  .live { flex: none; border: 0; border-radius: var(--db-radius-sm); padding: 1px 6px; font-size: 0.6875rem; font-weight: 700; letter-spacing: 0.03em; text-transform: uppercase; background: var(--db-accent); color: var(--db-bg); }
  .live:hover:not(:disabled) { filter: brightness(1.08); }
  .live.on { outline: 2px solid var(--db-text); outline-offset: 1px; }
  .live:disabled { cursor: default; opacity: 0.85; }
  .st.game { color: var(--db-ok); }
  .peer { display: flex; align-items: center; gap: 9px; width: 100%; border: 0; background: none; padding: 4px 8px; border-radius: var(--db-radius-sm); color: var(--db-text-2); text-align: left; font-size: 0.875rem; }
  .peer:hover { background: var(--db-hover); color: var(--db-text); }
  .n { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .st { display: inline-flex; color: var(--db-text-3); }
  .st.srv { color: var(--db-danger); }
  .st.hand { color: var(--db-highlight, var(--db-warn)); }
</style>
