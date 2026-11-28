// Plain-language explanations for the "?" buttons next to security and tech features:
// what it is, how it works, and why it's safe. No jargon; short enough to read in passing.
export interface Explainer { title: string; what: string; how: string; safe?: string }

export const EXPLAIN: Record<string, Explainer> = {
  voiceQuality: {
    title: 'Your voice connection',
    what: 'The number is your ping: how many milliseconds your voice needs to reach the server and come back. Under 120 ms is good. Green means fine, yellow weak, red bad.',
    how: 'High ping makes you lag behind; lost packets make your voice cut out or sound robotic. Wi-Fi far from the router, downloads running in the background or a busy server are the usual causes. A cable or moving closer to the router helps most.',
    safe: 'When your connection gets weak, the others see a small signal mark next to your name, so they know why you cut out. Only "weak" or "bad" is shared, never the numbers.',
  },
  e2ee: {
    title: 'End-to-end encrypted messages',
    what: 'Direct messages are locked on your device before they leave it, and only your friend\'s device can unlock them.',
    how: 'Each of you has a secret key that never leaves your device. Messages wait in small mailboxes on servers you are both on, sealed, until your friend picks them up.',
    safe: 'The servers carry sealed boxes: they can\'t read them, change them unnoticed, or even see who sent them. Not the hosts, not us.',
  },
  safety: {
    title: 'Safety number',
    what: 'A number made from your key and your friend\'s key. You both see the same digits if nobody is in between.',
    how: 'Compare it once, in person or on a call. If the digits match, tick "We compared it". If your friend gets a new device, the number changes and the tick goes away, so you notice.',
    safe: 'Someone who wanted to read along would have to swap in their own key, and that would change the number. Matching digits prove the keys are really yours.',
  },
  fingerprint: {
    title: 'Server fingerprint',
    what: 'A short code that identifies this one server, like a seal on a letter.',
    how: 'The invite link carries the fingerprint. Decibel checks it on every connection and remembers it.',
    safe: 'If the server ever answers with a different fingerprint, Decibel stops and warns you instead of connecting quietly. A fake server can\'t copy it.',
  },
  identity: {
    title: 'Your account key',
    what: 'Your account is a key pair kept on this device, not a password stored on a server.',
    how: 'Servers know you by your public key. Your profile and messages are signed with the private key, so others can check they came from you.',
    safe: 'No server can log in as you or change your profile. Keep a backup (Settings > Accounts & backup): without it, a lost device means a lost account.',
  },
  mailboxes: {
    title: 'DM mailboxes',
    what: 'Small storage spaces on a server where sealed direct messages wait until the friend comes online.',
    how: 'Each friend gets their own mailbox with its own secret token. Messages are picked up and then deleted; old ones expire on their own.',
    safe: 'The host only stores sealed boxes and can\'t open them or tell who wrote them. Limits stop anyone from filling the disk.',
  },
  hostReads: {
    title: 'Who can read server channels',
    what: 'Messages in server channels are stored on that server so everyone sees the history.',
    how: 'They travel encrypted between your device and the server, and are kept on the host\'s computer.',
    safe: 'The host of a server can read its channels, like with Discord or TeamSpeak. For private talks, use direct messages: those are end-to-end encrypted.',
  },
  reachability: {
    title: 'Reachable from the internet',
    what: 'Whether people outside your home network can connect to this server.',
    how: 'The server asks your router to open its port (UPnP) and tests the result. If that isn\'t possible, friends can still join through a private network such as Tailscale.',
    safe: 'Only the Decibel port is opened. Every connection still needs a valid invite and the matching fingerprint.',
  },
  flashCheck: {
    title: 'Flash check',
    what: 'Animated pictures are checked for fast flashing before a server accepts them.',
    how: 'The server looks at the brightness of every frame and refuses pictures that flash quickly.',
    safe: 'Protects people who are sensitive to flashing light. With "Reduce motion" on, you only see still frames anyway.',
  },
  groups: {
    title: 'Group messages',
    what: 'A private chat for up to 10 people, encrypted like direct messages.',
    how: 'Every message is locked separately for each person in the group and dropped into their mailboxes. People who aren\'t friends with each other still get a private way to reach each other, just for this group.',
    safe: 'Servers only carry sealed boxes and can\'t tell who wrote them. Being in a group with someone doesn\'t make you friends and doesn\'t share your personal mailboxes.',
  },
  apps: {
    title: 'App channels',
    what: 'A page the host of this server installed, shown inside Decibel: news, forms, little tools.',
    how: 'The page runs in a sealed frame. It can only ask Decibel for what the host allowed (like a news feed the server fetches) and save small notes such as bug reports, as you.',
    safe: 'It can\'t see your account, your keys, your messages or other channels, and it can\'t contact the internet on its own, so it can\'t track you.',
  },
  webhooks: {
    title: 'Webhooks',
    what: 'A secret link that lets another program post into one channel, for example build bots or game servers.',
    how: 'The program sends a message to the link; Decibel shows it with a "Webhook" tag. It uses the same format as Discord webhooks.',
    safe: 'A webhook can only post, only in its channel. Anyone with the link can post, so keep it private; delete it to cut access at once.',
  },
}
