<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import { BUILTIN_THEMES, EDITABLE, exportThemeFile, parseThemeFile, type Theme } from '../lib/theme'
  import Icon from '../lib/icons/Icon.svelte'

  let draft = $state<Theme>(structuredClone($state.snapshot(app.theme)))
  let err = $state('')
  let pendingImport = $state<Theme | null>(null)

  const current = (v: string) => draft.vars[v] || getComputedStyle(document.documentElement).getPropertyValue(v).trim()
  const toHex = (c: string) => (/^#[0-9a-f]{6}$/i.test(c) ? c : '#000000')
  function setVar(k: string, v: string) { draft.vars[k] = v; app.setTheme($state.snapshot(draft)) }
  function pick(t: Theme) { draft = structuredClone(t); app.setTheme(structuredClone(t)) }
  function applyCss() { app.setTheme($state.snapshot(draft)) }
  function download() {
    const a = document.createElement('a')
    a.href = URL.createObjectURL(new Blob([exportThemeFile($state.snapshot(draft))], { type: 'application/json' }))
    a.download = `${draft.name.replace(/[^\w-]+/g, '-')}.decibel-theme.json`
    a.click()
  }
  async function load(e: Event) {
    err = ''
    const f = (e.target as HTMLInputElement).files?.[0]
    if (!f) return
    try { pendingImport = parseThemeFile(await f.text()) } catch (x: any) { err = x.message }
  }
</script>

<h3 class="first">Theme</h3>
<div class="themes">
  {#each BUILTIN_THEMES as t}<button class="btn" class:primary={draft.name === t.name} onclick={() => pick(t)}>{t.name}</button>{/each}
</div>

<h3>Colors</h3>
<div class="vars">
  {#each EDITABLE as [k, label]}
    <label class="var"><input type="color" value={toHex(current(k))} oninput={(e) => setVar(k, (e.target as HTMLInputElement).value)} /><span>{label}<small class="faint mono">{k}</small></span></label>
  {/each}
</div>
<label class="field"><span>Theme name</span><input class="input" bind:value={draft.name} maxlength="40" /></label>

<h3>Custom CSS</h3>
<p class="muted small">Full control for your own client. Every color, size and font is a <code>--db-*</code> variable (see docs/THEMING.md). Applied when you click Apply.</p>
<textarea class="input mono" rows="8" bind:value={draft.css} placeholder={':root { --db-radius: 4px; }\n.msg { line-height: 1.6; }'}></textarea>
<div class="row">
  <button class="btn primary" onclick={applyCss}><Icon name="check" size={16} /> Apply</button>
  <button class="btn" onclick={download}><Icon name="download" size={16} /> Export theme</button>
  <label class="btn"><Icon name="upload" size={16} /> Import theme<input type="file" accept=".json" hidden onchange={load} /></label>
</div>
{#if err}<p class="error-text">{err}</p>{/if}
{#if pendingImport}
  <div class="warn">
    <Icon name="alert" size={18} />
    <div><b>Install "{pendingImport.name}"?</b><br /><small>Themes can load images from other websites, which lets those sites see your IP address. Only install themes you trust.</small>
      <div class="row"><button class="btn primary small" onclick={() => { pick(pendingImport!); pendingImport = null }}>Install</button><button class="btn small ghost" onclick={() => (pendingImport = null)}>Cancel</button></div></div>
  </div>
{/if}

<style>
  h3 { margin: 24px 0 8px; }
  h3.first { margin-top: 14px; }
  .small { font-size: 0.8125rem; }
  .themes, .row { display: flex; gap: 8px; flex-wrap: wrap; margin: 10px 0; }
  .vars { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 8px; margin-bottom: 12px; }
  .var { display: flex; gap: 10px; align-items: center; background: var(--db-surface); padding: 6px 8px; border-radius: var(--db-radius); }
  .var input { width: 36px; height: 28px; border: 0; background: none; padding: 0; }
  .var span { display: flex; flex-direction: column; line-height: 1.2; font-size: 0.875rem; }
  .var small { font-size: 0.6562rem; }
  .warn { display: flex; gap: 10px; background: rgba(242, 184, 75, 0.12); color: var(--db-warn); padding: 12px; border-radius: var(--db-radius); margin-top: 12px; }
  .warn small { color: var(--db-text-2); }
</style>
