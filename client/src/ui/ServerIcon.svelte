<script lang="ts">
  // A server's picture in the speech-tail server shape, or its initials when it has none
  // (or the picture can't load, e.g. while offline).
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  let { server, size = 46, url = undefined }: { server: ServerState; size?: number; url?: string | null } = $props()
  const initials = (n: string) => (n || '?').split(/\s+/).map((w) => w[0]).join('').slice(0, 2).toUpperCase()
  let src = $derived(url !== undefined ? url : server.iconUrl(app.settings.reduceMotion))
  let broken = $state('')
</script>

{#if src && broken !== src}<img class="sico" src={src} alt="" style:width="{size}px" style:height="{size}px" onerror={() => (broken = src ?? '')} />
{:else}<span class="sico ini" style:width="{size}px" style:height="{size}px" style:font-size="{Math.round(size * 0.33)}px">{initials(server.server.name || server.hostPort)}</span>{/if}

<style>
  .sico { flex: none; display: block; object-fit: cover; border-radius: var(--db-shape-server); background: var(--db-surface-2); }
  .ini { display: grid; place-items: center; color: inherit; font-family: var(--db-font-name); font-weight: 600; background: inherit; }
</style>
