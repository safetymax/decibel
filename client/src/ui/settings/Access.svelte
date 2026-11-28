<script lang="ts">
  import { app } from '../../lib/state/app.svelte'
  import SettingRow from './SettingRow.svelte'
  import Toggle from './Toggle.svelte'
  import Seg from './Seg.svelte'
</script>

<SettingRow title="Reduce motion" desc="The interface stops sliding and fading, and profile effects show a still frame. Starts on when your system asks for less motion.">
  <Toggle label="Reduce motion" checked={app.settings.reduceMotion} onchange={(on) => app.set('reduceMotion', on)} />
</SettingRow>
<SettingRow title="Who is talking" desc="How a picture shows that someone speaks in voice. Waveform: short bars around the picture move with the voice, slowly. Steady ring: a ring that is simply on. With Reduce motion on, it is always the steady ring.">
  <Seg label="Who is talking" value={app.settings.speakingStyle ?? 'wave'} options={[['wave', 'Waveform'], ['ring', 'Steady ring']]} onchange={(v) => app.set('speakingStyle', v)} />
</SettingRow>
<SettingRow title="Other people's profile effects" desc="Animated backgrounds and frames on profile cards. Every effect is checked against a flashing limit before a server accepts it. Your own stays visible to you.">
  <Toggle label="Other people's profile effects" checked={app.settings.showEffects} onchange={(on) => app.set('showEffects', on)} />
</SettingRow>
<SettingRow title="Other people's name styles" desc="Fonts, colors and glow that members choose for their names in chat and member lists. Turned off, everyone's name uses the normal font and their role color.">
  <Toggle label="Other people's name styles" checked={app.settings.showNameStyles !== false} onchange={(on) => app.set('showNameStyles', on)} />
</SettingRow>
<p class="faint small">Decibel never flashes or flickers quickly, and never plays sounds you didn't turn on.</p>
<style>.small { font-size: 0.8125rem; margin-top: 14px; }</style>
