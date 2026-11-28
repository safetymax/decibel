// Client themes: your own CSS variables + raw CSS, stored locally on this device only.
import { surface } from './contrast.svelte'
export interface Theme { name: string; vars: Record<string, string>; css: string }

const VAR_RE = /^--db-[a-z0-9-]{1,40}$/
const VALUE_RE = /^[^;{}<>\\]{1,200}$/

// Dawn = the light block of brand/tokens.css (kept identical by theme.test.ts).
const DAWN: Record<string, string> = {
  '--db-bg': '#f2f0f8', '--db-rail': '#e4e0ee', '--db-surface': '#faf9fd', '--db-surface-2': '#e9e5f2', '--db-surface-3': '#dcd5ea',
  '--db-hover': 'rgba(28, 23, 41, 0.04)', '--db-active': 'rgba(28, 23, 41, 0.08)', '--db-border': '#d8d2e4',
  '--db-text': '#1c1729', '--db-text-2': '#524a66', '--db-text-3': '#655d7a',
  '--db-accent': '#b8325a', '--db-accent-text': '#ffffff', '--db-accent-soft': 'rgba(184, 50, 90, 0.11)',
  '--db-highlight': '#7a5800', '--db-mention': '#f4ead0', '--db-mention-edge': '#d9be6c',
  '--db-ok': '#1d7352', '--db-info': '#2f5d96', '--db-warn': '#7a5800', '--db-danger': '#9e2a1f', '--db-danger-soft': 'rgba(158, 42, 31, 0.1)',
  '--db-shadow': '0 14px 44px rgba(40, 30, 70, 0.14)',
}

// Theme packs (Max picked all four, 2026-11-26; docs/brand/visual-tests.html D2-D5).
const NIGHT: Record<string, string> = {
  '--db-bg': '#09080d', '--db-rail': '#060509', '--db-surface': '#0d0b12', '--db-surface-2': '#17141e', '--db-surface-3': '#241f2e',
  '--db-hover': 'rgba(239, 234, 246, 0.05)', '--db-active': 'rgba(239, 234, 246, 0.09)', '--db-border': '#221e2a',
  '--db-text': '#e6e1ee', '--db-text-2': '#aca4bc', '--db-text-3': '#958ca6',
  '--db-accent': '#f08575', '--db-accent-text': '#200b08', '--db-accent-soft': 'rgba(240, 133, 117, 0.14)',
  '--db-highlight': '#e6c86a', '--db-mention': '#211c12', '--db-mention-edge': '#4a3d1c',
  '--db-ok': '#86c7a6', '--db-info': '#94adcb', '--db-warn': '#e6c86a', '--db-danger': '#f2707f', '--db-danger-soft': 'rgba(242, 112, 127, 0.14)',
  '--db-shadow': '0 14px 44px rgba(0, 0, 0, 0.7)',
}
const STUDIO: Record<string, string> = {
  '--db-bg': '#1c1d20', '--db-rail': '#18191b', '--db-surface': '#222326', '--db-surface-2': '#2b2c30', '--db-surface-3': '#36383d',
  '--db-hover': 'rgba(236, 236, 238, 0.05)', '--db-active': 'rgba(236, 236, 238, 0.09)', '--db-border': '#323338',
  '--db-text': '#ececee', '--db-text-2': '#b1b3ba', '--db-text-3': '#9a9ca4',
  '--db-accent': '#e9a36b', '--db-accent-text': '#24140a', '--db-accent-soft': 'rgba(233, 163, 107, 0.14)',
  '--db-highlight': '#d9c27a', '--db-mention': '#2c281d', '--db-mention-edge': '#544a2a',
  '--db-ok': '#8fc9a8', '--db-info': '#9fb3cc', '--db-warn': '#d9c27a', '--db-danger': '#f07c86', '--db-danger-soft': 'rgba(240, 124, 134, 0.14)',
  '--db-shadow': '0 14px 44px rgba(0, 0, 0, 0.5)',
}
const HIGH_CONTRAST: Record<string, string> = {
  '--db-bg': '#000000', '--db-rail': '#000000', '--db-surface': '#000000', '--db-surface-2': '#141414', '--db-surface-3': '#2b2b2b',
  '--db-hover': 'rgba(255, 255, 255, 0.1)', '--db-active': 'rgba(255, 255, 255, 0.16)', '--db-border': '#8a8a8a',
  '--db-text': '#ffffff', '--db-text-2': '#e6e6e6', '--db-text-3': '#cfcfcf',
  '--db-accent': '#ffb3a7', '--db-accent-text': '#000000', '--db-accent-soft': 'rgba(255, 179, 167, 0.2)',
  '--db-highlight': '#ffe27a', '--db-mention': '#2a2410', '--db-mention-edge': '#ffe27a',
  '--db-ok': '#9ff0c6', '--db-info': '#b8d4ff', '--db-warn': '#ffe27a', '--db-danger': '#ff9aa5', '--db-danger-soft': 'rgba(255, 154, 165, 0.2)',
  '--db-shadow': '0 0 0 1px #8a8a8a',
}
const FOREST: Record<string, string> = {
  '--db-bg': '#141e18', '--db-rail': '#101813', '--db-surface': '#18231c', '--db-surface-2': '#202e25', '--db-surface-3': '#2a3a30',
  '--db-hover': 'rgba(232, 240, 234, 0.05)', '--db-active': 'rgba(232, 240, 234, 0.09)', '--db-border': '#26352b',
  '--db-text': '#e8f0ea', '--db-text-2': '#abbdb1', '--db-text-3': '#94a89b',
  '--db-accent': '#f2a07b', '--db-accent-text': '#2a120a', '--db-accent-soft': 'rgba(242, 160, 123, 0.14)',
  '--db-highlight': '#e7d37c', '--db-mention': '#2a2a18', '--db-mention-edge': '#544e26',
  '--db-ok': '#97d4ad', '--db-info': '#a2bdd6', '--db-warn': '#e7d37c', '--db-danger': '#f4838c', '--db-danger-soft': 'rgba(244, 131, 140, 0.14)',
  '--db-shadow': '0 14px 44px rgba(0, 8, 2, 0.5)',
}

