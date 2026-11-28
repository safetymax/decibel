<script lang="ts">
  import { app } from '../../lib/state/app.svelte'
  import { voice } from '../../lib/voice/voice.svelte'
  import SettingRow from './SettingRow.svelte'
  import Toggle from './Toggle.svelte'
  let master = $derived(app.settings.notifications !== false)
  let denied = $state(false)
  import { notify, notifyState, notifySetupProblem } from '../../lib/notify.svelte'
  let setupProblem = $state<string | null>(null)
  let tested = $state<'' | 'sent' | 'failed'>('')
  $effect(() => { notifySetupProblem().then((p) => (setupProblem = p)) })
  async function test() {
    tested = ''
    const err = await notify('Decibel', 'This is how notifications look. Click to come back to Decibel.')
    tested = err ? 'failed' : 'sent'
  }
  async function setMaster(on: boolean) {
    denied = false
    if (on) {
      const { notifyPermission } = await import('../../lib/notify.svelte')
      if ((await notifyPermission()) !== 'granted') { denied = true; app.set('notifications', false); return }
    }
    app.set('notifications', on)
  }
  import { SOUND_SETS, softCue, type SoundSetId } from '../../lib/voice/sounds'
  const SETS = Object.entries(SOUND_SETS) as [SoundSetId, (typeof SOUND_SETS)[SoundSetId]][]
  // Picking a style plays it once (you asked for it, so it is not a surprise sound).
  function pickSet(id: SoundSetId) { app.set('soundSet', id); softCue('notify', 0.05, id) }
</script>

<SettingRow title="Notifications" desc="Pop-ups while Decibel is in the background or you are looking at something else. Ordinary messages only notify in channels you set to All messages (the bell above a channel).">
  <Toggle label="Notifications" checked={master} onchange={setMaster} />
</SettingRow>
{#if denied}<p class="error-text">Your system blocked notifications for Decibel. Allow them in the system or browser settings, then turn this on again.</p>{/if}
<div class="sub" class:off={!master}>
  <SettingRow title="Sound" desc="A soft two-note sound with each notification. The pop-up itself stays silent.">
    <Toggle label="Notification sound" disabled={!master} checked={app.settings.notifySound !== false} onchange={(on) => app.set('notifySound', on)} />
  </SettingRow>
  <SettingRow title="Try it" desc="Shows a notification right now, with the sound if it is on. If nothing appears, check your system's notification settings for Decibel (Windows: Settings > System > Notifications; Focus / Do not disturb hides them too).">
    <button class="btn small" disabled={!master} onclick={test} data-testid="notify-test">Send a test notification</button>
  </SettingRow>
  {#if tested === 'sent'}<p class="ok-text" data-testid="notify-test-result">Sent. If you didn't see it, your system is hiding Decibel's notifications.</p>{/if}
  {#if tested === 'failed' || notifyState.lastError}<p class="error-text" data-testid="notify-error">The last notification failed: {notifyState.lastError}</p>{/if}
  {#if setupProblem}<p class="error-text">Decibel couldn't register for notifications at start: {setupProblem}</p>{/if}
  <SettingRow title="When someone mentions me" desc="Someone writes @ and your name in a channel.">
    <Toggle label="Mentions" disabled={!master} checked={app.settings.notifyMentions !== false} onchange={(on) => app.set('notifyMentions', on)} />
  </SettingRow>
  <SettingRow title="@everyone and @here" desc="Someone with the permission notifies a whole channel (@everyone) or everyone online (@here). Off: those messages are just messages for you.">
    <Toggle label="@everyone and @here" checked={app.settings.notifyEveryone !== false} onchange={(on) => app.set('notifyEveryone', on)} />
  </SettingRow>
  <SettingRow title="Direct messages" desc="A new message from a friend.">
    <Toggle label="Direct messages" disabled={!master} checked={app.settings.notifyDMs !== false} onchange={(on) => app.set('notifyDMs', on)} />
  </SettingRow>
  <SettingRow title="Event reminders" desc={"10 minutes before an event you said you're going to."}>
    <Toggle label="Event reminders" disabled={!master} checked={app.settings.notifyEvents !== false} onchange={(on) => app.set('notifyEvents', on)} />
  </SettingRow>
</div>
<SettingRow title="Sound style" desc="How Decibel's few sounds feel: joining and leaving voice, mute, notifications. Each style keeps the same meaning (rising: someone arrives, falling: someone leaves). Picking one plays it.">
  <div class="sets" role="radiogroup" aria-label="Sound style">
    {#each SETS as [id, set] (id)}
      <button role="radio" class="set" class:sel={(app.settings.soundSet ?? 'soft') === id} aria-checked={(app.settings.soundSet ?? 'soft') === id} onclick={() => pickSet(id)}>
        <b>{set.label}</b><small class="faint">{set.desc}</small>
      </button>
    {/each}
  </div>
</SettingRow>
<SettingRow title="Voice sounds" desc="Quiet two-note cues when you or others join, leave, mute or unmute. Decibel never plays other sounds by surprise.">
  <Toggle label="Voice sounds" checked={voice.settings.sounds} onchange={(on) => { voice.settings.sounds = on; voice.save() }} />
</SettingRow>

<style>
  .sets { display: grid; grid-template-columns: repeat(2, minmax(0, 13rem)); gap: 6px; }
  .set { display: flex; flex-direction: column; gap: 2px; text-align: left; border: 1px solid var(--db-border); background: none; border-radius: var(--db-radius); padding: 8px 10px; color: var(--db-text); }
  .set:hover { background: var(--db-hover); }
  .set.sel { border-color: var(--db-accent); }
  .set small { font-size: 0.75rem; line-height: 1.3; }
  .sub { padding-left: 18px; }
  .sub.off { opacity: 0.6; }
</style>
