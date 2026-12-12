import { rosie } from './rosie.generated.js'

// Only fixed shapes and colors go into the SVG, so rendering it with {@html} is safe.

export type MothId = 'rosie' | 'luna' | 'dusk' | 'mark'
/** Seasonal touch (opt-in, Settings > Appearance): a scarf in winter, a flower in spring, a leaf in autumn. */
export type Season = 'winter' | 'spring' | 'autumn'
export type MothPose = 'hello' | 'listening' | 'voice' | 'caughtup' | 'asleep' | 'curious' | 'perched' | 'lost' | 'hurt'
interface Pal { name: string; fore: string; foreTop?: string; foreEdge: string; band: string; hind: string; body: string; fuzz: string; ant: string; eye: string; blush: string; legs?: string; scarf?: [string, string, string]; line?: string; stripe?: string; bandEdge?: string; spot: string | null; tails: boolean }
interface Pose { bandage?: boolean; wings?: number; wave?: number; ant?: number; eyes?: 'open' | 'happy' | 'closed'; mouth?: 'smile' | 'o' | 'none'; listen?: boolean; phones?: boolean; size?: number; season?: Season | null }
let seq = 0

const P: Record<'luna' | 'dusk', Pal> = {
  luna:  { name: 'Luna', foreTop: '#b5cbe4', legs: '#9db7d5', fore: '#93aed0', foreEdge: '#7f9cc0', band: '#cfe0f2', hind: '#b8cde4', body: '#efeaf6', fuzz: '#ffffff', ant: '#f3d67a', eye: '#26222f', blush: '#ff8f7e', spot: '#f3d67a', tails: true, scarf: ['#ff8f7e', '#ffa597', '#8f3d45'] },
  dusk:  { name: 'Dusk', foreTop: '#5a4a78', legs: '#ff8f7e', fore: '#463a5e', foreEdge: '#3a3049', band: '#6b5a8a', hind: '#5a4a75', body: '#d8cde8', fuzz: '#efeaf6', ant: '#ff8f7e', eye: '#1b1824', blush: '#ff8f7e', spot: '#ff8f7e', tails: false },
}

