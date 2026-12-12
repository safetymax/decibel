// Built-in moth reactions (":moth-hi:" ...): drawn from code by every client, so they work on every
// server and in DMs without uploading anything. Each viewer sees their own moth design (Settings >
// Appearance > Mascot); Mark and None fall back to Rosie, because a reaction must stay visible.
// Keep the names in sync with MothReactions in server/internal/app/chat.go.
import { mothSvg, pickMoth, type MothId, type MothPose } from './mascot'

export const MOTH_REACTIONS: { token: string; pose: MothPose; label: string }[] = [
  { token: ':moth-hi:', pose: 'hello', label: 'Hi' },
  { token: ':moth-yay:', pose: 'caughtup', label: 'Yay' },
  { token: ':moth-listening:', pose: 'listening', label: 'Listening' },
  { token: ':moth-gaming:', pose: 'voice', label: 'Gaming' },
  { token: ':moth-sleepy:', pose: 'asleep', label: 'Sleepy' },
  { token: ':moth-hmm:', pose: 'curious', label: 'Hmm' },
  { token: ':moth-ouch:', pose: 'hurt', label: 'Ouch' },
  { token: ':moth-lost:', pose: 'lost', label: 'Lost' },
]
const BY = new Map(MOTH_REACTIONS.map((r) => [r.token, r]))

export function isMothReaction(e: string): boolean { return BY.has(e) }

/** Which moth draws reactions for this viewer: their mascot, but never none or the pose-less Mark. */
export function reactionMoth(setting: string | undefined, light: boolean): Exclude<MothId, 'mark'> {
  const id = pickMoth(setting, light)
  return id === null || id === 'mark' ? 'rosie' : id
}

/** SVG for a moth reaction token, or null if it isn't one. */
export function mothReactionSvg(e: string, size: number, setting: string | undefined, light: boolean): string | null {
  const r = BY.get(e)
  return r ? mothSvg(reactionMoth(setting, light), r.pose, size, light, null, true) : null
}

export function mothReactionLabel(e: string): string { return BY.get(e)?.label ?? e }
