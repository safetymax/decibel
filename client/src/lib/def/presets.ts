import type { DEF } from './validate'

/** Built-in effect presets for the profile editor. All pass validateDEF (incl. the flash check). */
export const PRESETS: { name: string; description: string; def: DEF }[] = [
  { name: 'Night sky', description: 'Deep blue card with drifting stars', def: { v: 1, duration_ms: 6000, loop: true, trigger: 'always', layers: [
    { kind: 'gradient', stops: [{ color: '#0b1026ff', at: 0 }, { color: '#2b3a7aff', at: 1000 }], angle: 165 },
    { kind: 'particles', shape: 'star', color: '#e8ecff', rate: 4, max: 18, life_ms: 3500, speed: 60, gravity: -40, area: 'card' }] } },
  { name: 'Golden glow', description: 'Warm glow around the avatar and a golden name', def: { v: 1, duration_ms: 4000, loop: true, trigger: 'always', layers: [
    { kind: 'frame', target: 'avatar', color: '#ffd27f', width: 3, style: 'glow' },
    { kind: 'name', colors: ['#ffd27f', '#ff9f5a'], glow: 450 }] } },
  { name: 'Aurora drift', description: 'Slowly shifting northern-lights colors', def: { v: 1, duration_ms: 14000, loop: true, trigger: 'always', layers: [
    { kind: 'gradient', stops: [{ color: '#0f2027ff', at: 0 }, { color: '#1f6f6aff', at: 600 }, { color: '#5b3a8cff', at: 1000 }], angle: 200, easing: 'ease',
      keys: [{ at: 0, hue: 0 }, { at: 500, hue: 50 }, { at: 1000, hue: 0 }] }] } },
  { name: 'Embers', description: 'Sparks rising from the avatar', def: { v: 1, duration_ms: 4000, loop: true, trigger: 'always', layers: [
    { kind: 'gradient', stops: [{ color: '#1a0f0cff', at: 0 }, { color: '#3a1a10ff', at: 1000 }], angle: 180 },
    { kind: 'particles', shape: 'spark', color: '#ff9a3c', rate: 10, max: 30, life_ms: 1600, speed: 220, gravity: -300, area: 'avatar' }] } },
  { name: 'Soft pulse', description: 'A calm breathing frame around the card', def: { v: 1, duration_ms: 3200, loop: true, trigger: 'always', layers: [
    { kind: 'frame', target: 'card', color: '#7c8cff', width: 2, style: 'solid', easing: 'ease', keys: [{ at: 0, opacity: 400 }, { at: 500, opacity: 1000 }, { at: 1000, opacity: 400 }] }] } },
  { name: 'Neon name', description: 'Cyan and magenta name with a soft glow on hover', def: { v: 1, duration_ms: 4000, loop: true, trigger: 'hover', layers: [
    { kind: 'name', colors: ['#3cf0ff', '#ff4fd8'], glow: 700 },
    { kind: 'frame', target: 'avatar', color: '#3cf0ff', width: 2, style: 'double' }] } },
]