// ---------- the moth: one drawing, many poses ----------
// Pose: wings (0 = open, 1 = folded back like a resting moth), wave (left forewing raised), ant (antenna lift 0..1),
// eyes ('open'|'happy'|'closed'), mouth ('smile'|'o'|'none'), listen (sound arcs), phones (headphones).
function moth(pal: Pal, o: Pose = {}): string {
  const { bandage = false, wings = 0, wave = 0, ant = 0, eyes = 'open', mouth = 'smile', listen = false, phones = false, size = 160, season = null } = o
  const uid = 'm' + (++seq).toString(36)
  const X = (s: number, x: number) => (100 + s * x).toFixed(1)
  const wing = (s: number) => {
    // resting moths sweep the wings back along the body; waving lifts one forewing
    const fold = s * wings * 52
    const lift = s < 0 ? -wave * 26 : 0
    const fore = `M${X(s, 9)} 98 C ${X(s, 30)} 84, ${X(s, 62)} 70, ${X(s, 90)} 72 Q ${X(s, 98)} 74 ${X(s, 94)} 84 C ${X(s, 88)} 104, ${X(s, 80)} 120, ${X(s, 66)} 128 C ${X(s, 46)} 132, ${X(s, 24)} 124, ${X(s, 11)} 116 Z`
    const band = `M${X(s, 30)} 90 C ${X(s, 46)} 82, ${X(s, 62)} 78, ${X(s, 74)} 80 C ${X(s, 70)} 96, ${X(s, 64)} 110, ${X(s, 54)} 122 C ${X(s, 44)} 120, ${X(s, 34)} 114, ${X(s, 26)} 108 C ${X(s, 30)} 102, ${X(s, 31)} 96, ${X(s, 30)} 90 Z`
    const veins = `M${X(s, 14)} 104 Q ${X(s, 50)} 90 ${X(s, 86)} 78 M${X(s, 14)} 108 Q ${X(s, 48)} 104 ${X(s, 80)} 104 M${X(s, 14)} 112 Q ${X(s, 40)} 118 ${X(s, 62)} 126`
    const hind = pal.tails
      ? `M${X(s, 10)} 114 C ${X(s, 36)} 112, ${X(s, 60)} 120, ${X(s, 60)} 136 C ${X(s, 60)} 150, ${X(s, 50)} 156, ${X(s, 46)} 168 C ${X(s, 44)} 178, ${X(s, 48)} 186, ${X(s, 42)} 190 C ${X(s, 34)} 180, ${X(s, 30)} 162, ${X(s, 20)} 148 C ${X(s, 12)} 138, ${X(s, 8)} 128, ${X(s, 10)} 114 Z`
      : `M${X(s, 10)} 114 C ${X(s, 36)} 110, ${X(s, 62)} 118, ${X(s, 62)} 136 C ${X(s, 62)} 152, ${X(s, 44)} 162, ${X(s, 28)} 156 C ${X(s, 16)} 150, ${X(s, 8)} 136, ${X(s, 10)} 114 Z`
    const spot = pal.spot ? `<circle cx="${X(s, 38)}" cy="136" r="7" fill="none" stroke="${pal.spot}" stroke-width="2.6"/><circle cx="${X(s, 38)}" cy="136" r="2.4" fill="${pal.spot}"/>` : ''
    return `<g transform="rotate(${fold} ${X(s, 10)} 108)">
      <path d="${hind}" fill="${pal.hind}" stroke="${pal.foreEdge}" stroke-opacity=".35" stroke-width="1.5"/>${spot}
      <g transform="rotate(${lift} ${X(s, 10)} 104)">
        <path d="${fore}" fill="url(#${uid}f)" stroke="${pal.foreEdge}" stroke-width="2" stroke-linejoin="round"/>
        <path d="${band}" fill="${pal.band}" opacity=".95"${pal.bandEdge ? ` stroke="${pal.bandEdge}" stroke-width="1.6"` : ''}/>
        <path d="${veins}" stroke="${pal.foreEdge}" stroke-opacity=".35" stroke-width="1.4" fill="none" stroke-linecap="round"/>
      </g>
    </g>`
  }
  // feathery (plumed) antenna: a soft leaf shape behind a curved shaft with combs on both sides
  const antenna = (s: number) => {
    const lift = ant * 12
    const x0 = 100 + s * 8, y0 = 76, cx = 100 + s * 10, cy = 40 - lift, x1 = 100 + s * 34, y1 = 30 - lift
    const pt = (t: number): [number, number] => { const m = 1 - t; return [m * m * x0 + 2 * m * t * cx + t * t * x1, m * m * y0 + 2 * m * t * cy + t * t * y1] }
    let combs = ''
    for (let k = 1; k <= 8; k++) {
      const t = 0.18 + k * 0.09, [x, y] = pt(t), [x2, y2] = pt(t + 0.01)
      const dx = x2 - x, dy = y2 - y, l = Math.hypot(dx, dy), nx = -dy / l, ny = dx / l
      const len = 7.5 * Math.sin(Math.PI * Math.min(1, t * 1.15))
      combs += `<path d="M${(x - nx * len).toFixed(1)} ${(y - ny * len - 1.5).toFixed(1)} L${x.toFixed(1)} ${y.toFixed(1)} L${(x + nx * len).toFixed(1)} ${(y + ny * len - 1.5).toFixed(1)}"/>`
    }
    return `<g fill="none" stroke-linecap="round" stroke-linejoin="round">
      <g stroke="${pal.ant}" stroke-width="1.6" opacity=".85">${combs}</g>
      <path d="M${x0} ${y0} Q ${cx} ${cy} ${x1} ${y1}" stroke="${pal.ant}" stroke-width="3"/>
    </g>`
  }
  // fluffy collar: a symmetric ruff of soft circles under the head (rosy maple moths are very fluffy)
  let mane = '', maneLine = ''
  for (let k = 0; k < 11; k++) { const a = Math.PI * (0.02 + 0.96 * k / 10); const big = k % 2 === 0
    mane += `<circle cx="${(100 + Math.cos(a) * 22).toFixed(1)}" cy="${(108 + Math.sin(a) * 9).toFixed(1)}" r="${big ? 8.5 : 7}" fill="${big ? pal.fuzz : pal.body}"/>`
    maneLine += `<circle cx="${(100 + Math.cos(a) * 22).toFixed(1)}" cy="${(108 + Math.sin(a) * 9).toFixed(1)}" r="${big ? 8.5 : 7}"/>` }
  // seasonal touches: calm colors from the brand, drawn over the fluff (scarf) or by the right antenna
  const [sc, scLight, scEdge] = pal.scarf ?? ['#9db7d5', '#b5cbe4', '#3d5677']
  const scarf = `<g stroke="${scEdge}" stroke-width="1.4" stroke-linejoin="round">
      <path d="M118 112 C 122 126, 124 140, 120 152 L 109 150 C 112 140, 112 128, 108 116 Z" fill="${sc}"/>
      <path d="M77 106 C 90 116, 110 116, 123 106 L 125 115 C 110 126, 90 126, 75 115 Z" fill="${scLight}"/>
      <path d="M112 148 l-1 6 M116 149 l0 6 M120 150 l1 5" stroke="${sc}" stroke-width="2" stroke-linecap="round"/>
      <path d="M88 116 l2 -8 M100 118 v-8 M112 116 l-2 -8 M114 132 l8 -2" stroke="${scEdge}" stroke-opacity=".45" stroke-width="2.4" fill="none"/>
    </g>`
  const flower = `<g transform="translate(128 34)"><g fill="#f6f2fb" stroke="#8f7fae" stroke-width="1.3">${[0, 72, 144, 216, 288].map((r) => `<ellipse cx="0" cy="-6" rx="4" ry="6" transform="rotate(${r})"/>`).join('')}</g><circle r="3.6" fill="#f3d67a"/></g>`
  const leaf = (a: number) => `<g transform="translate(140 ${(30 - a * 12).toFixed(1)}) rotate(-30)"><path d="M0 0 C 6 -12, 20 -12, 24 0 C 20 12, 6 12, 0 0 Z" fill="#e0894a" stroke="#a65a2a" stroke-width="1.3"/><path d="M0 0 L 20 0 M8 0 l5 -4 M8 0 l5 4" stroke="#a65a2a" stroke-width="1.2" fill="none" stroke-linecap="round"/></g>`
  const eyesSvg = eyes === 'open'
    ? `<ellipse cx="91" cy="92" rx="6.8" ry="8.4" fill="${pal.eye}"/><ellipse cx="109" cy="92" rx="6.8" ry="8.4" fill="${pal.eye}"/>
       <circle cx="93.6" cy="88.6" r="2.6" fill="#fff"/><circle cx="111.6" cy="88.6" r="2.6" fill="#fff"/><circle cx="89" cy="95.5" r="1.1" fill="#fff" opacity=".7"/><circle cx="107" cy="95.5" r="1.1" fill="#fff" opacity=".7"/>`
    : eyes === 'happy'
      ? `<path d="M85 94 q6 -8 12 0 M103 94 q6 -8 12 0" stroke="${pal.eye}" stroke-width="3.2" fill="none" stroke-linecap="round"/>`
      : `<path d="M85 92 q6 5 12 0 M103 92 q6 5 12 0" stroke="${pal.eye}" stroke-width="3.2" fill="none" stroke-linecap="round"/>`
  const mouthSvg = mouth === 'smile' ? `<path d="M96 102.5 q4 4 8 0" stroke="${pal.eye}" stroke-width="2.4" fill="none" stroke-linecap="round"/>`
    : mouth === 'o' ? `<ellipse cx="100" cy="104" rx="2.6" ry="3.2" fill="${pal.eye}"/>` : ''
  const listenSvg = listen ? `<g stroke="#f3d67a" stroke-width="3.2" fill="none" stroke-linecap="round"><path d="M152 22 a13 13 0 0 1 0 20"/><path d="M160 14 a25 25 0 0 1 0 36" opacity=".6"/></g>` : ''
  const phonesSvg = phones ? `<g><path d="M75 92 C 75 60, 125 60, 125 92" stroke="#2f2a3b" stroke-width="5" fill="none" stroke-linecap="round"/><rect x="69" y="84" width="11" height="18" rx="5" fill="#ff8f7e" stroke="#2f2a3b" stroke-width="2.2"/><rect x="120" y="84" width="11" height="18" rx="5" fill="#ff8f7e" stroke="#2f2a3b" stroke-width="2.2"/></g>` : ''
  return `<svg class="m" width="${size}" height="${size}" viewBox="0 0 200 200" role="img" aria-label="${pal.name} the moth">
    <defs><linearGradient id="${uid}f" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="${pal.foreTop ?? pal.fore}"/><stop offset="1" stop-color="${pal.fore}"/></linearGradient></defs>
    ${wing(-1)}${wing(1)}
    ${antenna(-1)}${antenna(1)}
    ${pal.line ? `<g fill="${pal.line}" stroke="${pal.line}" stroke-width="5"><ellipse cx="100" cy="134" rx="13" ry="21"/>${maneLine}<circle cx="100" cy="93" r="20"/></g>` : ''}
    <ellipse cx="100" cy="134" rx="13" ry="21" fill="${pal.body}"/>
    <path d="M90 130 q10 3 20 0 M89 138 q11 3 22 0 M91 146 q9 3 18 0" stroke="${pal.stripe ?? pal.fuzz}" stroke-width="2.6" fill="none" stroke-linecap="round"/>
    <path d="M94 154 l-3 7 M106 154 l3 7" stroke="${pal.legs ?? pal.blush}" stroke-width="2.6" stroke-linecap="round"/>
    ${mane}
    ${season === 'winter' ? scarf : ''}
    <circle cx="100" cy="93" r="20" fill="${pal.body}"/>
    <path d="M84 84 q16 -14 32 0" stroke="${pal.fuzz}" stroke-width="5" stroke-linecap="round" fill="none" opacity=".7"/>
    <circle cx="86" cy="101" r="4.4" fill="${pal.blush}" opacity=".5"/><circle cx="114" cy="101" r="4.4" fill="${pal.blush}" opacity=".5"/>
    ${eyesSvg}${mouthSvg}${phonesSvg}${listenSvg}${season === 'spring' ? flower : season === 'autumn' ? leaf(ant) : ''}${bandage ? `<g transform="rotate(-28 112 78)"><rect x="101" y="73" width="22" height="9" rx="4.5" fill="#f6e7d8" stroke="#d8b89a" stroke-width="1.2"/><rect x="108" y="73" width="8" height="9" fill="#e9d2bb"/></g>` : ''}
  </svg>`
}

