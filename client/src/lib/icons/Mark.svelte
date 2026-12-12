<script lang="ts">
  // Signal D, with theme contrast on the active tile.
  let { size = 28, mono = false }: { size?: number; mono?: boolean } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 100 100" fill="none" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  <path d="M14 78V22h27a28 28 0 0 1 0 56Z" stroke={mono ? 'currentColor' : 'var(--db-accent)'} stroke-width="15"/>
  <path d="M76 17q31 33 0 66" stroke={mono ? 'currentColor' : 'var(--db-highlight)'} stroke-width="11"/>
  <circle cx="40" cy="50" r="10" fill={mono ? 'currentColor' : 'var(--db-highlight)'}/>
</svg>
