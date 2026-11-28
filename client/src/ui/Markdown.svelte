<script lang="ts">
  import { openExternal } from '../lib/net/external'
  import type { MdNode } from '../lib/markdown'
  import type { ServerState } from '../lib/state/server.svelte'
  import Self from './Markdown.svelte'
  import MothReaction from './MothReaction.svelte'
  import { highlight } from '../lib/highlight'
  import { app } from '../lib/state/app.svelte'
  let { nodes, server }: { nodes: MdNode[]; server?: ServerState | null } = $props()
  let revealed = $state<Record<number, boolean>>({})
  const emojiHash = (n: string) => server?.emoji.find((e) => e.name === n)?.hash
  let copied = $state<number | null>(null)
  function copy(i: number, text: string) {
    navigator.clipboard?.writeText(text).then(() => { copied = i; setTimeout(() => { if (copied === i) copied = null }, 1500) }).catch(() => {})
  }
</script>

{#each nodes as n, i}
  {#if n.type === 'text'}{n.text}{:else if n.type === 'br'}<br />{:else if n.type === 'code'}<code>{n.text}</code>
  {:else if n.type === 'pre'}<div class="codeblock"><div class="cb-bar">{#if n.lang}<span class="cb-lang">{n.lang}</span>{/if}<button class="cb-copy" onclick={() => copy(i, n.text)}>{copied === i ? 'Copied' : 'Copy'}</button></div><pre><code>{#each highlight(n.text, n.lang ?? '') as t}{#if t.k === 'plain'}{t.v}{:else}<span class="t-{t.k}">{t.v}</span>{/if}{/each}</code></pre></div>
  {:else if n.type === 'a'}<a href={n.href} target="_blank" rel="noopener noreferrer nofollow" onclick={(e) => { if (openExternal(n.href)) e.preventDefault() }}>{n.text}</a>
  {:else if n.type === 'moth'}<span class="moth-emote" title={n.token}><MothReaction e={n.token} size={26} /></span>
  {:else if n.type === 'emoji'}{@const h = emojiHash(n.name)}{#if h}<img class="emoji" src={server?.fileUrl(h)} alt={`:${n.name}:`} title={`:${n.name}:`} />{:else}:{n.name}:{/if}
  {:else if n.type === 'channel'}{@const ch = server?.channels.find((c) => c.id === n.id)}{#if ch && server}<button class="mention chan" title={`Open #${ch.name}`} onclick={() => app.openChannel(server!, ch.id)}>#{ch.name}</button>{:else}<span class="mention chan gone">#deleted-channel</span>{/if}
  {:else if n.type === 'mention'}{#if n.token === 'everyone' || n.token === 'here'}<span class="mention me">@{n.token}</span>{:else}<span class="mention" class:me={n.token === server?.token}>@{server?.displayName(n.token) ?? 'someone'}</span>{/if}
  {:else if n.type === 'b'}<strong><Self nodes={n.children} {server} /></strong>
  {:else if n.type === 'i'}<em><Self nodes={n.children} {server} /></em>
  {:else if n.type === 'quote'}<blockquote><Self nodes={n.children} {server} /></blockquote>
  {:else if n.type === 'spoiler'}<button class="spoiler" class:shown={revealed[i]} onclick={() => (revealed[i] = true)} title={revealed[i] ? '' : 'Click to reveal'}><Self nodes={n.children} {server} /></button>
  {/if}
{/each}

<style>
  code { font-family: var(--db-font-mono); font-size: 0.88em; background: var(--db-surface-2); padding: 1px 5px; border-radius: 4px; }
  pre { background: var(--db-surface-2); border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 10px 12px; overflow-x: auto; margin: 4px 0; }
  pre code { background: none; padding: 0; }
  .codeblock { position: relative; margin: 4px 0; }
  .codeblock pre { margin: 0; padding-bottom: 28px; }
  .cb-bar { position: absolute; bottom: 5px; left: 10px; right: 6px; display: flex; align-items: center; gap: 8px; pointer-events: none; }
  .cb-lang { font: 0.75rem var(--db-font-mono); color: var(--db-text-3); }
  .cb-copy { margin-left: auto; pointer-events: auto; font: 0.75rem var(--db-font); color: var(--db-text-2); background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius-sm); padding: 1px 8px; cursor: pointer; }
  .cb-copy:hover { color: var(--db-text); }
  .t-kw { color: var(--db-accent); }
  .t-str { color: var(--db-ok); }
  .t-com { color: var(--db-text-3); font-style: italic; }
  .t-num, .t-lit { color: var(--db-highlight); }
  .t-fn { color: var(--db-info); }
  blockquote { margin: 2px 0; padding-left: 10px; border-left: 3px solid var(--db-surface-3); color: var(--db-text-2); }
  .emoji { width: 22px; height: 22px; object-fit: contain; vertical-align: -5px; }
  .mention { background: var(--db-accent-soft); color: var(--db-accent); border-radius: 4px; padding: 0 3px; font-weight: 500; }
  .mention.me { background: var(--db-mention); color: var(--db-highlight); }
  .spoiler { border: 0; padding: 0 3px; border-radius: 4px; background: var(--db-surface-3); color: transparent; font: inherit; }
  .spoiler :global(*) { visibility: hidden; }
  .spoiler.shown { background: var(--db-surface-2); color: inherit; cursor: text; }
  .spoiler.shown :global(*) { visibility: visible; }
  .chan { border: 0; font: inherit; cursor: pointer; }
  .chan.gone { cursor: default; opacity: 0.7; }
  .moth-emote { display: inline-flex; vertical-align: -0.45em; margin: 0 1px; }
</style>
