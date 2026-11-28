<script lang="ts">
  import type { ServerState, LinkPreview } from '../lib/state/server.svelte'
  import { app } from '../lib/state/app.svelte'
  import { embedUrl, defaultYouTubeMode } from '../lib/youtube'
  import { openExternal } from '../lib/net/external'
  import { ytRelay, relayUrl } from '../lib/ytrelay'
  let relay = $state<string | null>(null)
  ytRelay().then((r) => (relay = r))
  let { server, url }: { server: ServerState; url: string } = $props()
  let p = $state<LinkPreview | null>(null)
  let imgOk = $state(true)
  let playing = $state(false)
  $effect(() => { url; playing = false; server.preview(url).then((x) => (p = x)) })
  let video = $derived(p?.video?.provider === 'youtube' ? p.video : null)
  let mode = $derived(app.settings.youtube ?? defaultYouTubeMode())
  function play() {
    if (mode === 'browser') { if (!openExternal(p!.url)) window.open(p!.url, '_blank', 'noopener,noreferrer'); return }
    playing = true
  }
</script>

{#if p && app.settings.linkPreviews !== false}
  {#if video}
    <div class="yt" data-testid="yt-card">
      {#if playing}
        <iframe class="player" src={relay ? relayUrl(relay, video.id, video.start ?? 0, true) : embedUrl(video)} title={p.title || 'YouTube video'} allow="autoplay; encrypted-media; picture-in-picture; fullscreen" allowfullscreen referrerpolicy="strict-origin-when-cross-origin"></iframe>
      {:else}
        <button class="thumb" onclick={play} aria-label={(mode === 'browser' ? 'Open on YouTube: ' : 'Play: ') + (p.title || 'video')}>
          {#if p.image && imgOk}<img src={server.previewImage(p.image)} alt="" loading="lazy" onerror={() => (imgOk = false)} />{/if}
          <span class="play" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M8 5v14l11-7z" /></svg></span>
        </button>
      {/if}
      <div class="meta">
        <a class="title" href={p.url} target="_blank" rel="noopener noreferrer">{p.title || p.url}</a>
        <span class="faint">{p.description ? p.description + ' · ' : ''}YouTube{#if !playing && mode === 'here'} · plays from youtube-nocookie.com when you press play{/if}</span>
      </div>
    </div>
  {:else}
    <div class="lp">
      <div class="txt">
        {#if p.site}<div class="site faint">{p.site}</div>{/if}
        {#if p.title}<a class="title" href={p.url} target="_blank" rel="noopener noreferrer">{p.title}</a>{/if}
        {#if p.description}<div class="desc">{p.description}</div>{/if}
      </div>
      {#if p.image && imgOk}<img src={server.previewImage(p.image)} alt="" loading="lazy" onerror={() => (imgOk = false)} />{/if}
    </div>
  {/if}
{/if}

<style>
  .lp { display: flex; gap: 12px; max-width: 520px; margin: 6px 0 2px; padding: 10px 12px; background: var(--db-surface); border-radius: var(--db-radius); box-shadow: inset 3px 0 var(--db-info); }
  .txt { flex: 1; min-width: 0; display: grid; gap: 3px; }
  .site { font-size: 0.75rem; }
  .title { font-weight: 600; color: var(--db-info); text-decoration: none; }
  .title:hover { text-decoration: underline; }
  .desc { font-size: 0.8438rem; color: var(--db-text-2); display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
  .lp img { width: 88px; height: 88px; object-fit: cover; border-radius: var(--db-radius-sm); flex: none; }
  .yt { max-width: 480px; margin: 6px 0 2px; background: var(--db-surface); border-radius: var(--db-radius); overflow: hidden; box-shadow: inset 3px 0 var(--db-info); }
  .thumb, .player { display: block; width: 100%; aspect-ratio: 16 / 9; border: 0; padding: 0; background: #000; position: relative; cursor: pointer; }
  .thumb img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .play { position: absolute; inset: 0; margin: auto; width: 64px; height: 44px; border-radius: 12px; background: rgba(15, 12, 20, 0.78); display: grid; place-items: center; transition: background var(--db-dur-fast, 0.15s); }
  .thumb:hover .play, .thumb:focus-visible .play { background: var(--db-accent); }
  .play svg { width: 26px; height: 26px; fill: #fff; }
  .meta { display: grid; gap: 2px; padding: 8px 12px 10px; font-size: 0.8438rem; }
  .meta .faint { font-size: 0.75rem; }
</style>
