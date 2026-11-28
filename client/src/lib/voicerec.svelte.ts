/** Recording a voice message: the mic (the device from Settings > Voice when the browser engine uses
 *  it, else the default mic) -> raw samples -> encodeVoice (lib/voicemsg.ts). Nothing leaves the
 *  device until the person presses Send. Debug: Settings > Voice > test tone records a 440 Hz tone. */
import { voice, usesNativeEngine } from './voice/voice.svelte'
import { encodeVoice, VOICE_MAX_MS, VOICE_MIN_MS } from './voicemsg'

export class VoiceRecorder {
  state = $state<'idle' | 'starting' | 'recording' | 'error'>('idle')
  ms = $state(0)
  /** recent levels (0..1), newest last, for the live bars */
  levels = $state<number[]>([])
  err = $state('')
  private ctx: AudioContext | null = null
  private stream: MediaStream | null = null
  private node: ScriptProcessorNode | null = null
  private osc: OscillatorNode | null = null
  private chunks: Float32Array[] = []
  private started = 0
  private timer = 0
  private onLimit: (() => void) | null = null

  /** onLimit: called when the 2 minute limit is reached (the caller sends what there is). */
  async start(onLimit?: () => void) {
    if (this.state === 'starting' || this.state === 'recording') return
    this.state = 'starting'; this.err = ''; this.chunks = []; this.ms = 0; this.levels = []; this.onLimit = onLimit ?? null
    try {
      this.ctx = new AudioContext()
      let src: AudioNode
      if (voice.settings.testTone) {
        this.osc = this.ctx.createOscillator(); this.osc.frequency.value = 440
        const g = this.ctx.createGain(); g.gain.value = 0.2
        this.osc.connect(g); this.osc.start(); src = g
      } else {
        const dev = !usesNativeEngine() && voice.settings.inputDevice ? { exact: voice.settings.inputDevice } : undefined
        const audio = { deviceId: dev, echoCancellation: true, noiseSuppression: voice.settings.noiseSuppression, autoGainControl: true, channelCount: 1 }
        try { this.stream = await navigator.mediaDevices.getUserMedia({ audio }) }
        catch (e: any) { if (dev && e?.name === 'OverconstrainedError') this.stream = await navigator.mediaDevices.getUserMedia({ audio: { ...audio, deviceId: undefined } }); else throw e }
        src = this.ctx.createMediaStreamSource(this.stream)
      }
      // ScriptProcessor is old but works in every engine we ship (WebView2, WebKitGTK, browsers)
      this.node = this.ctx.createScriptProcessor(4096, 1, 1)
      this.node.onaudioprocess = (ev) => {
        if (this.state !== 'recording') return
        const x = ev.inputBuffer.getChannelData(0)
        this.chunks.push(new Float32Array(x))
        let s = 0
        for (let i = 0; i < x.length; i += 4) s += x[i] * x[i]
        const rms = Math.sqrt(s / (x.length / 4))
        this.levels = [...this.levels.slice(-39), Math.min(1, Math.sqrt(rms * 4))]
      }
      const mute = this.ctx.createGain(); mute.gain.value = 0 // keeps the processor running without playing the mic back
      src.connect(this.node); this.node.connect(mute); mute.connect(this.ctx.destination)
      if (this.ctx.state === 'suspended') await this.ctx.resume()
      this.started = performance.now(); this.state = 'recording'
      this.timer = window.setInterval(() => {
        this.ms = performance.now() - this.started
        if (this.ms >= VOICE_MAX_MS) this.onLimit?.()
      }, 200)
    } catch (e: any) {
      this.cleanup()
      this.state = 'error'
      this.err = e?.name === 'NotAllowedError' ? 'Decibel may not use the microphone. Allow it in your system settings and try again.'
        : e?.name === 'NotFoundError' ? 'No microphone found.' : 'Could not start recording: ' + (e?.message ?? e)
    }
  }

  /** Stop and return the WAV, or null when it was too short (or nothing was recorded). */
  stop(): { wav: Uint8Array; ms: number } | null {
    const rate = this.ctx?.sampleRate ?? 48000, ms = performance.now() - this.started
    const n = this.chunks.reduce((a, c) => a + c.length, 0)
    const all = new Float32Array(n)
    let o = 0
    for (const c of this.chunks) { all.set(c, o); o += c.length }
    this.cleanup(); this.state = 'idle'
    if (ms < VOICE_MIN_MS || !n) return null
    const wav = encodeVoice(all, rate)
    return { wav, ms: Math.min(VOICE_MAX_MS, ((wav.length - 44) / 2 / 16000) * 1000) }
  }

  cancel() { this.cleanup(); this.state = 'idle'; this.err = '' }

  private cleanup() {
    clearInterval(this.timer)
    try { this.osc?.stop() } catch { /* already stopped */ }
    this.node?.disconnect()
    if (this.node) this.node.onaudioprocess = null
    this.stream?.getTracks().forEach((t) => t.stop())
    this.ctx?.close().catch(() => {})
    this.ctx = null; this.stream = null; this.node = null; this.osc = null; this.chunks = []
  }
}
