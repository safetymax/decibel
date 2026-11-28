<script lang="ts">
  // Home > Coming from Discord: the words that change, what really is different, and Discord habits
  // to turn on. Short and plain; links straight to the things it mentions.
  import { app } from '../lib/state/app.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import Toggle from './settings/Toggle.svelte'
  const WORDS: [string, string, string][] = [
    ['Server', 'Server', 'The same idea, but it runs on a computer of someone you know, not at a company.'],
    ['Invite link', 'Invite link', 'Includes the server\'s key, so the app can check it is really that server.'],
    ['Account (email, phone)', 'Account on your device', 'No email, no phone number. It lives on this device, so make a backup.'],
    ['Nitro, server boosts', 'Nothing to buy', 'Everything is in. Upload sizes and quality are set by the host.'],
    ['DMs', 'Direct messages', 'End-to-end encrypted: only you and the people you write to can read them.'],
    ['Go Live', 'Share your screen', 'The screen button in the voice bar; others click Live next to your name to watch.'],
    ['Stage, forum, threads, events, polls, soundboard', 'Same names', 'They work the way you know them.'],
    ['Bots, activities', 'Webhooks, bots, app channels', 'Apps run in a sealed frame: no internet, no access to your account.'],
    ['Rich presence', 'Game activity', 'Off until you turn it on.'],
  ]
</script>

<header class="top"><Icon name="sparkle" size={20} /><h1>Coming from Discord</h1><span class="faint">What changes, in two minutes.</span></header>
<div class="body">
  <section>
    <h2>Three real differences</h2>
    <ol class="diffs">
      <li><b>A person runs each server.</b> No company in the middle: the host keeps it running, decides the rules and moderates. If Decibel the project disappeared, your servers would keep working.</li>
      <li><b>Your account is a key on this device.</b> No email, no password reset. A backup file is the only way to get it back if this computer breaks. <button class="lnk" onclick={() => (app.homeView = { kind: 'setup', section: 'accounts' })}>Make a backup</button></li>
      <li><b>Hosts can read server channels, not your DMs.</b> Messages in a server's channels are stored by that server. Direct messages are end-to-end encrypted.</li>
    </ol>
  </section>
  <section>
    <h2>Words</h2>
    <table class="words">
      <thead><tr><th>On Discord</th><th>On Decibel</th><th></th></tr></thead>
      <tbody>{#each WORDS as [d, us, note] (d)}<tr><td>{d}</td><td><b>{us}</b></td><td class="faint">{note}</td></tr>{/each}</tbody>
    </table>
  </section>
  <section>
    <h2>Habits that work here</h2>
    <ul class="habits">
      <li><kbd>Ctrl+K</kbd> to jump anywhere, <kbd>Alt+↑/↓</kbd> between channels, <kbd>↑</kbd> in an empty message box edits your last message, <kbd>Esc</kbd> marks a channel read, <kbd>Ctrl+Shift+M</kbd> mutes.</li>
      <li class="row"><span><b>Discord shortcuts</b><small class="faint">Ctrl+Shift+D deafens, like on Discord.</small></span><Toggle label="Discord shortcuts" checked={!!app.settings.discordKeys} onchange={(v) => app.set('discordKeys', v)} /></li>
    </ul>
    <p class="faint small">All shortcuts: <button class="lnk" onclick={() => app.openSettings('keys')}>Keyboard shortcuts</button></p>
  </section>
  <section>
    <h2>Bringing your group over</h2>
    <p>If you run a Discord server, host a Decibel server and use <b>Server settings &gt; From Discord</b>: it copies channels, roles and the message history, so nothing is left behind. Then send your friends an invite.</p>
  </section>
</div>

<style>
  .top { height: 48px; flex: none; display: flex; align-items: center; gap: 10px; padding: 0 16px; border-bottom: 1px solid var(--db-border); }
  .top .faint { font-size: 0.8125rem; }
  h1 { font: 600 1.0625rem var(--db-font-display); margin: 0 8px 0 0; }
  .body { flex: 1; overflow-y: auto; padding: 20px 28px 48px; max-width: 820px; }
  section { padding: 0 0 22px; margin-bottom: 22px; border-bottom: 1px solid var(--db-border); }
  section:last-child { border-bottom: 0; }
  h2 { font: 600 1.15rem var(--db-font-display); margin: 0 0 10px; }
  .diffs { margin: 0; padding-left: 1.2em; display: grid; gap: 10px; line-height: 1.5; }
  .words { width: 100%; border-collapse: collapse; font-size: 0.875rem; }
  .words th { text-align: left; font-size: 0.75rem; color: var(--db-text-3); font-weight: 600; padding: 4px 8px 6px 0; }
  .words td { padding: 7px 10px 7px 0; border-top: 1px solid var(--db-border); vertical-align: top; }
  .words td:first-child { white-space: nowrap; }
  .habits { list-style: none; padding: 0; margin: 0 0 8px; display: grid; gap: 10px; line-height: 1.7; }
  .habits .row { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  .habits .row span { display: flex; flex-direction: column; }
  kbd { font: 600 0.75rem var(--db-font-mono, monospace); background: var(--db-surface-2); border: 1px solid var(--db-border); border-bottom-width: 2px; border-radius: 5px; padding: 1px 5px; }
  .lnk { border: 0; background: none; padding: 0; color: var(--db-accent); font: inherit; cursor: pointer; text-decoration: underline; }
  .small { font-size: 0.8125rem; }
  p { line-height: 1.55; margin: 0; }
</style>
