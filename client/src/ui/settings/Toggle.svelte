<script lang="ts">
  // A switch for on/off settings (a real checkbox underneath, so labels and keyboard work).
  let { checked = false, disabled = false, label, onchange }: { checked?: boolean; disabled?: boolean; label: string; onchange: (on: boolean) => void } = $props()
</script>

<label class="sw" class:on={checked} class:disabled>
  <input type="checkbox" role="switch" aria-label={label} {checked} {disabled} onchange={(e) => onchange((e.target as HTMLInputElement).checked)} />
  <span class="knob"></span>
</label>

<style>
  .sw { position: relative; display: inline-block; width: 40px; height: 22px; flex: none; cursor: pointer; }
  .sw input { position: absolute; inset: 0; opacity: 0; margin: 0; cursor: inherit; }
  .knob { position: absolute; inset: 0; border-radius: 11px; background: var(--db-surface-3); transition: background var(--db-transition); pointer-events: none; }
  .knob::after { content: ''; position: absolute; top: 3px; left: 3px; width: 16px; height: 16px; border-radius: 50%; background: var(--db-text-2); transition: transform var(--db-transition), background var(--db-transition); }
  .on .knob { background: var(--db-accent); }
  .on .knob::after { transform: translateX(18px); background: var(--db-bg); }
  .sw input:focus-visible + .knob { outline: 2px solid var(--db-accent); outline-offset: 2px; }
  .disabled { opacity: 0.5; cursor: not-allowed; }
</style>
