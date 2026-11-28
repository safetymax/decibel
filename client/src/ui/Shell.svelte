<script lang="ts">
  import ServerAsleep from './ServerAsleep.svelte'
  import BrokenMoth from './BrokenMoth.svelte'
  import CrashTest from './CrashTest.svelte'
  import { app } from '../lib/state/app.svelte'
  import ServerRail from './ServerRail.svelte'
  import ChannelList from './ChannelList.svelte'
  import ChatView from './ChatView.svelte'
  import AppView from './AppView.svelte'
  import ForumView from './ForumView.svelte'
  import WikiView from './WikiView.svelte'
  import NeedsUpdate from './NeedsUpdate.svelte'
  import MemberList from './MemberList.svelte'
  import AdminPanel from './AdminPanel.svelte'
  import SettingsView from './SettingsView.svelte'
  import ProfileStudio from './ProfileStudio.svelte'
  import HomeView from './HomeView.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import SidePanel from './SidePanel.svelte'
  import ThreadPanel from './ThreadPanel.svelte'
  import VoiceChat from './VoiceChat.svelte'
  import VoiceRoom from './VoiceRoom.svelte'
  import { screen } from '../lib/voice/screen.svelte'
  import { voice } from '../lib/voice/voice.svelte'

  let s = $derived(app.active)
  // Served by a remote Decibel server instead of this device: that server's page holds the keys stored here.
  const remoteHosted = typeof window !== 'undefined' && !(window as any).__TAURI__ && !/^(127\.0\.0\.1|localhost|\[::1\])$/.test(location.hostname)
  let hideNotice = $state(false)
  // Below this width the member list hides itself (UX review B8); its button still brings it back.
  const NARROW_PX = 1000
  let width = $state(typeof window !== 'undefined' ? window.innerWidth : 1280)
  $effect(() => { app.narrow = width < NARROW_PX })
</script>

<svelte:window bind:innerWidth={width} />

{#if app.moveNotice}
  <div class="notice" role="status"><span>{app.moveNotice}</span><button class="icon-btn" title="Hide" onclick={() => (app.moveNotice = '')}><Icon name="x" size={16} /></button></div>
{/if}
{#if remoteHosted && !hideNotice}
  <div class="notice" role="status">
    <span>This copy of Decibel is served by {location.host}. Your accounts are stored for that site, and whoever runs it could read them. Only use it if you run that machine yourself; otherwise use Decibel on your own device and restore a backup there.</span>
    <button class="btn small" onclick={() => (app.view = 'settings')}>Export backup</button>
    <button class="icon-btn" title="Hide" onclick={() => (hideNotice = true)}><Icon name="x" size={16} /></button>
  </div>
{/if}
<div class="shell" class:withnotice={(remoteHosted && !hideNotice) || !!app.moveNotice}>
  <ServerRail />
  {#if app.view === 'settings'}
    <SettingsView />
  {:else if s && app.view === 'profile'}
    {#key s}<ProfileStudio scope={s.hostPort} full />{/key}
  {:else if s && app.view === 'admin'}
    <AdminPanel server={s} />
  {:else if s && app.view === 'chat'}
    <ChannelList server={s} />
    <main class="main">
      <!-- A crash in one view shows the moth with a bandage instead of a blank app (Try again resets it). -->
      <svelte:boundary>
        <CrashTest />
        {#if s.status !== 'ready' && s.channels.length === 0}<ServerAsleep server={s} />
        {:else if screen.room && voice.server === s && voice.status !== 'idle'}<VoiceRoom server={s} />{:else}{@const kind = s.channels.find((c) => c.id === app.activeChannel[s.hostPort])?.kind ?? 'text'}{#if kind === 'app'}<AppView server={s} />{:else if kind === 'forum'}<ForumView server={s} />{:else if kind === 'wiki'}<WikiView server={s} />{:else if kind === 'text'}<ChatView server={s} />{:else}<NeedsUpdate {kind} />{/if}{/if}
        {#snippet failed(error, reset)}<BrokenMoth {error} {reset} />{/snippet}
      </svelte:boundary>
    </main>
    {#if app.panel === 'voicechat' && screen.room && voice.server === s && voice.status !== 'idle'}<VoiceChat server={s} />{:else if app.panel === 'thread' && app.thread?.host === s.hostPort}<ThreadPanel server={s} />{:else if app.membersShown}<MemberList server={s} />{:else if app.panel === 'search' || app.panel === 'pins'}{#key s}<SidePanel server={s} mode={app.panel} />{/key}{/if}
  {:else}
    <svelte:boundary><CrashTest /><HomeView />{#snippet failed(error, reset)}<main class="main"><BrokenMoth {error} {reset} /></main>{/snippet}</svelte:boundary>
  {/if}
</div>

<style>
  .shell { display: flex; height: 100%; min-width: 0; }
  .shell.withnotice { height: calc(100% - 52px); }
  .notice { height: 52px; display: flex; align-items: center; gap: 10px; padding: 0 12px; background: rgba(242, 184, 75, 0.12); color: var(--db-warn); font-size: 0.8125rem; border-bottom: 1px solid var(--db-border); overflow: hidden; }
  .notice span { flex: 1; }
  .main { flex: 1; min-width: 0; display: flex; flex-direction: column; background: var(--db-bg); }
</style>
