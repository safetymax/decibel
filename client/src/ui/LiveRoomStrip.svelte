<script lang="ts">
  // Home's featured live room (Poster strip): coral paper, plum ink, upright names, one clear action.
  // The action follows the real voice semantics: "Join" only when the server allows it, "Return to call"
  // when you are already in this room. Nothing here joins, mutes or shares by itself.
  import type { ServerState, Channel } from '../lib/state/server.svelte'
  import { voice, type Participant } from '../lib/voice/voice.svelte'
  import { screen } from '../lib/voice/screen.svelte'
  import { app } from '../lib/state/app.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import Avatar from './Avatar.svelte'
  import SpeakingRing from './SpeakingRing.svelte'
  import ServerIcon from './ServerIcon.svelte'

  let { s, ch, people, here, canJoin, names }: { s: ServerState; ch: Channel; people: Participant[]; here: boolean; canJoin: boolean; names: string } = $props()
  const MAX = 8
  let voiceState = $derived(here ? ({ connecting: 'Connecting…', reconnecting: 'Reconnecting…', failed: 'Voice failed', connected: 'You’re in this call', idle: 'You’re in this call' } as Record<string, string>)[voice.status] ?? 'You’re in this call' : 'Live now')
  function returnToCall() { app.activeHost = s.hostPort; app.view = 'chat'; screen.room = true }
</script>

<li class="vcard feature" class:here>
  <div class="f-main">
    <p class="f-kicker"><span class="dot" aria-hidden="true"></span><span>{voiceState}</span><span class="sep" aria-hidden="true">·</span><span class="srv"><span class="mini-srv"><ServerIcon server={s} size={18} /></span>{s.server.name}</span></p>
    <h3 class="f-room"><Icon name="speaker" size={20} /> <span class="rn">{ch.name}</span></h3>
    <div class="f-people">
      <div class="people">
        {#each people.slice(0, MAX) as p (p.token)}
          <span class="pp" title={s.displayName(p.token)}><SpeakingRing speaking={p.speaking && !p.muted && !p.server_muted} size={36}><Avatar server={s} token={p.token} size={36} /></SpeakingRing></span>
        {/each}
        {#if people.length > MAX}<span class="more">+{people.length - MAX}<span class="vh"> more</span></span>{/if}
      </div>
      <small class="f-names">{names} <span class="cnt">· {people.length} in voice</span></small>
    </div>
  </div>
  <span class="f-motif" aria-hidden="true">live</span>
  <div class="f-act">
    {#if here}
      <span class="tag ok"><Icon name="check" size={12} /> You’re here</span>
      <button class="btn primary" onclick={returnToCall}><Icon name="speaker" size={16} /> Return to call</button>
    {:else if canJoin}
      <button class="btn primary" aria-label="Join {ch.name} on {s.server.name}" onclick={() => voice.join(s, ch.id)}><Icon name="speaker" size={16} /> Join</button>
    {:else}
      <span class="f-note">{s.voiceEnabled ? 'You don’t have permission to join this room' : 'Voice isn’t available on this server'}</span>
    {/if}
  </div>
</li>

<style>
  .feature {
    --pc: var(--db-poster, #ff8069); --pi: var(--db-poster-ink, #29162a); --pp: var(--db-poster-paper, #ffe8b2);
    /* Local re-mapping so shared controls (primary button, focus ring, speaking ring, tags) read as ink on coral. */
    --db-accent: var(--pi); --db-accent-text: var(--pp); --db-ok: var(--pi);
    --db-text: var(--pi); --db-text-2: var(--pi); --db-text-3: var(--pi);
    --db-border: color-mix(in srgb, var(--pi) 30%, transparent); --db-hover: rgba(41, 22, 42, 0.08); --db-surface-3: rgba(41, 22, 42, 0.12);
    position: relative; overflow: hidden; list-style: none;
    display: grid; grid-template-columns: minmax(0, 1fr) auto auto; align-items: center; gap: 12px 20px;
    padding: 16px 20px; border-radius: 16px; background: var(--pc); color: var(--pi);
  }
  .feature :global(:focus-visible) { outline: 2px solid var(--pi); outline-offset: 2px; }
  .f-main { min-width: 0; display: grid; gap: 6px; }
  .f-kicker { margin: 0; display: flex; align-items: center; gap: 6px; flex-wrap: wrap; font-size: 0.75rem; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--pi); box-shadow: 0 0 0 3px color-mix(in srgb, var(--pi) 18%, transparent); }
  .srv { display: inline-flex; align-items: center; gap: 6px; min-width: 0; text-transform: none; letter-spacing: 0; font-weight: 700; overflow-wrap: anywhere; }
  .mini-srv { display: inline-flex; }
  .f-room { margin: 0; display: flex; align-items: center; gap: 8px; min-width: 0; font: 650 1.5rem/1.15 var(--db-font-display); letter-spacing: -0.02em; }
  .f-room :global(svg) { flex: none; }
  .rn { min-width: 0; overflow-wrap: anywhere; }
  .f-people { display: flex; align-items: center; gap: 4px 12px; flex-wrap: wrap; min-width: 0; }
  .people { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; padding: 4px 0; }
  .pp { display: inline-flex; }
  .more { font-size: 0.8125rem; font-weight: 700; padding: 2px 8px; border-radius: 999px; border: 1.5px solid var(--pi); }
  .vh { position: absolute; width: 1px; height: 1px; margin: -1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  .f-names { font-size: 0.875rem; font-weight: 600; min-width: 0; overflow-wrap: anywhere; }
  .cnt { font-weight: 400; }
  .f-act { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; justify-content: flex-end; }
  .f-act .btn { min-height: 40px; padding: 8px 16px; font-weight: 700; }
  .f-act .btn.primary { background: var(--pi); color: var(--pp); }
  .f-act .btn.primary:hover { filter: none; background: color-mix(in srgb, var(--pi) 88%, var(--pc)); }
  .tag.ok { color: var(--pi); background: transparent; border: 1.5px solid var(--pi); font-weight: 700; }
  .f-note { font-size: 0.875rem; font-weight: 600; max-width: 22ch; text-align: right; }
  /* Decorative cropped italic: sits between copy and action, never under either. */
  .f-motif {
    align-self: stretch; display: flex; align-items: center; margin-block: -24px; pointer-events: none; user-select: none;
    font-family: var(--db-font-display); font-style: italic; font-weight: 850; font-synthesis: none;
    font-variation-settings: 'opsz' 144, 'SOFT' 90, 'WONK' 1;
    font-size: 5.5rem; line-height: 0.98; letter-spacing: -0.07em; padding-right: 0.08em;
    color: color-mix(in srgb, var(--pi) 16%, var(--pc)); transform: rotate(-5deg);
  }
  @media (max-width: 900px) { .f-motif { display: none; } .feature { grid-template-columns: minmax(0, 1fr) auto; } }
  @media (max-width: 560px) { .feature { grid-template-columns: 1fr; } .f-act { justify-content: flex-start; } .f-note { text-align: left; } }
</style>
