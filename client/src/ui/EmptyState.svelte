<script lang="ts">
  // One empty-state pattern (UX review P9): a small icon or the moth, one sentence, at most one button.
  import Icon from '../lib/icons/Icon.svelte'
  import Mascot from './Mascot.svelte'
  import type { MothPose } from '../lib/mascot'
  let { icon, moth, text, action, onaction }: { icon?: string; moth?: MothPose; text: string; action?: string; onaction?: () => void } = $props()
</script>

<div class="empty-state" data-testid="empty-state">
  {#if moth}<Mascot pose={moth} size={72} />{:else if icon}<span class="ic" aria-hidden="true"><Icon name={icon} size={22} /></span>{/if}
  <p>{text}</p>
  {#if action && onaction}<button class="btn small" onclick={onaction}>{action}</button>{/if}
</div>

<style>
  .empty-state { display: grid; justify-items: center; text-align: center; gap: 10px; padding: 36px 16px; color: var(--db-text-3); }
  .ic { width: 44px; height: 44px; border-radius: 50%; display: grid; place-items: center; background: var(--db-surface-2); color: var(--db-text-2); }
  p { margin: 0; max-width: 44ch; font-size: 0.875rem; }
</style>
