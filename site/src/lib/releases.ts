export type OS = 'linux' | 'windows' | 'macos';
export type Arch = 'x64' | 'arm64';
export type Kind = 'installer' | 'appimage' | 'deb' | 'script' | 'binary';
export type Asset = { os: OS; arch: Arch; kind: Kind; file: string; size: number; sha256: string; url: string };
export type Channel = { version: string; date: string; assets: Asset[] };
export type Releases = { desktop: Channel; server: Channel };

const OSES: OS[] = ['linux', 'windows', 'macos'];
const ARCHES: Arch[] = ['x64', 'arm64'];
const KINDS: Kind[] = ['installer', 'appimage', 'deb', 'script', 'binary'];

function isAsset(a: unknown): a is Asset {
  if (!a || typeof a !== 'object') return false;
  const x = a as Record<string, unknown>;
  return (
    OSES.includes(x.os as OS) &&
    ARCHES.includes(x.arch as Arch) &&
    KINDS.includes(x.kind as Kind) &&
    typeof x.file === 'string' && x.file.length > 0 &&
    typeof x.size === 'number' && x.size >= 0 &&
    typeof x.sha256 === 'string' && /^[0-9a-f]{64}$/.test(x.sha256) &&
    typeof x.url === 'string' && /^https:\/\//.test(x.url)
  );
}

function channel(v: unknown, name: string): Channel {
  if (!v || typeof v !== 'object') return { version: '', date: '', assets: [] };
  const c = v as Record<string, unknown>;
  const list = c.assets ?? [];
  if (!Array.isArray(list)) throw new Error(`releases: ${name}.assets must be a list`);
  return {
    version: typeof c.version === 'string' ? c.version : '',
    date: typeof c.date === 'string' ? c.date : '',
    assets: list.map((a, i) => {
      if (!isAsset(a)) throw new Error(`releases: ${name}.assets[${i}] is not a valid asset`);
      return a;
    }),
  };
}

/** Validates the generated releases.json (tools/site-releases.mjs). Missing data means "no builds yet". */
export function loadReleases(json: unknown): Releases {
  const j = (json && typeof json === 'object' ? json : {}) as Record<string, unknown>;
  return { desktop: channel(j.desktop, 'desktop'), server: channel(j.server, 'server') };
}

export function find(c: Channel, os: OS, kind: Kind, arch: Arch = 'x64'): Asset | undefined {
  return c.assets.find((a) => a.os === os && a.kind === kind && a.arch === arch);
}

export function binaries(c: Channel): Asset[] {
  return c.assets
    .filter((a) => a.kind === 'binary')
    .sort((a, b) => OSES.indexOf(a.os) - OSES.indexOf(b.os) || ARCHES.indexOf(a.arch) - ARCHES.indexOf(b.arch));
}

export function humanSize(n: number): string {
  if (n < 1024) return `${n} B`;
  const units = ['KB', 'MB', 'GB'];
  let v = n / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  return `${v.toFixed(1)} ${units[i]}`;
}

export const OS_LABEL: Record<string, string> = { linux: 'Linux', windows: 'Windows', macos: 'macOS' };

/** Human label for a build: what kind of machine it is for, per OS. */
export function archLabel(os: string, arch: string): string {
  if (arch === 'x64') return 'x64 (Intel or AMD)';
  if (os === 'macos') return 'arm64 (Apple Silicon: M1 or newer)';
  if (os === 'windows') return 'arm64 (ARM laptops, e.g. Snapdragon)';
  return 'arm64 (Raspberry Pi 4/5, ARM servers)';
}

export const INSTALL_SH = 'curl -fsSL https://github.com/safetymax/decibel-releases/releases/download/server-latest/install.sh | sh';
