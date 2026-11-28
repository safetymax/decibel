<script lang="ts">
  // One settings section with its heading and intro. Used by Settings and inline on Home.
  import { section, type SectionId } from '../../lib/settings-sections'
  import Icon from '../../lib/icons/Icon.svelte'
  import Accounts from './Accounts.svelte'
  import ProfileStudio from '../ProfileStudio.svelte'
  import Privacy from './Privacy.svelte'
  import Appearance from './Appearance.svelte'
  import Notifications from './Notifications.svelte'
  import Activity from './Activity.svelte'
  import Access from './Access.svelte'
  import Desktop from './Desktop.svelte'
  import Keys from './Keys.svelte'
  import Advanced from './Advanced.svelte'
  import About from './About.svelte'
  import VoiceSettings from '../VoiceSettings.svelte'
  import Changelog from '../Changelog.svelte'
  let { id, go, allSettings }: { id: SectionId; go: (id: SectionId) => void; allSettings?: () => void } = $props()
  let s = $derived(section(id))
</script>

<header class="hdr">
  <div class="ttl"><Icon name={s.icon} size={20} /><h2>{s.label}</h2>
    {#if allSettings}<button class="btn small ghost all" onclick={allSettings}><Icon name="settings" size={14} /> All settings</button>{/if}</div>
  <p class="muted intro">{s.intro}</p>
</header>
<div class="body" data-section={s.id}>
  {#if s.id === 'profile'}<ProfileStudio />
  {:else if s.id === 'accounts'}<Accounts />
  {:else if s.id === 'privacy'}<Privacy {go} />
  {:else if s.id === 'appearance'}<Appearance />
  {:else if s.id === 'notifications'}<Notifications />
  {:else if s.id === 'voice'}<VoiceSettings />
  {:else if s.id === 'activity'}<Activity />
  {:else if s.id === 'access'}<Access />
  {:else if s.id === 'desktop'}<Desktop />
  {:else if s.id === 'keys'}<Keys {go} />
  {:else if s.id === 'advanced'}<Advanced />
  {:else if s.id === 'whatsnew'}<Changelog />
  {:else}<About />{/if}
</div>

<style>
  .hdr { margin-bottom: 14px; }
  .ttl { display: flex; align-items: center; gap: 10px; color: var(--db-text-2); }
  h2 { margin: 0; color: var(--db-text); }
  .all { margin-left: auto; }
  .intro { margin: 6px 0 0; }
</style>
