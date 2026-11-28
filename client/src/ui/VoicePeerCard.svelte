<script lang="ts">
  import type { ServerState } from '../lib/state/server.svelte'
  import { voice } from '../lib/voice/voice.svelte'
  import { P } from '../lib/perm'
  import Avatar from './Avatar.svelte'
  import Icon from '../lib/icons/Icon.svelte'

  let { server, token, channel, x, y, onclose }: { server: ServerState; token: string; channel: number; x: number; y: number; onclose: () => void } = $props()
  let p = $derived(server.voice[channel]?.find((q) => q.token === token))
  let self = $derived(token === server.you.token)
  let vol = $state(Math.round(voice.volume(token) * 100))
  let err = $state('')
  let moving = $state(false)
  let others = $derived(server.channels.filter((c) => c.kind === 'voice' && c.id !== channel))
  const left = Math.min(x, (typeof window !== 'undefined' ? window.innerWidth : 1000) - 280)
  const top = Math.min(y, (typeof window !== 'undefined' ? window.innerHeight : 800) - 320)

  let onStage = $derived(!!server.channels.find((c) => c.id === channel)?.stage)
  async function stageSpeaker(on: boolean) {
    err = ''
    try { await server.conn.request('stage.speaker', { token, on }); onclose() } catch (e: any) { err = e?.msg ?? 'That did not work.' }
  }
  async function mod(action: string, extra: Record<string, unknown> = {}) {
    err = ''
    try { await server.conn.request('voice.mod', { token, action, ...extra }); if (action === 'disconnect' || action === 'move') onclose() }
    catch (e: any) { err = e?.msg ?? 'That did not work.' }
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onclose()} />
<button class="scrim" aria-label="Close" onclick={onclose}></button>
<div class="card" style:left="{left}px" style:top="{top}px" role="dialog" aria-label="Voice options">
  <div class="head">
    <Avatar {server} {token} size={36} />
    <div class="n">{server.displayName(token)}</div>
  </div>
  {#if !self}
    <label class="vol">
      <span>Volume <b>{vol}%</b></span>
      <input type="range" min="0" max="200" step="5" bind:value={vol} oninput={() => voice.setVolume(token, vol / 100)} />
    </label>
    <p class="faint hint">Only changes what you hear.</p>
  {:else}
    <p class="faint hint">This is you. Mute and deafen are next to your name at the bottom.</p>
  {/if}
  {#if p && (server.can(P.MUTE_MEMBERS, channel) || server.can(P.DEAFEN_MEMBERS, channel) || server.can(P.MOVE_MEMBERS, channel)) && !self}
    <div class="sep">Moderation</div>
    {#if onStage && server.can(P.MUTE_MEMBERS, channel)}
      <button class="row" onclick={() => stageSpeaker(!!p.listener)}><Icon name={p.listener ? 'stage' : 'users'} size={16} /> {p.listener ? (p.hand ? 'Invite to speak (hand raised)' : 'Invite to speak') : 'Move to the audience'}</button>
    {/if}
    {#if server.can(P.MUTE_MEMBERS, channel)}
      <button class="row" onclick={() => mod(p.server_muted ? 'unmute' : 'mute')}><Icon name="mic-off" size={16} /> {p.server_muted ? 'Allow speaking again' : 'Mute for everyone'}</button>
    {/if}
    {#if server.can(P.DEAFEN_MEMBERS, channel)}
      <button class="row" onclick={() => mod(p.server_deafened ? 'undeafen' : 'deafen')}><Icon name="headphones-off" size={16} /> {p.server_deafened ? 'Allow hearing again' : 'Deafen'}</button>
    {/if}
    {#if server.can(P.MOVE_MEMBERS, channel)}
      {#if others.length}<button class="row" onclick={() => (moving = !moving)}><Icon name="move" size={16} /> Move to…</button>{/if}
      {#if moving}
        <div class="moves">{#each others as c (c.id)}<button class="row sub" onclick={() => mod('move', { channel_id: c.id })}><Icon name="speaker" size={14} /> {c.name}</button>{/each}</div>
      {/if}
      <button class="row danger" onclick={() => mod('disconnect')}><Icon name="phone-off" size={16} /> Disconnect from voice</button>
    {/if}
  {/if}
  {#if err}<p class="err">{err}</p>{/if}
</div>

<style>
  .scrim { position: fixed; inset: 0; background: none; border: 0; z-index: 40; cursor: default; }
  .card { position: fixed; z-index: 41; width: 260px; background: var(--db-rail); border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); padding: 12px; box-shadow: var(--db-shadow); }
  .head { display: flex; align-items: center; gap: 10px; margin-bottom: 10px; }
  .n { font-weight: 700; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .vol { display: grid; gap: 6px; font-size: 0.8125rem; color: var(--db-text-2); }
  .vol b { font-variant-numeric: tabular-nums; color: var(--db-text); }
  .vol input { width: 100%; accent-color: var(--db-accent); }
  .hint { font-size: 0.75rem; margin: 4px 0 0; }
  .sep { font-size: 0.6875rem; font-weight: 700; text-transform: uppercase; letter-spacing: .08em; color: var(--db-text-3); margin: 12px 0 4px; }
  .row { display: flex; align-items: center; gap: 8px; width: 100%; border: 0; background: none; padding: 7px 8px; border-radius: var(--db-radius-sm); color: var(--db-text-2); text-align: left; font-size: 0.875rem; }
  .row:hover { background: var(--db-hover); color: var(--db-text); }
  .row.sub { padding-left: 24px; font-size: 0.8125rem; }
  .danger { color: var(--db-danger); }
  .err { color: var(--db-danger); font-size: 0.8125rem; margin: 6px 0 0; }
</style>
