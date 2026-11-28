<script lang="ts">
  import { CHANGELOG } from '../lib/changelog'
</script>

{#each CHANGELOG as r (r.version)}
  <section class="rel">
    <h3>{r.version} <small class="faint">{new Date(r.date).toLocaleDateString([], { year: 'numeric', month: 'long', day: 'numeric' })}</small>{#if r.big}<span class="tag">Big update</span>{/if}</h3>
    {#if r.title}<p class="t">{r.title}</p>{/if}
    <ul>
      {#each r.highlights ?? [] as h}<li><b>{h.title}:</b> {h.text}</li>{/each}
      {#each r.changes as c}<li>{c}</li>{/each}
    </ul>
  </section>
{/each}

<style>
  .rel { border-top: 1px solid var(--db-border); padding: 12px 0 4px; }
  h3 { margin: 0 0 4px; display: flex; align-items: baseline; gap: 10px; font: 600 1.0625rem var(--db-font-display); }
  h3 small { font: 400 0.8125rem var(--db-font); }
  .t { margin: 0 0 4px; font-weight: 600; }
  ul { margin: 4px 0 8px; padding-left: 20px; display: grid; gap: 4px; color: var(--db-text-2); }
  .tag { font: 600 0.6875rem var(--db-font); }
</style>
