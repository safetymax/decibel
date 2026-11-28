<script lang="ts">
  // A member's name with their name style (font, gradient, glow) from their signed profile.
  // Everyone can turn other people's styles off (Settings > Motion & effects); own always shows.
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import { NAME_FONTS, type NameStyle } from '../lib/state/profiles'
  import { readable, surface } from '../lib/contrast.svelte'

  let { server, token, style: override = undefined, text = undefined, fallbackColor = null }: { server: ServerState; token: string; style?: NameStyle | null; text?: string; fallbackColor?: string | null } = $props()
  let st = $derived(override !== undefined ? override : server.profiles[token]?.name_style ?? null)
  let on = $derived(!!st && (app.settings.showNameStyles !== false || token === server.token))
  let font = $derived(on && st?.font ? NAME_FONTS.find((f) => f.id === st!.font)?.css : undefined)
  // readable on the current theme (a light name picked on Dusk turns darker on Dawn)
  let colors = $derived((on ? st?.colors ?? [] : []).map((c) => readable(c, surface.bg)))
  let glow = $derived(on && st?.glow ? st.glow : 0)
  let bg = $derived(colors.length > 1 ? `linear-gradient(90deg, ${colors.join(', ')})` : undefined)
  let shadow = $derived(glow ? `0 0 ${Math.round(2 + glow / 80)}px ${colors[0] ?? 'currentColor'}` : undefined)
</script>

<span class="nt" class:grad={!!bg} class:pixel={on && st?.font === 'pixel'} class:poster={on && st?.font === 'display'}
  style:font-family={font} style:background-image={bg} style:color={!bg ? (colors[0] ?? fallbackColor) : null}
  style:text-shadow={!bg ? shadow : null} style:filter={bg && shadow ? `drop-shadow(${shadow.replace(/^0 0 /, '0 0 ')})` : null}>{text ?? server.displayName(token)}</span>

<style>
  .nt { font-family: inherit; }
  .grad { background-clip: text; -webkit-background-clip: text; color: transparent; }
  .pixel { font-size: 0.85em; letter-spacing: 0.02em; }
  .poster { font-size: 1.12em; letter-spacing: 0.03em; }
</style>
