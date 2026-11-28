// Serves client/dist under the desktop app's Content Security Policy (desktop/src-tauri/tauri.conf.json),
// so the normal e2e scripts can run against the app's rules in a plain browser. The app reaches servers
// through dbnet:, the browser build talks to the test server directly, so dbnet sources are swapped for
// the test server's origin (and ws: for it). Violations are reported to /csp-report and written to
// <out>/csp-violations.log (one JSON per line); tools/e2e/csp.sh fails when that file isn't empty.
// Usage: node tools/e2e/csp-serve.mjs <port> <server origin, e.g. http://127.0.0.1:7711> <outdir>
import http from 'node:http'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')
const [port = '5423', origin = 'http://127.0.0.1:7711', out = '/tmp'] = process.argv.slice(2)
const dist = path.join(root, 'client/dist')
const conf = JSON.parse(fs.readFileSync(path.join(root, 'desktop/src-tauri/tauri.conf.json'), 'utf8'))

/** The app's CSP as one header value, with dbnet sources pointed at the test server. */
export function testCsp(csp, origin) {
  const ws = origin.replace(/^http/, 'ws')
  return Object.entries(csp)
    .map(([k, v]) => {
      let s = v.replace(/dbnet: http:\/\/dbnet\.localhost/g, origin)
      if (k === 'connect-src') s += ' ' + ws
      return `${k} ${s}`
    })
    .concat('report-uri /csp-report')
    .join('; ')
}

const header = testCsp(conf.app.security.csp, origin)
const log = path.join(out, 'csp-violations.log')
fs.mkdirSync(out, { recursive: true })
fs.writeFileSync(log, '')
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.png': 'image/png', '.wasm': 'application/wasm', '.json': 'application/json', '.woff2': 'font/woff2', '.ogg': 'audio/ogg', '.webm': 'audio/webm', '.mp3': 'audio/mpeg', '.wav': 'audio/wav' }

http.createServer((req, res) => {
  const u = new URL(req.url, 'http://x')
  if (u.pathname === '/csp-report') {
    let body = ''
    req.on('data', (d) => { body += d })
    req.on('end', () => { fs.appendFileSync(log, body.replace(/\s+/g, ' ') + '\n'); res.writeHead(204).end() })
    return
  }
  let f = path.join(dist, path.normalize(decodeURIComponent(u.pathname)).replace(/^(\.\.[/\\])+/, ''))
  if (!f.startsWith(dist) || !fs.existsSync(f) || fs.statSync(f).isDirectory()) f = path.join(dist, 'index.html')
  res.writeHead(200, { 'Content-Type': types[path.extname(f)] ?? 'application/octet-stream', 'Content-Security-Policy': header, 'Cache-Control': 'no-store' })
  fs.createReadStream(f).pipe(res)
}).listen(Number(port), '127.0.0.1', () => console.log('csp-serve on', port, '\n' + header))