export const BUILTIN_THEMES: Theme[] = [
  { name: 'Dusk', vars: {}, css: '' },
  { name: 'Dawn', vars: DAWN, css: '' },
  { name: 'Night', vars: NIGHT, css: '' },
  { name: 'Studio', vars: STUDIO, css: '' },
  { name: 'Forest', vars: FOREST, css: '' },
  // Thicker focus rings and underlined links on top of the colors.
  { name: 'High contrast', vars: HIGH_CONTRAST, css: ':focus-visible { outline: 3px solid #ffe27a !important; outline-offset: 2px; }\na { text-decoration: underline; }' },
]

/** Injects exactly one <style id="user-theme">. Only valid --db-* variables with safe values are used. */
export function applyTheme(t: Theme) {
  let el = document.getElementById('user-theme') as HTMLStyleElement | null
  if (!el) { el = document.createElement('style'); el.id = 'user-theme'; document.head.appendChild(el) }
  const decls = Object.entries(t.vars).filter(([k, v]) => VAR_RE.test(k) && VALUE_RE.test(v)).map(([k, v]) => `  ${k}: ${v};`)
  el.textContent = `:root {\n${decls.join('\n')}\n}\n${t.css}`
  // names stay readable on this background (lib/contrast)
  const bg = getComputedStyle(document.documentElement).getPropertyValue('--db-bg').trim()
  if (bg) surface.bg = bg
}

export function parseThemeFile(text: string): Theme {
  const j = JSON.parse(text)
  if (j.decibel_theme !== 1 || typeof j.name !== 'string' || typeof j.vars !== 'object' || j.vars === null || Array.isArray(j.vars) || typeof (j.css ?? '') !== 'string') throw new Error('Not a Decibel theme file.')
  return { name: j.name.slice(0, 40), vars: j.vars, css: j.css ?? '' }
}

export const exportThemeFile = (t: Theme) => JSON.stringify({ decibel_theme: 1, ...t }, null, 2)

/** Editable tokens shown as pickers in the theme editor. */
export const EDITABLE: [string, string][] = [
  ['--db-bg', 'Background'], ['--db-surface', 'Panels'], ['--db-surface-2', 'Inputs and cards'], ['--db-rail', 'Server rail'], ['--db-highlight', 'Highlight'],
  ['--db-text', 'Text'], ['--db-text-2', 'Secondary text'], ['--db-accent', 'Accent'], ['--db-border', 'Borders'],
]
