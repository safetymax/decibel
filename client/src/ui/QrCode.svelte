<script lang="ts">
  // QR code drawn locally as SVG (no image service sees the link). Dark on white: scanners need contrast.
  import qrcode from 'qrcode-generator'
  let { text, size = 180 }: { text: string; size?: number } = $props()
  let q = $derived.by(() => { const c = qrcode(0, 'M'); c.addData(text); c.make(); return c })
  let n = $derived(q.getModuleCount())
  let path = $derived.by(() => {
    let d = ''
    for (let r = 0; r < n; r++) for (let c = 0; c < n; c++) if (q.isDark(r, c)) d += `M${c + 4} ${r + 4}h1v1h-1z`
    return d
  })
</script>

<svg class="qr" width={size} height={size} viewBox={`0 0 ${n + 8} ${n + 8}`} role="img" aria-label="QR code of your friend link" shape-rendering="crispEdges">
  <rect width={n + 8} height={n + 8} fill="#fff" />
  <path d={path} fill="#111" />
</svg>

<style>
  .qr { display: block; border-radius: 8px; }
</style>
