<script lang="ts">
  import BotTag from './BotTag.svelte'
  import NameText from './NameText.svelte'
  import Nameplate from './Nameplate.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import Avatar from './Avatar.svelte'
  import MemberCard from './MemberCard.svelte'

  let { server }: { server: ServerState } = $props()
  let card = $state<{ token: string; x: number; y: number } | null>(null)

  let groups = $derived.by(() => {
    const hoisted = server.roles.filter((r) => r.id !== 0 && r.color).sort((a, b) => b.position - a.position)
    const all = Object.values(server.members)
    const online = all.filter((m) => server.online.includes(m.token))
    const offline = all.filter((m) => !server.online.includes(m.token))
    const out: { title: string; tokens: string[] }[] = []
    const used = new Set<string>()
    for (const r of hoisted) {
      const t = online.filter((m) => m.roles.includes(r.id) && !used.has(m.token)).map((m) => m.token)
      t.forEach((x) => used.add(x))
      if (t.length) out.push({ title: r.name, tokens: t })
    }
    const rest = online.filter((m) => !used.has(m.token)).map((m) => m.token)
    if (rest.length) out.push({ title: 'Online', tokens: rest })
    if (offline.length) out.push({ title: 'Offline', tokens: offline.map((m) => m.token) })
    for (const g of out) g.tokens.sort((a, b) => server.displayName(a).localeCompare(server.displayName(b)))
    return out
  })
</script>

<aside class="members" aria-label="Members">
  {#each groups as g (g.title)}
    <h3>{g.title} <span>{g.tokens.length}</span></h3>
    {#each g.tokens as t (t)}
      {@const p = server.profiles[t]}
      <button class="m" class:off={g.title === 'Offline'} onclick={(e) => (card = { token: t, x: e.clientX, y: e.clientY })} oncontextmenu={(e) => { e.preventDefault(); card = { token: t, x: e.clientX, y: e.clientY } }}>
        <Nameplate {server} token={t} />
        <Avatar {server} token={t} size={32} ring />
        <span class="txt">
          <span class="n" style:color={server.roleColor(t) || null}><NameText {server} token={t} fallbackColor={server.roleColor(t) || null} />{#if server.members[t]?.owner}<span class="owner" title="Server owner">Owner</span>{/if}<BotTag {server} token={t} /></span>
          {#if server.activities[t]}<span class="st play"><Icon name="gamepad" size={12} /> {server.activities[t].name}</span>
          {:else if p?.status}<span class="st faint">{p.status}</span>{/if}
        </span>
      </button>
    {/each}
  {/each}
</aside>
{#if card}<MemberCard {server} token={card.token} x={card.x} y={card.y} onclose={() => (card = null)} />{/if}

<style>
  .st.play { color: var(--db-ok); display: inline-flex; align-items: center; gap: 4px; }
  .members { width: var(--db-members-width); flex: none; background: var(--db-surface); overflow-y: auto; padding: 8px; }
  h3 { font-size: 0.6875rem; text-transform: uppercase; letter-spacing: 0.08em; color: var(--db-text-3); margin: 12px 8px 2px; }
  h3 span { font-weight: 400; }
  .m { position: relative; isolation: isolate; display: flex; align-items: center; gap: 10px; width: 100%; border: 0; background: none; padding: 3px 8px; border-radius: var(--db-radius-sm); text-align: left; }
  .m > :global(:not(.plate)) { position: relative; z-index: 1; }
  .m:hover { background: var(--db-hover); }
  .m.off { opacity: 0.62; } /* readable in Dawn too (UX review P7) */
  .txt { min-width: 0; display: flex; flex-direction: column; line-height: 1.2; }
  .n { font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* A small tag like 'Bot' (UX review B5: it read 'Mira(owner)'). */
  .owner { display: inline-block; margin-left: 6px; vertical-align: 1px; font: 700 0.625rem var(--db-font-name); text-transform: uppercase; letter-spacing: 0.05em; padding: 1px 5px; border-radius: var(--db-radius-sm); background: color-mix(in srgb, var(--db-highlight) 22%, transparent); color: var(--db-text); }
  .st { font-size: 0.75rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
