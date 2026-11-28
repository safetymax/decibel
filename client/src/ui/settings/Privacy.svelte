<script lang="ts">
  import { app } from '../../lib/state/app.svelte'
  import Icon from '../../lib/icons/Icon.svelte'
  import type { SectionId } from '../../lib/settings-sections'
  import SettingRow from './SettingRow.svelte'
  import Toggle from './Toggle.svelte'
  import Seg from './Seg.svelte'
  import { defaultYouTubeMode } from '../../lib/youtube'
  let { go }: { go: (id: SectionId) => void } = $props()
  let dm = $derived(app.dm)
  let err = $state('')
</script>

<SettingRow title="Friend requests from people on my servers" desc="Turned off, nobody can send you new requests (your friend link still works). Existing friends are not affected.">
  <Toggle label="Friend requests" checked={dm?.allowRequests ?? true} disabled={!dm} onchange={(on) => dm?.setAllowRequests(on).catch((e: any) => (err = e?.message ?? String(e)))} />
</SettingRow>
<SettingRow title="Show when I'm typing" desc={'Others in the channel see "… is typing" while you write. Turned off, you still see theirs.'}>
  <Toggle label="Show when I'm typing" checked={app.settings.sendTyping !== false} onchange={(on) => app.set('sendTyping', on)} />
</SettingRow>
<SettingRow title="Link previews" desc="Shows a title and picture for links. The server fetches them, so the linked site never sees your address. Turned off, links stay plain.">
  <Toggle label="Link previews" checked={app.settings.linkPreviews !== false} onchange={(on) => app.set('linkPreviews', on)} />
</SettingRow>
<SettingRow title="YouTube videos" desc="YouTube links show the video's picture and title (fetched by the server, like other previews). Nothing loads from YouTube until you press play; then it plays from youtube-nocookie.com, or opens in your browser.">
  <Seg label="YouTube videos" value={app.settings.youtube ?? defaultYouTubeMode()} options={[['here', 'Play in Decibel'], ['browser', 'Open in browser']]} onchange={(v) => app.set('youtube', v as 'here' | 'browser')} />
</SettingRow>
<SettingRow title="Videos in apps" desc="Apps like Watch Together play YouTube videos inside Decibel, from youtube-nocookie.com. Off: they ask first and nothing loads from YouTube.">
  <Toggle label="Videos in apps" checked={!!app.settings.appVideos} onchange={(on) => app.set('appVideos', on)} />
</SettingRow>
<SettingRow title="Game activity" desc={app.settings.shareActivity ? 'You share what you are playing.' : 'Off: nobody sees what you play.'}>
  <button class="btn small" onclick={() => go('activity')}>Change</button>
</SettingRow>
{#if err}<p class="error-text">{err}</p>{/if}

<div class="facts">
  <p><Icon name="lock" size={14} /> <b>Direct messages</b> are end-to-end encrypted: only you and your friend can read them, and the servers that carry them can't see who sent them.</p>
  <p><Icon name="eye" size={14} /> <b>Server channels</b> are encrypted on the way, but the host of a server can read what is posted there. Each server's join screen says what it keeps.</p>
  <p><Icon name="key" size={14} /> <b>Your keys</b> never leave this device. You are the same person on every server you join with an account (so friends find you everywhere), and your name, picture and effect can differ per server. To keep something fully separate, use another account.</p>
</div>

<style>
  .facts { margin-top: 20px; display: grid; gap: 8px; }
  .facts p { margin: 0; font-size: 0.8438rem; color: var(--db-text-2); }
</style>