// M4: the flat mark-moth, wings are the Ripple arcs mirrored (for tiny sizes and the website).
function markMoth(size = 160, dark = true): string {
  const c = dark ? { a: '#ff8f7e', b: '#f3d67a', body: '#efeaf6' } : { a: '#b8325a', b: '#7a5800', body: '#1c1729' }
  return `<svg class="m" width="${size}" height="${size}" viewBox="0 0 200 200" fill="none" stroke-linecap="round" role="img" aria-label="Mark moth">
    <g stroke-width="13">
      <path d="M88 64 a40 40 0 0 0 0 72" stroke="${c.b}"/><path d="M80 34 a70 70 0 0 0 0 132" stroke="${c.a}"/>
      <path d="M112 64 a40 40 0 0 1 0 72" stroke="${c.b}"/><path d="M120 34 a70 70 0 0 1 0 132" stroke="${c.a}"/>
    </g>
    <ellipse cx="100" cy="102" rx="11" ry="30" fill="${c.body}"/>
    <path d="M96 74 q-8 -22 -18 -28 M104 74 q8 -22 18 -28" stroke="${c.body}" stroke-width="4"/>
  </svg>`
}


export const MOTHS: [MothId | 'auto' | 'off', string][] = [['auto', 'Match the theme'], ['rosie', 'Rosie'], ['luna', 'Luna'], ['dusk', 'Dusk'], ['mark', 'Mark'], ['off', 'None']]

