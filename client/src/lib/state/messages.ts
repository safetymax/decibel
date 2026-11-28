export interface Attachment { hash: string; name: string; mime: string; size: number; /** 'voice' = a voice message recorded in the app */ kind?: string }
export interface Reaction { emoji: string; count: number; tokens: string[] }
export interface Message {
  /** The writer's signature (lib/msgsig stored form). */
  sig?: string
  pinned?: boolean
  id: number
  channel_id: number
  author: string
  body: string
  reply_to: number | null
  created_at: number
  edited_at: number
  attachments: Attachment[]
  reactions: Reaction[]
  poll?: Poll
  /** Set when a webhook posted it: the poster's name (the author is then not a member). */
  webhook?: string
  /** Set on imported messages: where they came from ('discord'); webhook then holds the writer's name there. */
  origin?: string
  /** A reply inside the thread under that top-level message. */
  thread_id?: number
  /** Top-level messages with a thread: reply count and newest reply time. */
  thread?: { count: number; last_at: number }
  /** Optimistic sends only: shown before the server confirms (or after it refused). */
  pending?: 'sending' | 'failed'
  /** Why the server refused it (e.g. AutoMod), shown under the failed message. */
  failReason?: string
  failCode?: string
  /** Client-side id of a pending message. */
  nonce?: string
  /** A bot's buttons under the message; pressing one tells the bot (msg.press). */
  buttons?: MsgButton[]
}
export interface MsgButton { id: string; label: string; style?: 'primary' | 'secondary' | 'danger'; icon?: string }

/** Merge messages into an ascending-by-id list without duplicates; incoming copies replace existing ones.
 *  Pending (optimistic) messages are kept at the end in the order they were sent. */
export function mergeMessages(existing: Message[], incoming: Message[]): Message[] {
  const byId = new Map<number, Message>()
  const pending = existing.filter((m) => m.pending)
  for (const m of existing) if (!m.pending) byId.set(m.id, m)
  for (const m of incoming) byId.set(m.id, m)
  return [...[...byId.values()].sort((a, b) => a.id - b.id), ...pending]
}

export function addPending(list: Message[], msg: Message): Message[] { return [...list, msg] }

/** The request reply arrived: drop the pending copy and merge the real message (it may already be there via the echo). */
export function settlePending(list: Message[], nonce: string, real: Message): Message[] {
  return mergeMessages(list.filter((m) => m.nonce !== nonce), [real])
}

export function failPending(list: Message[], nonce: string, reason?: string, code?: string): Message[] {
  return list.map((m) => (m.nonce === nonce ? { ...m, pending: 'failed' as const, failReason: reason, failCode: code } : m))
}

/** A live msg.new arrived. If it is our own and matches a pending message (same body, oldest first),
 *  it replaces that one, so the echo arriving before the request reply does not show a duplicate. */
export function settleEcho(list: Message[], real: Message, you: string): Message[] {
  if (real.author !== you || list.some((m) => m.id === real.id && !m.pending)) return mergeMessages(list, [real])
  const i = list.findIndex((m) => m.pending && m.body === real.body && (m.reply_to ?? null) === (real.reply_to ?? null))
  return mergeMessages(i < 0 ? list : list.filter((_, j) => j !== i), [real])
}

export interface Group { author: string; start: number; messages: Message[]; webhook?: string; origin?: string }

/** Consecutive messages by one author within 5 minutes form a group. */
export function groupMessages(list: Message[]): Group[] {
  const out: Group[] = []
  for (const m of list) {
    const g = out[out.length - 1]
    const lastAt = g?.messages[g.messages.length - 1].created_at ?? 0
    if (g && g.author === m.author && g.webhook === m.webhook && m.created_at - lastAt < 5 * 60_000 && !m.reply_to) g.messages.push(m)
    else out.push({ author: m.author, start: m.created_at, messages: [m], webhook: m.webhook, origin: m.origin })
  }
  return out
}

export interface Poll {
  question: string
  options: { text: string; count: number; tokens: string[] }[]
  multi: boolean
  /** 0 = open until closed */
  closes_at: number
  voters: number
}

export interface ServerEvent {
  id: number
  title: string
  description: string
  starts_at: number
  ends_at: number
  channel_id: number | null
  creator: string
  going: string[]
}
