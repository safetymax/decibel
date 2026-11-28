// The settings sections: one list drives the Settings nav, its search box and Home's "Your setup"
// links (which show the same section inline). Keywords = the words on the rows, so searching
// "push to talk" finds Voice & audio.

export type SectionId = 'profile' | 'accounts' | 'privacy' | 'appearance' | 'notifications' | 'voice' | 'activity' | 'access' | 'desktop' | 'keys' | 'advanced' | 'whatsnew' | 'about'
export type Group = 'You' | 'App' | 'Info'

export interface Section {
  id: SectionId
  group: Group
  label: string
  icon: string
  /** One plain sentence under the heading. */
  intro: string
  keywords: string[]
  /** Only shown in the desktop app. */
  desktopOnly?: boolean
}

export const SECTIONS: Section[] = [
  { id: 'profile', group: 'You', label: 'Profile', icon: 'user', intro: 'How others see you: one profile for every server, with changes for single servers when you want them.',
    keywords: ['profile', 'name', 'display name', 'pronouns', 'avatar', 'banner', 'about me', 'bio', 'status', 'theme', 'name style', 'font', 'gradient', 'glow', 'widgets', 'games', 'links', 'effect', 'local time', 'time zone'] },
  { id: 'accounts', group: 'You', label: 'Accounts & backup', icon: 'key', intro: 'Your accounts live only on this device. A backup is the only way to get them back if it breaks.',
    keywords: ['account', 'identity', 'switch', 'rename', 'delete', 'backup', 'restore', 'passphrase', 'export', 'import', 'new account'] },
  { id: 'privacy', group: 'You', label: 'Privacy & safety', icon: 'shield', intro: 'What others can see about you and who can contact you.',
    keywords: ['privacy', 'friend requests', 'typing', 'is typing', 'link previews', 'ip address', 'game activity', 'encrypted', 'dm', 'direct messages', 'safety', 'youtube', 'videos', 'embeds'] },
  { id: 'appearance', group: 'App', label: 'Appearance', icon: 'palette', intro: 'How Decibel looks on this device. Nobody else sees these choices.',
    keywords: ['theme', 'dusk', 'dawn', 'dark', 'light', 'colors', 'text size', 'font', 'bigger', 'smaller', 'clock', '12 hour', '24 hour', 'time format', 'compact', 'density', 'serif', 'headings', 'custom css'] },
  { id: 'notifications', group: 'App', label: 'Notifications', icon: 'bell', intro: 'Pop-ups with a soft sound while Decibel is in the background. Ordinary messages only notify in channels you set to All messages.',
    keywords: ['notifications', 'pop-ups', 'mentions', 'direct messages', 'dms', 'events', 'reminders', 'sounds', 'voice sounds', 'join sound', 'notification sound', 'test notification', 'windows', 'sound style', 'sound set', 'chime', 'wood', 'glass', 'warm'] },
  { id: 'voice', group: 'App', label: 'Voice & audio', icon: 'mic', intro: 'Microphone, speakers and how Decibel decides when you are talking.',
    keywords: ['voice', 'audio', 'microphone', 'mic', 'speakers', 'headphones', 'output', 'input', 'device', 'push to talk', 'ptt', 'voice activity', 'threshold', 'sensitivity', 'noise suppression', 'echo', 'gain', 'music mode', 'bitrate', 'mic test'] },
  { id: 'activity', group: 'App', label: 'Game activity', icon: 'gamepad', intro: 'Show friends what you are playing. Off until you turn it on.',
    keywords: ['game', 'activity', 'playing', 'rich presence', 'status', 'share', 'discord', 'rich presence', 'show in discord', 'discord status'] },
  { id: 'access', group: 'App', label: 'Motion & effects', icon: 'eye', intro: 'Calmer screens: less movement and no effects from others.',
    keywords: ['reduce motion', 'animation', 'effects', 'profile effects', 'name styles', 'fonts', 'accessibility', 'flashing', 'photosensitive'] },
  { id: 'desktop', group: 'App', label: 'Desktop app', icon: 'move', intro: 'How the app behaves on your computer.', desktopOnly: true,
    keywords: ['close', 'tray', 'quit', 'start with computer', 'autostart', 'login', 'startup', 'updates', 'version'] },
  { id: 'keys', group: 'App', label: 'Keyboard shortcuts', icon: 'list', intro: 'Every shortcut in one place.',
    keywords: ['keyboard', 'shortcuts', 'hotkeys', 'ctrl+k', 'switcher', 'search', 'push to talk', 'keys', 'discord', 'deafen', 'mute', 'edit last message'] },
  { id: 'advanced', group: 'Info', label: 'Advanced', icon: 'bug', intro: 'Tools for when something goes wrong.',
    keywords: ['debug', 'diagnostics', 'storage', 'drafts', 'clear', 'logs', 'copy'] },
  { id: 'whatsnew', group: 'Info', label: "What's new", icon: 'sparkle', intro: 'Changes in each version.', keywords: ['changelog', 'changes', 'release notes', 'version'] },
  { id: 'about', group: 'Info', label: 'About', icon: 'signal', intro: 'Self-hosted chat. Your identity lives on your device; every server is run by its host.', keywords: ['about', 'version', 'license'] },
]

export const GROUPS: Group[] = ['You', 'App', 'Info']

export const section = (id: SectionId) => SECTIONS.find((s) => s.id === id) ?? SECTIONS[0]

/** Sections for the nav: hides desktop-only ones in the browser; a search matches label, intro and keywords (all words). */
export function visibleSections(query: string, desktop: boolean, list = SECTIONS): Section[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  return list.filter((s) => (desktop || !s.desktopOnly) && words.every((w) => {
    const hay = [s.label, s.intro, ...s.keywords].join(' | ').toLowerCase()
    return hay.includes(w)
  }))
}
