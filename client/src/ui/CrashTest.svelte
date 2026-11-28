<script lang="ts">
  // Debug only: window.decibel.debug.crash() makes this throw while rendering, to check the error screen.
  import { app } from '../lib/state/app.svelte'
  $effect.pre(() => { if (app.debugCrash) { app.debugCrash = false; throw new Error('Test crash (window.decibel.debug.crash)') } })
</script>
