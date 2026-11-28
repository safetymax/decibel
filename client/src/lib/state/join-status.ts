import type { ConnState, ProtoError } from '../net/conn'

const ERR: Record<string, string> = {
  bad_password: 'Wrong server password.', rules: 'You need to accept the rules.',
  bad_invite: 'This invite is invalid, used up, or expired. Ask the host for a new one.',
  invite_required: 'This server needs a valid invite.', banned: 'This identity is banned from the server.',
  raid_lock: 'The server is not accepting new members right now.', bad_pow: 'The anti-spam check failed. Try again.',
  bad_server_sig: 'The server could not prove its identity. Do not join.',
}

/** Plain-language status for the join page. `blocking` = must not continue. */
export function joinStatus(state: ConnState | undefined, error: ProtoError | null, mismatch: { pinned: string; got: string } | null): { text: string; blocking: boolean } {
  if (state === 'fp_mismatch' || mismatch) {
    return { blocking: true, text: 'This server is answering with a different key than the one Decibel remembered for this address. Someone may be pretending to be it. Do not join unless the host confirms they changed the server key.' }
  }
  if (error) return { blocking: false, text: ERR[error.code] ?? error.msg ?? error.code }
  if (state === 'verifying') return { blocking: false, text: 'Checking server identity…' }
  if (state === 'connecting') return { blocking: false, text: 'Connecting…' }
  return { blocking: false, text: '' }
}
