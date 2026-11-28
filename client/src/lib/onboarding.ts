/** Welcome questions (server internal/app/onboarding.go): the host asks new members a few questions,
 *  answers can give simple roles. Pure helpers here (vitest onboarding.test.ts). */
import { P } from './perm'
import type { Role } from './state/server.svelte'

export interface ObOption { id: string; label: string; role_id: string }
export interface ObQuestion { id: string; title: string; multi: boolean; options: ObOption[] }
export interface Onboarding { enabled: boolean; welcome: string; questions: ObQuestion[] }

/** Rights a role must not carry to be handed out by an answer (same list as the server). */
export const OB_UNSAFE = P.MANAGE_MESSAGES | P.KICK | P.BAN | P.TIMEOUT | P.MANAGE_CHANNELS | P.MANAGE_ROLES | P.MANAGE_SERVER |
  P.VIEW_AUDIT | P.MUTE_MEMBERS | P.DEAFEN_MEMBERS | P.MOVE_MEMBERS | P.MENTION_EVERYONE | P.ADMIN

/** Roles an answer may give: not @everyone, no moderation rights. */
export function safeRoles(roles: Role[]): Role[] {
  return roles.filter((r) => r.id !== 0 && (BigInt(r.perms || '0') & OB_UNSAFE) === 0n)
}

/** Short random id for questions and answers ([a-z0-9], unique enough inside one server's setup). */
export function obId(): string { return Math.random().toString(36).slice(2, 10) || 'x' + Date.now().toString(36) }

/** Toggle one answer: single-choice questions keep at most one pick. */
export function togglePick(picks: string[], q: ObQuestion, id: string): string[] {
  if (picks.includes(id)) return picks.filter((p) => p !== id)
  const others = q.multi ? picks : picks.filter((p) => !q.options.some((o) => o.id === p))
  return [...others, id]
}

export function emptyQuestion(): ObQuestion {
  return { id: obId(), title: '', multi: true, options: [{ id: obId(), label: '', role_id: '0' }] }
}

/** What's wrong with the setup before saving (the server checks again), or ''. */
export function obProblem(o: Onboarding): string {
  if (o.welcome.length > 500) return 'The welcome text is too long (500 characters at most).'
  if (o.questions.length > 5) return '5 questions at most.'
  if (o.enabled && !o.questions.length) return 'Add a question first, or turn the questions off.'
  for (const [i, q] of o.questions.entries()) {
    if (!q.title.trim()) return `Question ${i + 1} needs a title.`
    if (!q.options.length || q.options.length > 10) return `Question ${i + 1} needs 1 to 10 answers.`
    for (const [j, op] of q.options.entries()) if (!op.label.trim()) return `Question ${i + 1}, answer ${j + 1} needs a label.`
  }
  return ''
}
