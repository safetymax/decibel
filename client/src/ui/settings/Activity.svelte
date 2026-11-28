<script lang="ts">
  import { app } from '../../lib/state/app.svelte'
  import { activity, activityLine } from '../../lib/activity.svelte'
  import { discordPresence } from '../../lib/discordpresence.svelte'
  import SettingRow from './SettingRow.svelte'
  import Toggle from './Toggle.svelte'
  import Seg from './Seg.svelte'
  let pick = $derived(app.settings.activityServers ?? null)
  function toggleServer(host: string, on: boolean) {
    const cur = new Set(pick ?? app.servers.map((s) => s.hostPort))
    if (on) cur.add(host); else cur.delete(host)
    app.set('activityServers', [...cur])
  }
</script>

{#if !activity.supported}
  <p class="muted">Game activity needs the desktop app: games tell it what you're playing. In the browser there is nothing to share.</p>
{/if}
<SettingRow title="Share what I'm playing" desc={'Games that support Discord Rich Presence report to Decibel instead, and the servers you pick show "Playing …" next to your name. Servers pass it on while you are online and never store it. Nothing is sent to Discord.'}>
  <Toggle label="Share what I'm playing" disabled={!activity.supported} checked={!!app.settings.shareActivity} onchange={(on) => app.set('shareActivity', on)} />
</SettingRow>
{#if app.settings.shareActivity}
  <div class="status">
    {#if activity.current}<b>Now: {activityLine(activity.current)}</b>{#if activity.current.details}<span class="faint"> · {activity.current.details}</span>{/if}
    {:else}<span class="muted">No game is reporting right now.</span>{/if}
    {#if activity.status}<br /><small class="faint">{activity.status}</small>{/if}
  </div>
  <SettingRow title="Where to show it" desc="All servers, or only the ones you pick (for example just your friends' server).">
    <Seg label="Where to show it" value={pick ? 'some' : 'all'} options={[['all', 'All servers'], ['some', 'Only these']]} onchange={(v) => app.set('activityServers', v === 'all' ? null : app.servers.map((s) => s.hostPort))} />
  </SettingRow>
  {#if pick}
    <ul class="srv">
      {#each app.servers as s (s.hostPort)}
        <li><span>{s.server?.name || s.hostPort}</span><Toggle label={'Show on ' + (s.server?.name || s.hostPort)} checked={pick.includes(s.hostPort)} onchange={(on) => toggleServer(s.hostPort, on)} /></li>
      {/each}
    </ul>
  {/if}
{/if}

{#if discordPresence.configured}
<h3 class="sub-h">Show Decibel in Discord</h3>
<SettingRow title="Show that I'm using Decibel" desc={'Your Discord profile shows "Using Decibel", or "In a voice channel" with a timer while you talk. Only the Discord app on this computer is told (Decibel sends nothing to Discord). Off by default.'}>
  <Toggle label="Show Decibel in Discord" disabled={!discordPresence.supported} checked={!!app.settings.discordPresence} onchange={(on) => app.set('discordPresence', on)} />
</SettingRow>
{#if !discordPresence.supported}<p class="muted">Needs the desktop app (it talks to the Discord app on your computer).</p>{/if}
{#if app.settings.discordPresence}
  <div class="sub">
    <SettingRow title="Show when I'm in voice" desc="Instead of just Using Decibel.">
      <Toggle label="Show voice in Discord" checked={app.settings.discordShowVoice !== false} onchange={(on) => app.set('discordShowVoice', on)} />
    </SettingRow>
    <SettingRow title="Show the server and channel name" desc="For example In Lounge on Friday Club. Off: just In a voice channel, so Discord friends don't learn where.">
      <Toggle label="Show server and channel in Discord" checked={!!app.settings.discordShowServer} onchange={(on) => app.set('discordShowServer', on)} />
    </SettingRow>
    {#if discordPresence.status}<p class="faint" role="status">{discordPresence.status}</p>{/if}
  </div>
{/if}
{/if}

<style>
  .sub-h { margin: 22px 0 6px; font-size: 0.95rem; }
  .sub { padding-left: 18px; }
  .status { background: var(--db-surface); border-radius: var(--db-radius); padding: 10px 12px; margin: 0 0 12px; font-size: 0.875rem; }
  .srv { list-style: none; margin: 0 0 12px 18px; padding: 0; display: grid; gap: 6px; }
  .srv li { display: flex; justify-content: space-between; align-items: center; max-width: 420px; }
</style>
