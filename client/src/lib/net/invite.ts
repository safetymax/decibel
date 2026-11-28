export interface Invite { host: string; port: number; fp: string; code?: string; setup?: string }

const FP_RE = /^[0-9A-F]{32}$/

/** Accepts decibel://host:port/?fp=..&i=..[&s=setup] and https://host:port/join/<code>#fp=.. */
export function parseInvite(link: string): Invite {
  const raw = link.trim()
  let url: URL
  const isDecibel = /^decibel:\/\//i.test(raw)
  try {
    // A non-special scheme keeps every explicit port (https:// would drop :443).
    url = new URL(isDecibel ? raw.replace(/^decibel:/i, 'x-decibel:') : raw)
  } catch {
    throw new Error('That does not look like a Decibel invite link.')
  }
  let fp: string | null, code: string | null, setup: string | null = null
  if (isDecibel) {
    fp = url.searchParams.get('fp'); code = url.searchParams.get('i'); setup = url.searchParams.get('s')
  } else {
    const m = url.pathname.match(/^\/join\/([a-z0-9]+)$/)
    code = m ? m[1] : null
    fp = new URLSearchParams(url.hash.slice(1)).get('fp')
  }
  fp = (fp ?? '').toUpperCase()
  if (!FP_RE.test(fp)) throw new Error('The invite is missing the server fingerprint, so its identity cannot be checked.')
  const port = url.port ? Number(url.port) : isDecibel ? 7700 : url.protocol === 'https:' ? 443 : 80
  return { host: url.hostname.replace(/^\[|\]$/g, ''), port, fp, code: code || undefined, setup: setup || undefined }
}

export const hostPort = (i: { host: string; port: number }) => `${i.host.includes(':') ? `[${i.host}]` : i.host}:${i.port}`
