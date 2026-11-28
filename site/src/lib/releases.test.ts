import { describe, it, expect } from 'vitest';
import { loadReleases, find, binaries, humanSize, type Asset } from './releases';
import real from '../data/releases.json';

const a = (os: Asset['os'], arch: Asset['arch'], kind: Asset['kind'] = 'binary'): Asset => ({
  os, arch, kind, file: `decibel-${os}-${arch}`, size: 10, sha256: 'a'.repeat(64), url: `https://example.org/${os}`,
});

describe('releases', () => {
  it('treats missing data as no builds', () => {
    expect(loadReleases(undefined).desktop.assets).toEqual([]);
    expect(loadReleases({}).server.assets).toEqual([]);
  });
  it('rejects malformed entries and non-https links', () => {
    expect(() => loadReleases({ desktop: { assets: [{ os: 'linux' }] } })).toThrow();
    expect(() => loadReleases({ server: { assets: 'nope' } })).toThrow();
    expect(() => loadReleases({ server: { assets: [{ ...a('linux', 'x64'), sha256: 'zz' }] } })).toThrow();
    expect(() => loadReleases({ server: { assets: [{ ...a('linux', 'x64'), url: 'downloads/x' }] } })).toThrow();
  });
  it('find + binaries order linux, windows, macos', () => {
    const c = { version: '1', date: '', assets: [a('macos', 'arm64'), a('windows', 'x64', 'installer'), a('linux', 'arm64'), a('linux', 'x64')] };
    expect(find(c, 'windows', 'installer')?.os).toBe('windows');
    expect(find(c, 'linux', 'deb')).toBeUndefined();
    expect(binaries(c).map((x) => `${x.os}-${x.arch}`)).toEqual(['linux-x64', 'linux-arm64', 'macos-arm64']);
  });
  it('the generated releases.json is valid and has the main downloads', () => {
    const r = loadReleases(real);
    expect(find(r.desktop, 'windows', 'installer')).toBeTruthy();
    expect(find(r.desktop, 'linux', 'appimage')).toBeTruthy();
    expect(find(r.server, 'windows', 'installer')).toBeTruthy();
  });
  it('humanSize', () => {
    expect(humanSize(14930080)).toBe('14.2 MB');
    expect(humanSize(512)).toBe('512 B');
  });
});
