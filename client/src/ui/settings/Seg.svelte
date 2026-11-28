<script lang="ts" generics="T extends string">
  // A small two-to-four choice picker (radio group).
  let { value, options, label, onchange }: { value: T; options: [T, string][]; label: string; onchange: (v: T) => void } = $props()
</script>

<div class="seg" role="radiogroup" aria-label={label}>
  {#each options as [v, text] (v)}
    <button role="radio" aria-checked={value === v} class:on={value === v} onclick={() => onchange(v)}>{text}</button>
  {/each}
</div>

<style>
  .seg { display: inline-flex; background: var(--db-surface-2); border-radius: var(--db-radius); padding: 3px; gap: 2px; }
  .seg button { border: 0; background: none; padding: 5px 12px; border-radius: 6px; color: var(--db-text-2); font-size: 0.875rem; }
  .seg button:hover { color: var(--db-text); }
  .seg button.on { background: var(--db-surface-3); color: var(--db-text); font-weight: 600; }
</style>
