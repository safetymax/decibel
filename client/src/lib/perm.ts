// Mirrors server/internal/perm bit values.
export const P = {
  VIEW: 1n << 0n, SEND: 1n << 1n, ATTACH: 1n << 2n, REACT: 1n << 3n, MANAGE_MESSAGES: 1n << 4n, KICK: 1n << 5n,
  BAN: 1n << 6n, TIMEOUT: 1n << 7n, MANAGE_CHANNELS: 1n << 8n, MANAGE_ROLES: 1n << 9n, MANAGE_SERVER: 1n << 10n,
  VIEW_AUDIT: 1n << 11n, CONNECT: 1n << 12n, SPEAK: 1n << 13n, MUTE_MEMBERS: 1n << 14n, DEAFEN_MEMBERS: 1n << 15n, MOVE_MEMBERS: 1n << 16n, CREATE_EVENTS: 1n << 17n, STREAM: 1n << 18n, MENTION_EVERYONE: 1n << 19n, START_ACTIVITY: 1n << 20n, ADMIN: 1n << 63n,
} as const

export const PERM_LABELS: [keyof typeof P, string, string][] = [
  ['VIEW', 'See channels', 'Read messages in channels'],
  ['SEND', 'Send messages', 'Write in text channels'],
  ['ATTACH', 'Attach files', 'Upload images and files'],
  ['REACT', 'Add reactions', 'React to messages'],
  ['MANAGE_MESSAGES', 'Manage messages', 'Delete others’ messages, bypass slowmode and rate limits'],
  ['KICK', 'Kick members', 'Remove members (they can rejoin with an invite)'],
  ['BAN', 'Ban members', 'Remove members permanently'],
  ['TIMEOUT', 'Time out members', 'Stop members from sending for a while'],
  ['MANAGE_CHANNELS', 'Manage channels', 'Create, edit and delete channels'],
  ['MANAGE_ROLES', 'Manage roles', 'Create roles and assign them below your own'],
  ['MANAGE_SERVER', 'Manage server', 'Change settings, invites and emoji'],
  ['VIEW_AUDIT', 'View audit log', 'See the log of moderation actions'],
  ['CONNECT', 'Join voice', 'Join voice channels'],
  ['SPEAK', 'Speak in voice', 'Be heard in voice channels (without it, people join muted)'],
  ['MUTE_MEMBERS', 'Mute members', 'Mute other people in voice for everyone'],
  ['DEAFEN_MEMBERS', 'Deafen members', 'Stop other people from hearing voice'],
  ['MOVE_MEMBERS', 'Move members', 'Move people between voice channels or disconnect them; join full channels'],
  ['CREATE_EVENTS', 'Plan events', 'Create scheduled events (everyone can by default)'],
  ['STREAM', 'Share screen', 'Share a screen or window in voice channels (everyone can by default)'],
  ['START_ACTIVITY', 'Start activities', 'Start an app like Watch Together in a voice room (everyone can by default)'],
  ['MENTION_EVERYONE', 'Mention @everyone', 'Notify everyone in a channel with @everyone, or everyone online with @here'],
  ['ADMIN', 'Administrator', 'Every permission. Give this out carefully'],
]

export const has = (perms: string | undefined, bit: bigint) => {
  const p = BigInt(perms ?? '0')
  return (p & P.ADMIN) !== 0n || (p & bit) === bit
}