const POSES: Record<MothPose, Pose> = {
  hello: { wave: 1, eyes: 'happy' }, listening: { ant: 1, listen: true, mouth: 'o' }, voice: { phones: true, eyes: 'happy' },
  caughtup: { wings: 0.2, eyes: 'happy' }, asleep: { wings: 1, eyes: 'closed', mouth: 'none' }, curious: { ant: 0.6, mouth: 'o' },
  perched: { wings: 0.8, eyes: 'happy' }, lost: { ant: 0.9, mouth: 'o', wave: 0.4 }, hurt: { bandage: true, mouth: 'o', wings: 0.3 },
}

/** Which moth to show for a setting and the current theme (auto: Rosie on dark, Dusk on light). null = none. */
export function pickMoth(setting: string | undefined, lightTheme: boolean): MothId | null {
  if (setting === 'off') return null
  if (setting === 'rosie' || setting === 'luna' || setting === 'dusk' || setting === 'mark') return setting
  return lightTheme ? 'dusk' : 'rosie'
}

/** Season for a date (local time): Dec-Feb winter, Mar-May spring, Sep-Nov autumn, summer none. */
export function seasonOf(d: Date = new Date()): Season | null {
  const m = d.getMonth()
  return m === 11 || m <= 1 ? 'winter' : m <= 4 ? 'spring' : m >= 8 ? 'autumn' : null
}

