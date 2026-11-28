<script lang="ts">
  // "Bot" next to the name of an account run by a program (its signed profile says so).
  import type { ServerState } from '../lib/state/server.svelte'
  let { server, token }: { server: ServerState; token: string } = $props()
</script>

{#if server.profiles[token]?.bot}<span class="bottag" title="This account is run by a program, not a person">Bot</span>{/if}

<style>
  .bottag { display: inline-block; margin-left: 6px; vertical-align: 1px; font: 700 0.625rem var(--db-font-name); text-transform: uppercase; letter-spacing: 0.05em;
    padding: 1px 5px; border-radius: var(--db-radius-sm); background: color-mix(in srgb, var(--db-info, #9db7d5) 28%, transparent); color: var(--db-text); }
</style>
