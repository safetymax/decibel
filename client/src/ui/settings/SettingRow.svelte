<script lang="ts">
  import type { Snippet } from 'svelte'
  // One setting: a title, a plain explanation of what it does, and its control on the right.
  let { title, desc = '', children, below }: { title: string; desc?: string; children?: Snippet; below?: Snippet } = $props()
</script>

<div class="row">
  <div class="txt"><b>{title}</b>{#if desc}<small>{desc}</small>{/if}</div>
  {#if children}<div class="ctl">{@render children()}</div>{/if}
</div>
{#if below}<div class="below">{@render below()}</div>{/if}

<style>
  .row { display: flex; gap: 16px; align-items: center; justify-content: space-between; padding: 12px 0; border-top: 1px solid var(--db-border); }
  .txt { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .txt small { color: var(--db-text-3); font-size: 0.8125rem; line-height: 1.4; }
  .ctl { flex: none; display: flex; gap: 8px; align-items: center; }
  .below { padding: 0 0 12px; }
</style>
