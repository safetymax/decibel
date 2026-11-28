// Desktop app self-test (debug): started with DECIBEL_SELFTEST=1, the app checks that its Content
// Security Policy lets through what it needs (IPC, WebAssembly, the worker, dbnet fetch/picture/frame,
// the YouTube relay frame) and nothing reports a refusal. It prints one JSON line and quits.
// Run: tools/e2e/desktop-selftest.sh
import { netBase } from '../net/desktop'
import { loadOlm } from '../dm/olm'
import { solvePowInWorker } from '../crypto/pow-runner'

export async function maybeSelfTest() {
  const T = (globalThis as any).__TAURI__
  if (!T?.core) return
  let on = false
  try { on = await T.core.invoke('selftest_enabled') } catch { return }
  if (!on) return
  const refused: string[] = []
  document.addEventListener('securitypolicyviolation', (e) => refused.push(`${e.effectiveDirective} ${e.blockedURI}`))
  const r: Record<string, unknown> = { ipc: true }
  try { await loadOlm(); r.wasm = true } catch (e) { r.wasm = String(e) }
  try { await solvePowInWorker(new Uint8Array(32), new Uint8Array(32), 4); r.worker = true } catch (e) { r.worker = String(e) }
  // public_get is wired (nothing listens on port 9: a connection error, not 'command not found/allowed')
  try { await T.core.invoke('public_get', { url: 'http://127.0.0.1:9/x' }); r.publicGet = true } catch (e) { r.publicGet = /not found|not allowed|denied/i.test(String(e)) ? String(e) : true }
  const base = netBase('127.0.0.1:9', '0'.repeat(64))
  try { await fetch(base + '/selftest'); r.fetch = 'answered' } catch (e) { r.fetch = 'network error (fine: nothing listens)' }
  const img = document.createElement('img'); img.src = base + '/f/' + '0'.repeat(64); document.body.append(img)
  const f = document.createElement('iframe'); f.src = base + '/apps/x/'; f.style.display = 'none'; document.body.append(f)
  try { const port = await T.core.invoke('yt_relay'); const y = document.createElement('iframe'); y.src = `http://127.0.0.1:${port}/yt.html`; y.style.display = 'none'; document.body.append(y) } catch { /* no relay */ }
  // Probe: a picture from outside must be refused, else the policy isn't active at all.
  const probe = document.createElement('img'); probe.src = 'https://csp-probe.invalid/x.png'; document.body.append(probe)
  await new Promise((ok) => setTimeout(ok, 2500))
  r.enforced = refused.some((x) => x.includes('csp-probe.invalid'))
  r.refused = refused.filter((x) => !x.includes('csp-probe.invalid'))
  // Admin window (H6), only when DECIBEL_SELFTEST_ADMIN names a server: sign-in POST body arrives,
  // the cookie stays in Rust, the overview loads through the proxy.
  const adm = await T.core.invoke('selftest_admin').catch(() => null) as string[] | null
  if (adm) {
    try {
      await T.core.invoke('open_admin_window', { hostPort: adm[0], fp: adm[1], fragment: adm[2], title: 'Selftest' })
      let log: string[] = []
      for (let i = 0; i < 40; i++) { await new Promise((ok) => setTimeout(ok, 500)); log = await T.core.invoke('admin_window_log', { fp: adm[1] }); if (log.some((l) => l.startsWith('GET /admin/api/overview 200'))) break }
      // The panel is the server's code: the app's commands must be refused inside its window.
      await T.core.invoke('admin_window_probe', { fp: adm[1] })
      for (let i = 0; i < 20 && !log.some((l) => l.includes('/admin/__ipc_')); i++) { await new Promise((ok) => setTimeout(ok, 300)); log = await T.core.invoke('admin_window_log', { fp: adm[1] }) }
      r.adminIpc = log.find((l) => l.includes('/admin/__ipc_'))?.split(' ')[1] ?? 'no probe answer'
      r.adminLog = log
      r.admin = log.some((l) => /^POST \/admin\/api\/login 200 [1-9]/.test(l)) && log.some((l) => l.startsWith('GET /admin/api/overview 200')) && log.includes('cookie true')
      // Not the main window's business: the main window's requests to dbadmin are refused.
      r.adminFromMain = await fetch((navigator.userAgent.includes('Windows') ? 'http://dbadmin.localhost' : 'dbadmin://localhost') + '/admin/api/me').then((x) => x.status, () => 'blocked')
    } catch (e) { r.admin = String(e) }
  }
  r.ok = (!adm || (r.admin === true && r.adminFromMain !== 200 && /__ipc_(denied|none)$/.test(String(r.adminIpc)))) && r.wasm === true && r.worker === true && r.publicGet === true && r.enforced && (r.refused as string[]).length === 0
  await T.core.invoke('selftest_report', { report: JSON.stringify(r) })
}
