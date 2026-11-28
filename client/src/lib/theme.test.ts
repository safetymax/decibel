// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { applyTheme, parseThemeFile, BUILTIN_THEMES } from './theme'

const brand = readFileSync(resolve(process.cwd(), '../brand/tokens.css'), 'utf8')
const lightBlock = brand.slice(brand.indexOf('[data-theme="light"] {'))
const vars = (css: string) => Object.fromEntries([...css.matchAll(/(--db-[a-z0-9-]+):\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]))

describe('applyTheme', () => {
  it('applyTheme replaces previous style and only sets --db- vars from vars map', () => {
    applyTheme({ name: 'a', vars: { '--db-bg': '#101010', color: 'red', '--other': 'x' }, css: '.a{}' })
    applyTheme({ name: 'b', vars: { '--db-accent': '#ff8800' }, css: '.b{}' })
    const styles = document.querySelectorAll('style#user-theme')
    expect(styles.length).toBe(1)
    const text = styles[0].textContent!
    expect(text).toContain('--db-accent: #ff8800')
    expect(text).not.toContain('--db-bg')
    expect(text).not.toContain('color: red')
    expect(text).not.toContain('--other')
    expect(text).toContain('.b{}')
  })
  it('rejects values that could break out of the declaration', () => {
    applyTheme({ name: 'c', vars: { '--db-bg': 'red;} body{display:none' }, css: '' })
    expect(document.querySelector('style#user-theme')!.textContent).not.toContain('display:none')
  })
  it('parses exported theme files and rejects junk', () => {
    const t = parseThemeFile(JSON.stringify({ decibel_theme: 1, name: 'Mine', vars: { '--db-bg': '#000000' }, css: '' }))
    expect(t.name).toBe('Mine')
    expect(() => parseThemeFile('{"name":"x"}')).toThrow()
    expect(() => parseThemeFile('{"decibel_theme":1,"name":"x","vars":null}')).toThrow()
  })
  it('built-ins: Dusk, Dawn and the theme packs', () => {
    expect(BUILTIN_THEMES.map((t) => t.name)).toEqual(['Dusk', 'Dawn', 'Night', 'Studio', 'Forest', 'High contrast'])
  })
  it('every built-in theme keeps text readable (WCAG AA 4.5:1; High contrast 7:1)', () => {
    const lum = (hex: string) => { const c = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2] }
    const ratio = (a: string, b: string) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05) }
    for (const t of BUILTIN_THEMES.filter((t) => t.vars['--db-bg'])) {
      const v = t.vars, min = t.name === 'High contrast' ? 7 : 4.5
      for (const [fg, bg] of [['--db-text', '--db-bg'], ['--db-text-2', '--db-surface'], ['--db-text-3', '--db-surface'], ['--db-text-3', '--db-bg'], ['--db-accent-text', '--db-accent']]) {
        expect(ratio(v[fg], v[bg]), `${t.name}: ${fg} on ${bg}`).toBeGreaterThanOrEqual(min)
      }
    }
  })
  it('built-in Dawn matches brand tokens', () => {
    expect(BUILTIN_THEMES.find((t) => t.name === 'Dawn')!.vars).toEqual(vars(lightBlock.slice(0, lightBlock.indexOf('}'))))
  })
  it('client tokens are the brand tokens', () => {
    expect(readFileSync(resolve(process.cwd(), 'src/lib/tokens.css'), 'utf8')).toBe(brand)
  })
})
