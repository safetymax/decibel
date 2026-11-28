/** Keyboard shortcuts: one table drives the global key handler (App.svelte) and the list in
 *  Settings > Keyboard shortcuts, so they can't drift apart. "Discord shortcuts" (opt-in, for people
 *  coming from Discord) makes Ctrl+Shift+D deafen like there; the debug panel moves to Ctrl+Alt+Shift+D.
 *  Pure (vitest shortcuts.test.ts). */

export type Action = 'debug' | 'switcher' | 'settings' | 'prev' | 'next' | 'prevUnread' | 'nextUnread' | 'mute' | 'deafen' | 'shortcuts'

export interface KeyLike { key: string; ctrlKey: boolean; shiftKey: boolean; altKey: boolean; metaKey: boolean }

export function shortcut(e: KeyLike, discord: boolean): Action | null {
  const ctrl = e.ctrlKey || e.metaKey, k = e.key.toLowerCase()
  if (ctrl && e.altKey && e.shiftKey && k === 'd') return 'debug'
  if (ctrl && e.shiftKey && !e.altKey && k === 'd') return discord ? 'deafen' : 'debug'
  if (ctrl && e.shiftKey && !e.altKey && k === 'm') return 'mute'
  if (ctrl && !e.shiftKey && !e.altKey && k === 'k') return 'switcher'
  if (ctrl && !e.altKey && e.key === ',') return 'settings'
  if (ctrl && !e.altKey && (e.key === '/' || e.key === '?')) return 'shortcuts'
  if (e.altKey && !ctrl && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) return e.key === 'ArrowUp' ? (e.shiftKey ? 'prevUnread' : 'prev') : (e.shiftKey ? 'nextUnread' : 'next')
  return null
}

/** The list shown to people (keys as they read them). */
export function shortcutList(discord: boolean): [string, string][] {
  return [
    ['Ctrl+K', 'Jump to a server, channel or friend'],
    ['Alt+↑ / Alt+↓', 'Previous or next channel'],
    ['Alt+Shift+↑ / Alt+Shift+↓', 'Previous or next unread channel'],
    ['Ctrl+F', 'Search this server'],
    ['Ctrl+Shift+M', 'Mute or unmute your microphone'],
    ...(discord ? [['Ctrl+Shift+D', 'Deafen or undeafen'] as [string, string]] : []),
    ['↑ in an empty message box', 'Edit your last message'],
    ['Esc in an empty message box', 'Mark the channel as read'],
    ['Esc', 'Close a dialog or panel'],
    ['Ctrl+Alt+A', 'Switch account'],
    ['Ctrl+,', 'Open settings'],
    ['Ctrl+/', 'This list'],
    [discord ? 'Ctrl+Alt+Shift+D' : 'Ctrl+Shift+D', 'Debug panel'],
    ['Enter / Shift+Enter', 'Send / new line'],
  ]
}
