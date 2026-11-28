// Writes the moth as SVG files (one per design and pose) from client/src/lib/mascot.ts, for places that
// can't run the app code: site/public/moth/ (release notes on GitHub link there), apps/devnews/moth/ and the admin panel.
// Run: node --experimental-strip-types tools/moth/gen.mjs
import { mkdirSync, writeFileSync } from 'node:fs'
const { mothSvg } = await import('../../client/src/lib/mascot.ts')
const poses = ['hello', 'listening', 'voice', 'caughtup', 'asleep', 'curious', 'perched', 'lost', 'hurt']
for (const dir of ['site/public/moth', 'apps/devnews/moth', 'server/internal/admin/ui/moth']) {
  mkdirSync(dir, { recursive: true })
  for (const pose of poses) {
    const svg = mothSvg('rosie', pose, 160).replace('<svg ', '<svg xmlns="http://www.w3.org/2000/svg" ')
    writeFileSync(`${dir}/${pose}.svg`, svg)
  }
}
console.log(`wrote ${poses.length} poses`)
