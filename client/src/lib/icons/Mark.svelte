<script lang="ts">
  // The Decibel Ripple mark (brand/mark.svg), colored by theme tokens.
  let { size = 28, mono = false }: { size?: number; mono?: boolean } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 128 128" fill="none" stroke-linecap="round" aria-hidden="true">
  <ellipse cx="38" cy="64" rx="11" ry="12" fill={mono ? 'currentColor' : 'var(--db-accent)'} />
  <path d="M40 36a28 28 0 0 1 0 56" stroke={mono ? 'currentColor' : 'var(--db-highlight)'} stroke-width="10" />
  <path d="M40 16a48 48 0 0 1 0 96" stroke={mono ? 'currentColor' : 'var(--db-accent)'} stroke-width="10" />
</svg>
