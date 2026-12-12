<script lang="ts">
  // First steps on Home for new people: four plain tasks, each with a button, ticked off by what you
  // actually did. Disappears when all are done or when dismissed.
  import { app } from '../lib/state/app.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  let steps = $derived([
    { id: 'pic', done: !!app.myProfile?.main?.avatar, title: 'Add a profile picture', text: 'So friends recognize you in chat and voice.', act: 'Open profile', go: () => (app.view = 'profile') },
    { id: 'voice', done: !!app.settings.triedVoice, title: 'Join a voice channel', text: 'Click a voice channel on a server. Test your microphone in Settings > Voice first if you like.', act: 'Voice settings', go: () => (app.homeView = { kind: 'setup', section: 'voice' }) },
    { id: 'friend', done: Object.values(app.dm?.friends ?? {}).some((f) => f.state === 'friend'), title: 'Add a friend', text: 'Friends can message you privately, even without a shared server.', act: 'Friends', go: () => (app.homeView = { kind: 'friends' }) },
    { id: 'backup', done: !!app.settings.backedUp, title: 'Back up your account', text: 'Your account lives on this device. A backup file brings it back if the device breaks.', act: 'Back up', go: () => (app.homeView = { kind: 'setup', section: 'accounts' }) },
  ])
  let left = $derived(steps.filter((s) => !s.done).length)
  // Half done: shrink to one slim line (the next step + Show all), so Home stays about people.
  let slim = $derived(left <= steps.length / 2)
  let open = $state(false)
  let next = $derived(steps.find((s) => !s.done))
</script>

{#if left > 0 && !app.settings.hideChecklist && slim && !open && next}
  <section class="check slimline" aria-label="First steps">
    <span class="faint small">First steps {steps.length - left} of {steps.length}</span>
    <span class="bar mini" aria-hidden="true"><i style:width="{((steps.length - left) / steps.length) * 100}%"></i></span>
    <span class="nx">Next: <button class="lnk" onclick={next.go}>{next.title}</button></span>
    <span class="grow"></span>
    <button class="lnk faint small" onclick={() => (open = true)}>Show all</button>
    <button class="icon-btn" title="Hide first steps" aria-label="Hide first steps" onclick={() => app.set('hideChecklist', true)}><Icon name="x" size={14} /></button>
  </section>
{:else if left > 0 && !app.settings.hideChecklist}
  <section class="check" aria-label="First steps">
    <div class="hd"><h2>First steps</h2><span class="faint small">{steps.length - left} of {steps.length} done</span><span class="grow"></span>
      <button class="icon-btn" title="Hide first steps" aria-label="Hide first steps" onclick={() => app.set('hideChecklist', true)}><Icon name="x" size={14} /></button></div>
    <div class="bar" aria-hidden="true"><i style:width="{((steps.length - left) / steps.length) * 100}%"></i></div>
    <ul>
      {#each steps as s (s.id)}
        <li class:done={s.done}>
          <span class="tick"><Icon name={s.done ? 'check' : 'chevron-right'} size={14} /></span>
          <span class="tx"><b>{s.title}</b><small class="faint">{s.text}</small></span>
          {#if !s.done}<button class="btn small" onclick={s.go}>{s.act}</button>{/if}
        </li>
      {/each}
    </ul>
    <p class="faint small dc">Used Discord before? <button class="lnk" onclick={() => (app.homeView = { kind: 'discord' })}>What's different here, in two minutes</button></p>
  </section>
{/if}

<style>
  /* Setup sits below activity on Home: calm surface, compact, never a billboard. */
  .check { display: block; padding: 12px 16px; border: 1px solid var(--db-border); border-radius: var(--db-radius-lg, 12px); background: var(--db-surface); margin-bottom: 16px; }
  .slimline { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; padding: 10px 4px; border: 0; border-top: 1px solid var(--db-border); border-radius: 0; background: none; font-size: 0.875rem; }
  .slimline .icon-btn, .hd .icon-btn { min-width: 28px; min-height: 28px; display: inline-grid; place-items: center; }
  .bar.mini { width: 80px; margin: 0; flex: none; }
  .nx { color: var(--db-text-2); }
  .lnk { border: 0; background: none; padding: 0; color: var(--db-accent); font: inherit; cursor: pointer; text-decoration: underline; }
  .lnk.small { font-size: 0.75rem; color: var(--db-text-3); }
  .dc { margin: 10px 0 0; font-size: 0.8125rem; }
  .hd { display: flex; align-items: baseline; gap: 10px; }
  h2 { margin: 0; font-size: 1rem; font-weight: 700; color: var(--db-text); text-transform: none; letter-spacing: 0; }
  .grow { flex: 1; }
  .small { font-size: 0.75rem; }
  .bar { height: 4px; border-radius: 2px; background: var(--db-surface-3); margin: 8px 0 10px; overflow: hidden; }
  .bar i { display: block; height: 100%; background: var(--db-ok); transition: width 220ms ease; }
  :global([data-reduce-motion]) .bar i { transition: none; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(300px, 1fr)); gap: 8px 20px; }
  li { display: flex; align-items: center; gap: 10px; min-width: 0; padding: 4px 0; }
  li .btn { flex: none; }
  .tick { width: 22px; height: 22px; flex: none; display: grid; place-items: center; border-radius: 50%; background: var(--db-surface-3); color: var(--db-text-3); }
  li.done .tick { background: color-mix(in srgb, var(--db-ok) 25%, transparent); color: var(--db-ok); }
  li.done b { text-decoration: line-through; color: var(--db-text-3); }
  .tx { flex: 1; min-width: 0; display: flex; flex-direction: column; line-height: 1.3; }
  .tx small { font-size: 0.8125rem; }
</style>
