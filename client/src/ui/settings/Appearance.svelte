<script lang="ts">
  import { app } from '../../lib/state/app.svelte'
  import { fmtTime } from '../../lib/time'
  import ThemeSettings from '../ThemeSettings.svelte'
  import SettingRow from './SettingRow.svelte'
  import Toggle from './Toggle.svelte'
  import Seg from './Seg.svelte'
  let scale = $derived(app.settings.textScale ?? 1)
  const desktop = !!(globalThis as any).__TAURI__?.core
  import { MOTHS, mothSvg, pickMoth, isLight, seasonOf } from '../../lib/mascot'
  let light = $derived(isLight(app.theme?.vars?.['--db-bg']))
  // App icon variants (Max 2026-11-26: C1-C4). Desktop app only: the window and taskbar icon.
  const ICONS: [string, string][] = [['dusk', 'Dusk'], ['coral', 'Coral'], ['dawn', 'Dawn'], ['mono', 'Mono']]
  function setIcon(v: string) {
    app.set('appIcon', v)
    ;(globalThis as any).__TAURI__?.core?.invoke('app_set_icon', { variant: v }).catch(() => {})
  }
  let sample = $derived((app.settings.clock, fmtTime(new Date(2026, 0, 1, 21, 5).getTime())))
</script>

<SettingRow title="Mascot" desc="The little moth in empty spots (nothing new, a sleeping server, the first start). 'Match the theme' shows Rosie on dark themes and Dusk on light ones.">
  <div class="icons" role="radiogroup" aria-label="Mascot">
    {#each MOTHS as [id, label] (id)}
      {@const shown = id === 'auto' ? pickMoth('auto', light) : id === 'off' ? null : id}
      <button role="radio" class="ic" class:sel={(app.settings.mascot ?? 'auto') === id} aria-checked={(app.settings.mascot ?? 'auto') === id} onclick={() => app.set('mascot', id)}>
        {#if shown}<span class="mp" aria-hidden="true">{@html mothSvg(shown, 'hello', 44, light)}</span>{:else}<span class="mp none" aria-hidden="true"></span>{/if}<span>{label}</span>
      </button>
    {/each}
  </div>
</SettingRow>
<SettingRow title="Seasonal touches" desc="The moth dresses for the season: a scarf in winter, a flower in spring, a leaf in autumn. Nothing in summer.">
  <Toggle label="Seasonal touches" checked={!!app.settings.mothSeasons} onchange={(v) => app.set('mothSeasons', v)} />
  {#if app.settings.mothSeasons && pickMoth(app.settings.mascot, light) && pickMoth(app.settings.mascot, light) !== 'mark'}<span class="mp" aria-hidden="true">{@html mothSvg(pickMoth(app.settings.mascot, light)!, 'hello', 44, light, seasonOf())}</span>{/if}
</SettingRow>
{#if desktop}
  <SettingRow title="App icon" desc="The Decibel icon in your taskbar and window. The tray icon keeps showing your voice status.">
    <div class="icons" role="radiogroup" aria-label="App icon">
      {#each ICONS as [id, label] (id)}
        <button role="radio" class="ic" class:sel={(app.settings.appIcon ?? 'dusk') === id} aria-checked={(app.settings.appIcon ?? 'dusk') === id} onclick={() => setIcon(id)}>
          <img src="/app-icons/{id}.svg" alt="" width="40" height="40" /><span>{label}</span>
        </button>
      {/each}
    </div>
  </SettingRow>
{/if}
<SettingRow title="Text size" desc="Makes all text in Decibel bigger or smaller. Spacing stays the same, so more text still fits.">
  <input class="range" type="range" min="0.9" max="1.25" step="0.05" value={scale} aria-label="Text size" oninput={(e) => app.set('textScale', Number((e.target as HTMLInputElement).value))} />
  <b class="val">{Math.round(scale * 100)} %</b>
  {#if scale !== 1}<button class="btn small ghost" onclick={() => app.set('textScale', 1)}>Reset</button>{/if}
</SettingRow>
<SettingRow title="Clock" desc={`How times are shown, for example ${sample}. "System" follows your computer's setting.`}>
  <Seg label="Clock" value={app.settings.clock ?? 'auto'} options={[['auto', 'System'], ['12', '12 hour'], ['24', '24 hour']]} onchange={(v) => app.set('clock', v)} />
</SettingRow>
<SettingRow title="Headings" desc="Big titles in the rounded serif from the Decibel look, or in the same font as the text. Names always use the text font.">
  <Seg label="Headings font" value={app.settings.headingFont ?? 'serif'} options={[['serif', 'Serif'], ['plain', 'Same as text']]} onchange={(v) => app.set('headingFont', v)} />
</SettingRow>
<SettingRow title="Compact messages" desc="Less space between messages and smaller pictures, so more fits on the screen.">
  <Toggle label="Compact messages" checked={!!app.settings.compact} onchange={(on) => app.set('compact', on)} />
</SettingRow>

<div class="theme"><ThemeSettings /></div>

<style>
  .mp { width: 44px; height: 44px; display: inline-flex; }
  .mp.none { border: 1px dashed var(--db-border); border-radius: var(--db-radius); }
  .icons { display: flex; gap: 6px; flex-wrap: wrap; }
  .ic { display: grid; justify-items: center; gap: 4px; border: 1px solid var(--db-border); background: none; border-radius: var(--db-radius); padding: 8px 10px; color: var(--db-text-2); font-size: 0.75rem; }
  .ic.sel { border-color: var(--db-accent); color: var(--db-text); }
  .range { width: 160px; accent-color: var(--db-accent); }
  .val { min-width: 44px; font-variant-numeric: tabular-nums; }
  .theme { border-top: 1px solid var(--db-border); padding-top: 4px; }
</style>