const nightPoses: Record<MothPose, keyof typeof rosie> = {
  hello: 'hey', listening: 'rosie', voice: 'voice', caughtup: 'laugh', asleep: 'rest',
  curious: 'curious', perched: 'rosie', lost: 'curious', hurt: 'curious',
}

// Keep message reactions distinguishable even at small sizes. Only decorative
// instances may substitute the simplified neutral pose.
function nightRosie(pose: MothPose, size: number, season: Season | null, reaction: boolean) {
  const small = size < 48 && !reaction
  const body = rosie[small ? 'tiny' : nightPoses[pose]]
  const extra = small ? '' : ({
    listening: '<path d="M383 47q23 16 0 32m15-47q40 31 0 62" stroke="#ffd575" stroke-width="12"/>',
    lost: '<path d="M79 43c0-36 56-30 41 0-5 10-18 7-18 22m0 21v1" stroke="#ffd575" stroke-width="13"/>',
    hurt: '<g transform="rotate(-18 210 114)"><rect x="177" y="101" width="68" height="27" rx="9" fill="#fff0b5" stroke="#29162e" stroke-width="5"/><path d="M205 114h14" stroke="#eb4354" stroke-width="13"/></g>',
  } as Partial<Record<MothPose, string>>)[pose] ?? ''
  const decoration = !season ? '' : {
    winter: '<path d="M276 248l20 68-32 6-14-67M174 217q64 33 132 0l6 28q-73 37-144 0Z" fill="#9db7d5" stroke="#29162e" stroke-width="7"/>',
    spring: '<path d="M321 23h40m-20-20v40" stroke="#fff0b5" stroke-width="19" transform="translate(-8 9)"/><circle cx="333" cy="32" r="10" fill="#eb4354"/>',
    autumn: '<path d="M328 42q-3-39 49-33-4 43-49 33Z" fill="#ff9f45" stroke="#29162e" stroke-width="6"/>',
  }[season]
  return `<svg class="m" width="${size}" height="${size}" viewBox="0 0 480 372" fill="none" stroke-linecap="round" stroke-linejoin="round" role="img" aria-label="Rosie the moth">${body}${extra}${decoration}</svg>`
}

/** The moth as an SVG string. The flat Mark moth has no poses; the others take any pose (and a seasonal touch). */
export function mothSvg(id: MothId, pose: MothPose, size: number, lightTheme = false, season: Season | null = null, reaction = false): string {
  if (id === 'rosie') return nightRosie(pose, size, season, reaction)
  if (id === 'mark') return markMoth(size, !lightTheme)
  return moth(P[id], { ...POSES[pose], size, season })
}

/** Is this background color light? (#rrggbb) */
export function isLight(hex: string | undefined): boolean {
  const m = /^#([0-9a-f]{6})$/i.exec(hex ?? '')
  if (!m) return false
  const n = parseInt(m[1], 16)
  return (0.299 * (n >> 16) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) / 255 > 0.6
}
