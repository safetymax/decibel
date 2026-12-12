<script lang="ts">
  import type { Release } from '../lib/changelog'
  import { app } from '../lib/state/app.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import Mark from '../lib/icons/Mark.svelte'
  import Mascot from './Mascot.svelte'
  let { release, onclose }: { release: Release; onclose: () => void } = $props()
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onclose()} />
<div class="scrim" role="presentation" onclick={onclose}></div>
<div class="dlg" role="dialog" aria-modal="true" aria-label="What's new">
  <header>
    {#if app.settings.mascot === 'off'}<Mark size={30} mono />{:else}<Mascot pose={release.moth ?? 'hello'} size={76} />{/if}
    <div><div class="kicker">What's new in {release.version}</div><h2>{release.title ?? 'New in Decibel'}</h2></div>
  </header>
  <ul class="hl">
    {#each release.highlights ?? [] as h}
      <li><span class="ico"><Icon name={h.icon} size={20} /></span><span><b>{h.title}</b><br /><small>{h.text}</small></span></li>
    {/each}
  </ul>
  <footer>
    <button class="btn" onclick={() => { onclose(); app.openSettings('whatsnew') }}>See all changes</button>
    <button class="btn primary" onclick={onclose}>Got it</button>
  </footer>
</div>

<style>
  .scrim { position: fixed; inset: 0; background: rgba(5, 3, 10, 0.55); z-index: 90; }
  .dlg { position: fixed; z-index: 91; left: 50%; top: 50%; transform: translate(-50%, -50%); width: min(560px, calc(100vw - 32px)); max-height: calc(100vh - 64px); overflow-y: auto;
    background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); box-shadow: var(--db-shadow); padding: 22px 24px 18px; }
  header { display: flex; gap: 14px; align-items: center; margin: -22px -24px 18px; padding: 20px 24px;
    background: var(--db-poster); color: var(--db-poster-ink); overflow-wrap: anywhere; }
  .kicker { font-size: 0.75rem; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; color: inherit; }
  h2 { margin: 2px 0 0; font: italic 800 2rem/1.05 var(--db-font-display); letter-spacing: -.04em; }
  .hl { list-style: none; margin: 0; padding: 0; display: grid; gap: 12px; }
  .hl li { display: flex; gap: 12px; align-items: flex-start; }
  .ico { width: 38px; height: 38px; flex: none; display: grid; place-items: center; border-radius: var(--db-radius); background: var(--db-accent-soft); color: var(--db-accent); }
  small { color: var(--db-text-2); font-size: 0.8438rem; }
  footer { display: flex; justify-content: flex-end; gap: 8px; margin-top: 20px; }
</style>
