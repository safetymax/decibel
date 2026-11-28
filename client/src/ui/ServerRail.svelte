<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import Mark from '../lib/icons/Mark.svelte'
  import ServerIcon from './ServerIcon.svelte'

  let mentionCount = $derived(app.servers.reduce((n, s) => n + s.mentions.length, 0) + Object.values(app.dm?.friends ?? {}).reduce((n, f) => n + (f.state === 'incoming' ? 1 : f.unread), 0) + Object.values(app.dm?.groups ?? {}).reduce((n, g) => n + g.unread, 0))
  function open(hp: string) { app.activeHost = hp; app.view = 'chat' }
</script>

<nav class="rail" aria-label="Servers">
  <button class="srv home" class:active={app.view === 'home'} title="Home" aria-label="Home" onclick={() => (app.view = 'home')}><span class="ico"><Mark size={28} mono={app.view === 'home'} /></span>{#if mentionCount}<span class="mbadge" title="Mentions, direct messages and friend requests">{mentionCount}</span>{/if}</button>
  <div class="sep" role="separator"></div>
  {#each app.servers as s (s.hostPort)}
    {@const active = s.hostPort === app.activeHost && app.view !== 'settings' && app.view !== 'home'}
    <button class="srv" class:active title={`${s.server.name || s.hostPort}${s.status !== 'ready' ? ' (' + s.status + ')' : ''}`} onclick={() => open(s.hostPort)}>
      <span class="ico" class:pic={!!s.server.icon}><ServerIcon server={s} size={46} /></span>
      {#if s.status !== 'ready'}<span class="dot" class:bad={s.status === 'error' || s.status === 'fp_mismatch'}></span>{/if}
    </button>
  {/each}
  <button class="srv add" title="Join a server" onclick={() => (app.joinOpen = true)}><span class="ico"><Icon name="plus" /></span></button>
  <div class="grow"></div>
  <button class="srv add" class:active={app.view === 'settings'} title="Settings" onclick={() => (app.view = 'settings')}><span class="ico"><Icon name="settings" /></span></button>
</nav>

<style>
  .rail { width: var(--db-rail-width); flex: none; background: var(--db-rail); display: flex; flex-direction: column; align-items: center; gap: 8px; padding: 10px 0; overflow-y: auto; }
  .grow { flex: 1; }
  .sep { width: 28px; height: 2px; flex: none; border-radius: 1px; background: var(--db-border); }
  .home .ico { background: var(--db-surface); }
  .srv { position: relative; border: 0; background: none; padding: 0; width: 100%; display: grid; place-items: center; }
  .ico { width: 46px; height: 46px; border-radius: var(--db-shape-server); display: grid; place-items: center; background: var(--db-surface-2); color: var(--db-text); font: 600 0.9375rem var(--db-font-name); transition: background var(--db-transition); }
  .srv:hover .ico { background: var(--db-surface-3); }
  .srv.active .ico { background: var(--db-accent); color: var(--db-accent-text); }
  /* With a picture: the active server gets an accent outline instead of a colored tile. */
  .ico.pic { overflow: hidden; }
  .srv.active .ico.pic { box-shadow: 0 0 0 2px var(--db-rail), 0 0 0 4px var(--db-accent); }
  .add .ico { color: var(--db-ok); background: var(--db-surface); }
  .add.active .ico { color: var(--db-accent-text); }
  .dot { position: absolute; right: 12px; bottom: 0; width: 12px; height: 12px; border-radius: 50%; background: var(--db-warn); border: 3px solid var(--db-rail); }
  .dot.bad { background: var(--db-danger); }
  .mbadge { position: absolute; right: 8px; bottom: -2px; min-width: 18px; height: 18px; padding: 0 5px; border-radius: 9px; background: var(--db-highlight); color: var(--db-mention); font-size: 0.6875rem; font-weight: 700; display: grid; place-items: center; box-shadow: 0 0 0 3px var(--db-rail); }
</style>
