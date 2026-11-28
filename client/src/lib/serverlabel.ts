// A server's label (/api/label) in plain words: what its host can and can't see. Shown when joining
// (ui/Onboarding.svelte) and in Home > Safety (ui/SafetyView.svelte).
export interface LabelLine { icon: string; text: string; warn?: boolean }

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function labelLines(label: any): LabelLine[] {
  return [
    { icon: 'eye', text: 'The host of this server can read all messages in its channels, and could change them or post in someone else’s name. Decibel checks members’ signatures and marks messages where that happened.', warn: true },
    { icon: 'clock', text: label.retention_days ? `Messages are deleted after ${label.retention_days} days.` : 'Messages are kept until someone deletes them.' },
    { icon: 'shield', text: label.logs_ips ? 'The server logs IP addresses.' : 'The server does not log IP addresses.' },
    { icon: 'list', text: label.mod_log_public ? 'The moderation log is public to members.' : 'The moderation log is only visible to staff.' },
    ...(label.voice ? [{ icon: 'speaker', text: 'Voice channels: encrypted on the way, but the host can technically listen.', warn: true }] : []),
    { icon: 'lock', text: label.dm_mailboxes ? 'Keeps encrypted mailboxes for your direct messages. The host can’t read them or see who sent them, only how many arrive and when.' : 'Doesn’t keep mailboxes for direct messages.' },
    ...(label.link_previews ? [{ icon: 'link', text: 'Link previews are fetched by the server, so linked sites don’t see your address.' }] : []),
    ...(label.keeps_edit_history ? [{ icon: 'edit', text: 'Earlier versions of edited messages are kept and visible to members.', warn: true }] : []),
    { icon: 'file', text: `Uploads up to ${label.upload_max_mb} MB.` },
    { icon: 'wifi', text: label.reachability === 'tailscale' ? 'Reached through Tailscale (private network).' : 'Reached directly over the internet.' },
    { icon: 'bug', text: (label.bots ?? []).length ? `Bots: ${(label.bots ?? []).join(', ')}` : 'No bots or plugins installed.' },
  ]
}

/** Names that pretend to be Decibel itself, or its "support": there are no official servers. */
export function soundsOfficial(name: string): boolean {
  return /decibel|official|support|staff|verif/i.test(name.normalize('NFKC'))
}
