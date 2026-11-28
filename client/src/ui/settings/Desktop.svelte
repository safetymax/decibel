<script lang="ts">
  import { onMount } from 'svelte'
  import { app } from '../../lib/state/app.svelte'
  import Icon from '../../lib/icons/Icon.svelte'
  import SettingRow from './SettingRow.svelte'
  import Toggle from './Toggle.svelte'
  import Seg from './Seg.svelte'

  const T = () => (globalThis as any).__TAURI__
  let version = $state('')
  let auto = $state<boolean | null>(null)
  let autoErr = $state('')
  let checking = $state(false), checkMsg = $state('')

  onMount(async () => {
    version = await T()?.app?.getVersion().catch(() => '') ?? ''
    auto = await T()?.core.invoke('plugin:autostart|is_enabled').catch(() => null) ?? null
  })
  async function setAuto(on: boolean) {
    autoErr = ''
    try { await T().core.invoke(on ? 'plugin:autostart|enable' : 'plugin:autostart|disable'); auto = on; app.set('autostart', on) }
    catch (e: any) { autoErr = 'Could not change it: ' + (e?.message ?? e) }
  }
  function setClose(v: 'tray' | 'quit') {
    app.set('closeToTray', v === 'tray')
    T()?.core.invoke('tray_set_close_to_tray', { on: v === 'tray' })
  }
  async function check() { checking = true; checkMsg = await app.checkUpdate(); checking = false }
</script>

<SettingRow title="When I close the window" desc={app.settings.closeToTray !== false
  ? 'Decibel keeps running in the tray (the icon next to the clock): you stay in voice and get messages and notifications. Click the icon to open it again.'
  : 'Decibel quits completely, like closing any program. You leave voice and get no notifications until you open it again.'}>
  <Seg label="When I close the window" value={app.settings.closeToTray !== false ? 'tray' : 'quit'} options={[['tray', 'Keep running in the tray'], ['quit', 'Quit Decibel']]} onchange={setClose} />
</SettingRow>
<SettingRow title="Number on the app icon" desc={{
  mentions: 'Shows how many mentions and unread direct or group messages you have, on the tray icon (and the taskbar on Windows).',
  all: 'Also counts every channel with unread messages, except channels you muted.',
  off: 'No number on the icon.',
}[app.settings.iconBadge ?? 'mentions']}>
  <Seg label="Number on the app icon" value={app.settings.iconBadge ?? 'mentions'} options={[['mentions', 'Mentions and messages'], ['all', 'Everything unread'], ['off', 'Off']]} onchange={(v: 'mentions' | 'all' | 'off') => app.set('iconBadge', v)} />
</SettingRow>
<SettingRow title="Start with my computer" desc="Opens Decibel quietly in the tray when you log in, so friends can reach you right away.">
  <Toggle label="Start with my computer" disabled={auto === null} checked={!!auto} onchange={setAuto} />
</SettingRow>
{#if autoErr}<p class="error-text">{autoErr}</p>{/if}
<SettingRow title="Updates" desc={`You have version ${version || '…'}. Decibel checks at start and every 6 hours; updates are signed, and you choose when to install.`}>
  <button class="btn small" disabled={checking} onclick={check}>{checking ? 'Checking…' : 'Check now'}</button>
</SettingRow>
{#if checkMsg}<p class="muted small">{checkMsg}</p>{/if}
<SettingRow title="Quit Decibel" desc="Leaves voice and closes everything, including the tray icon.">
  <button class="btn small danger" onclick={() => T().core.invoke('app_quit')}><Icon name="logout" size={14} /> Quit</button>
</SettingRow>
<style>.small { font-size: 0.8125rem; }</style>
