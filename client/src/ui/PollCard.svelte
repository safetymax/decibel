<script lang="ts">
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Message } from '../lib/state/messages'
  import { P } from '../lib/perm'
  import Icon from '../lib/icons/Icon.svelte'

  let { server, m }: { server: ServerState; m: Message } = $props()
  let p = $derived(m.poll!)
  let now = $state(Date.now())
  $effect(() => { const t = setInterval(() => (now = Date.now()), 30_000); return () => clearInterval(t) })
  let closed = $derived(p.closes_at > 0 && p.closes_at <= now)
  let mine = $derived(p.options.map((o, i) => (o.tokens.includes(server.token) ? i : -1)).filter((i) => i >= 0))
  let canClose = $derived(!closed && (m.author === server.token || server.can(P.MANAGE_MESSAGES, m.channel_id)))
  let err = $state('')
  let busy = $state(false)
  const pct = (n: number) => (p.voters ? Math.round((n / p.voters) * 100) : 0)
  function left(ms: number) {
    const h = Math.round(ms / 3600_000)
    if (ms < 3600_000) return `${Math.max(1, Math.round(ms / 60_000))} min left`
    return h < 48 ? `${h} h left` : `${Math.round(h / 24)} days left`
  }
  async function pick(i: number) {
    if (closed || busy) return
    const next = p.multi ? (mine.includes(i) ? mine.filter((x) => x !== i) : [...mine, i]) : mine.includes(i) ? [] : [i]
    err = ''; busy = true
    try { const r = await server.conn.request<{ poll: any }>('poll.vote', { message_id: m.id, options: next }); m.poll = r.poll } catch (e: any) { err = e.msg ?? e.code }
    busy = false
  }
  async function close() {
    if (!confirm('Close this poll? Nobody can vote after that.')) return
    try { const r = await server.conn.request<{ poll: any }>('poll.close', { message_id: m.id }); m.poll = r.poll } catch (e: any) { err = e.msg ?? e.code }
  }
  const names = (toks: string[]) => toks.slice(0, 12).map((t) => server.displayName(t)).join(', ') + (toks.length > 12 ? ` and ${toks.length - 12} more` : '')
</script>

<div class="poll" class:closed>
  <div class="q"><Icon name="list" size={16} /> <b>{p.question}</b></div>
  <div class="hint faint">{closed ? 'Poll closed' : p.multi ? 'Pick as many as you like' : 'Pick one'} · click again to take it back</div>
  {#each p.options as o, i}
    <button class="opt" class:me={mine.includes(i)} disabled={closed || busy} onclick={() => pick(i)} title={o.tokens.length ? names(o.tokens) : 'No votes yet'}>
      <span class="bar" style:width="{pct(o.count)}%"></span>
      <span class="box">{#if p.multi}<span class="cb" class:on={mine.includes(i)}></span>{:else}<span class="rb" class:on={mine.includes(i)}></span>{/if}</span>
      <span class="t">{o.text}</span>
      <span class="n">{pct(o.count)}% · {o.count}</span>
    </button>
  {/each}
  <div class="foot faint">
    <span>{p.voters} {p.voters === 1 ? 'person' : 'people'} voted{#if !closed && p.closes_at}{' · '}{left(p.closes_at - now)}{/if}</span>
    {#if canClose}<button class="lnk" onclick={close}>Close poll</button>{/if}
  </div>
  {#if err}<div class="error-text">{err}</div>{/if}
</div>

<style>
  .poll { margin-top: 4px; max-width: 460px; padding: 12px; border-radius: var(--db-radius-lg); background: var(--db-surface-2); border: 1px solid var(--db-border); }
  .q { display: flex; align-items: center; gap: 6px; }
  .hint { font-size: 0.75rem; margin: 2px 0 8px; }
  .opt { position: relative; overflow: hidden; width: 100%; display: flex; align-items: center; gap: 8px; margin-top: 6px; padding: 8px 10px;
    border: 1px solid var(--db-border); border-radius: var(--db-radius); background: var(--db-surface); color: var(--db-text); text-align: left; cursor: pointer; }
  .opt:disabled { cursor: default; }
  .opt.me { border-color: var(--db-accent); }
  .bar { position: absolute; inset: 0 auto 0 0; background: var(--db-accent-soft); transition: width 200ms ease; }
  .box, .t, .n { position: relative; }
  .t { flex: 1; min-width: 0; }
  .n { font-size: 0.75rem; color: var(--db-text-2); }
  .rb, .cb { display: inline-block; width: 14px; height: 14px; border: 2px solid var(--db-text-3); }
  .rb { border-radius: 50%; }
  .cb { border-radius: 4px; }
  .rb.on, .cb.on { border-color: var(--db-accent); background: var(--db-accent); }
  .closed .opt.me { border-color: var(--db-text-3); }
  .foot { display: flex; justify-content: space-between; align-items: center; font-size: 0.75rem; margin-top: 8px; }
  .lnk { border: 0; background: none; color: var(--db-text-2); text-decoration: underline; cursor: pointer; font: inherit; }
  @media (prefers-reduced-motion: reduce) { .bar { transition: none; } }
</style>
