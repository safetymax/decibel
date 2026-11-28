/** The server's "can friends reach me?" self-test (server request `server.reach`). */
export interface ReachReport {
  verdict: string
  public_addr: string
  mapping: string
  checks: { name: string; result: string; ok: boolean }[]
  fix: string[] | null
}

const LABELS: Record<string, { word: string; text: string; tone: 'ok' | 'warn' | 'bad' }> = {
  yes: { word: 'Yes', text: 'Yes, friends can reach this server from their homes.', tone: 'ok' },
  probably: { word: 'Probably', text: 'Probably. The server could not test itself from the inside; a friend opening an invite confirms it.', tone: 'warn' },
  no: { word: 'No', text: "Not yet: friends outside the host's home can't reach this server.", tone: 'bad' },
  tailscale: { word: 'Through Tailscale', text: 'Through Tailscale: friends in the same Tailscale network can reach it.', tone: 'ok' },
  checking: { word: 'Checking…', text: 'Still checking…', tone: 'warn' },
}

export function reachLabel(verdict: string) {
  return LABELS[verdict] ?? { word: 'Unknown', text: 'Unknown.', tone: 'warn' as const }
}
