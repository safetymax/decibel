#!/usr/bin/env node
// Writes site/src/data/releases.json from the public GitHub releases (safetymax/decibel-releases):
// the newest desktop app (latest v* release) and the newest server (server-latest + server-v<ver>).
// Files stay on GitHub; the site only links to them and shows size + SHA-256.
//   node tools/site-releases.mjs
import { execFileSync } from 'node:child_process';
import { writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const REPO = 'safetymax/decibel-releases';
const out = fileURLToPath(new URL('../site/src/data/releases.json', import.meta.url));
const api = (p) => JSON.parse(execFileSync('gh', ['api', `repos/${REPO}/${p}`], { encoding: 'utf8' }));
const sha = (a) => (a.digest || '').replace(/^sha256:/, '');
const asset = (a, os, arch, kind) => ({ os, arch, kind, file: a.name, size: a.size, sha256: sha(a), url: a.browser_download_url });

const desk = api('releases/latest');
if (!desk.tag_name.startsWith('v')) throw new Error(`latest release is ${desk.tag_name}, expected a desktop v* tag`);
const desktop = [];
for (const a of desk.assets) {
  if (a.name.endsWith('-setup.exe')) desktop.push(asset(a, 'windows', 'x64', 'installer'));
  else if (a.name.endsWith('.AppImage')) desktop.push(asset(a, 'linux', 'x64', 'appimage'));
  else if (a.name.endsWith('.deb')) desktop.push(asset(a, 'linux', 'x64', 'deb'));
}

const latest = api('releases/tags/server-latest');
const manifest = JSON.parse(execFileSync('gh', ['release', 'download', 'server-latest', '-R', REPO, '-p', 'latest-server.json', '-O', '-'], { encoding: 'utf8' }));
const meta = JSON.parse(Buffer.from(manifest.manifest, 'base64').toString('utf8'));
const srvRel = api(`releases/tags/server-v${meta.version}`);
const server = [];
for (const a of [...latest.assets, ...srvRel.assets]) {
  const m = a.name.match(/^decibel-server-[\d.]+-(linux|darwin|windows)-(amd64|arm64)(-gui)?(\.exe)?$/);
  if (a.name === 'Decibel-Server-Setup.exe') server.push(asset(a, 'windows', 'x64', 'installer'));
  else if (a.name === 'install.sh') server.push(asset(a, 'linux', 'x64', 'script'));
  else if (m && !m[3]) server.push(asset(a, m[1] === 'darwin' ? 'macos' : m[1], m[2] === 'amd64' ? 'x64' : 'arm64', 'binary'));
}
for (const a of [...desktop, ...server]) if (!/^[0-9a-f]{64}$/.test(a.sha256)) throw new Error(`no sha256 for ${a.file}`);

const data = {
  desktop: { version: desk.tag_name.slice(1), date: desk.published_at.slice(0, 10), assets: desktop },
  server: { version: meta.version, date: meta.date, assets: server },
};
writeFileSync(out, JSON.stringify(data, null, 2) + '\n');
console.log(`desktop ${data.desktop.version} (${desktop.length} files), server ${data.server.version} (${server.length} files) -> ${out}`);
