<script lang="ts">
  // "Send later" popover over the composer: quick picks or a custom time. The text is sent by the
  // server at that time (lib/sendlater.ts). Esc or a click outside closes it.
  import { quickTimes, timeProblem, localInput } from '../lib/sendlater'
  let { onpick, onclose }: { onpick: (at: number) => void; onclose: () => void } = $props()
  const quick = quickTimes(new Date())
  let custom = $state(localInput(Date.now() + 2 * 3600_000))
  let err = $state('')
  function pickCustom() { const at = new Date(custom).getTime(); err = timeProblem(at); if (!err) onpick(at) }
</script>

<div class="later menu-pop" role="dialog" aria-label="Send later" tabindex="-1" onkeydown={(e) => { if (e.key === 'Escape') { e.stopPropagation(); onclose() } }}>
  <div class="faint head">Send later</div>
  {#each quick as q (q.label)}<button class="item" onclick={() => onpick(q.at)}>{q.label}</button>{/each}
  <div class="custom">
    <input class="input" type="datetime-local" aria-label="Pick a date and time" bind:value={custom} />
    <button class="btn small primary" onclick={pickCustom}>Schedule</button>
  </div>
  {#if err}<p class="error-text small">{err}</p>{/if}
  <p class="faint small">This server sends it then, as you. You can cancel it until then.</p>
</div>
<button class="scrim" aria-label="Close" onclick={onclose}></button>

<style>
  .later { position: absolute; right: 8px; bottom: calc(100% + 6px); z-index: 30; width: 280px; padding: 6px; background: var(--db-rail); border: 1px solid var(--db-border); border-radius: var(--db-radius); box-shadow: var(--db-shadow); display: grid; gap: 2px; }
  .head { font-size: 0.6875rem; text-transform: uppercase; letter-spacing: .06em; padding: 4px 8px; }
  .item { text-align: left; border: 0; background: none; padding: 7px 8px; border-radius: var(--db-radius-sm); color: var(--db-text); cursor: pointer; }
  .item:hover { background: var(--db-hover); }
  .custom { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px; padding: 6px 4px 2px; border-top: 1px solid var(--db-border); margin-top: 4px; }
  .custom .input { flex: 1 1 100%; min-width: 0; box-sizing: border-box; }
  .small { font-size: 0.75rem; margin: 4px 6px; }
  .scrim { position: fixed; inset: 0; z-index: 29; background: none; border: 0; cursor: default; }
</style>
