<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import Avatar from './Avatar.svelte'
  /** A person's avatar in Home and DMs: the picture they shared in the DM (end-to-end encrypted), else their
   *  picture from a server you share, else their initial. For yourself: your main profile picture. */
  let { account, name, size = 32 }: { account: string; name: string; size?: number } = $props()
  let me = $derived(!!app.dm && account === app.dm.token)
  let pic = $derived(me ? app.myProfile?.main?.avatar ?? '' : app.dm?.friends[account]?.profile?.avatar?.state === 'ready' ? app.dm.friends[account].profile!.avatar!.sha : '')
  let s = $derived(app.dm?.sharedServer(account) ?? (me ? app.servers.find((x) => x.status === 'ready' && x.token === account) : undefined))
  let url = $state<string | null>(null)
  $effect(() => {
    const key = pic, mine = me
    url = null
    if (!key) return
    let u: string | null = null, gone = false
    ;(async () => {
      if (mine) u = (await app.myProfile?.imageUrl(key)) ?? null
      else { const b = await app.dm?.profilePicture(account); if (b) u = URL.createObjectURL(new Blob([b.bytes as BlobPart], { type: b.mime })) }
      if (gone) { if (u) URL.revokeObjectURL(u) } else url = u
    })()
    return () => { gone = true; if (u) URL.revokeObjectURL(u) }
  })
</script>

{#if url}<img class="pic" src={url} alt="" style:width="{size}px" style:height="{size}px" />
{:else if s}<Avatar server={s} token={account} {size} />
{:else}<span class="ini" style:width="{size}px" style:height="{size}px" style:font-size="{size * 0.42}px">{(name || '?').slice(0, 1).toUpperCase()}</span>{/if}

<style>
  .pic { flex: none; display: block; object-fit: cover; border-radius: var(--db-shape-avatar); background: var(--db-surface-3); }
  .ini { flex: none; display: inline-grid; place-items: center; border-radius: var(--db-shape-avatar); background: var(--db-surface-3); font-family: var(--db-font-name); font-weight: 600; color: var(--db-text); }
</style>
