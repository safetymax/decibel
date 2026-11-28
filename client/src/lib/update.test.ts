import { describe, expect, it } from 'vitest'
import { mainScript, updateBar } from './update'

const info = { version: '0.1.2', current: '0.1.1', notes: null, can_install: true, releases_page: 'https://github.com/x/decibel-releases/releases/latest' }

describe('updateBar', () => {
  it('offers restart when the app can update itself', () => {
    expect(updateBar(info, null)).toEqual({ text: 'Decibel 0.1.2 is ready.', action: 'restart' })
  })
  it('offers a download link for installs that cannot update themselves (Linux .deb)', () => {
    expect(updateBar({ ...info, can_install: false }, null)).toEqual({ text: 'Decibel 0.1.2 is available.', action: 'download', href: info.releases_page })
  })
  it('stays hidden after "Later" for that version, but shows a newer one', () => {
    expect(updateBar(info, '0.1.2')).toBeNull()
    expect(updateBar({ ...info, version: '0.1.3' }, '0.1.2')).not.toBeNull()
  })
  it('shows nothing without an update', () => {
    expect(updateBar(null, null)).toBeNull()
  })
  it('offers Reload when the local web client was rebuilt, until Later', () => {
    expect(updateBar(null, null, true)).toEqual({ text: 'A new version of Decibel is installed on this computer.', action: 'reload' })
    expect(updateBar(null, 'web', true)).toBeNull()
  })
})

describe('mainScript', () => {
  it('finds the hashed entry script of a vite build', () => {
    expect(mainScript('<head><script type="module" crossorigin src="/assets/index-AbC123.js"></script>')).toBe('/assets/index-AbC123.js')
    expect(mainScript('<script src="/other.js"></script>')).toBeNull()
  })
})
