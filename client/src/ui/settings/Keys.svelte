<script lang="ts">
  import { voice } from '../../lib/voice/voice.svelte'
  import { bindingLabel } from '../../lib/voice/gate'
  import type { SectionId } from '../../lib/settings-sections'
  import { app } from '../../lib/state/app.svelte'
  import { shortcutList } from '../../lib/shortcuts'
  import SettingRow from './SettingRow.svelte'
  import Toggle from './Toggle.svelte'
  let { go }: { go: (id: SectionId) => void } = $props()
  let KEYS = $derived(shortcutList(!!app.settings.discordKeys))
</script>

<SettingRow title="Discord shortcuts" desc="For people coming from Discord: Ctrl+Shift+D deafens, like there. The debug panel moves to Ctrl+Alt+Shift+D.">
  <Toggle label="Discord shortcuts" checked={!!app.settings.discordKeys} onchange={(v) => app.set('discordKeys', v)} />
</SettingRow>

<table>
  <tbody>
    <tr><td><kbd>{bindingLabel(voice.settings.pttKey)}</kbd></td><td>Push to talk {voice.settings.inputMode === 'ptt' ? '' : '(only when Input mode is Push to talk)'} <button class="lnk" onclick={() => go('voice')}>Change</button></td></tr>
    {#each KEYS as [k, what] (k)}<tr><td><kbd>{k}</kbd></td><td>{what}</td></tr>{/each}
  </tbody>
</table>

<style>
  table { border-collapse: collapse; width: 100%; max-width: 620px; }
  td { padding: 8px 4px; border-top: 1px solid var(--db-border); font-size: 0.875rem; }
  td:first-child { width: 42%; }
  kbd { font: 600 0.7812rem var(--db-font-mono); background: var(--db-surface-2); border: 1px solid var(--db-border); border-bottom-width: 2px; border-radius: 5px; padding: 2px 6px; }
  .lnk { border: 0; background: none; padding: 0; color: var(--db-accent); text-decoration: underline; margin-left: 6px; }
</style>
