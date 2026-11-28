import { clampInputGain, type EngineOptions, type EngineStats, type GateMode, type VoiceEngine } from './engine'

/** Voice through the browser's own WebRTC (local web client). Best effort: the desktop app is the main target. */
export class BrowserEngine implements VoiceEngine {
  readonly kind = 'browser' as const
  private pc: RTCPeerConnection | null = null
  private ctx: AudioContext | null = null
  /** After a mid-call mic change: the context carrying the new mic graph (playback stays on ctx). */
  private micCtx: AudioContext | null = null
  /** Input volume stage (mic boost); its gain is changed live by update(). */
  private boost: (AudioNode & { setGain(g: number): void }) | null = null
  private master: GainNode | null = null
  private mic: MediaStream | null = null
  private sendTrack: MediaStreamTrack | null = null
  private tone: OscillatorNode | null = null
  private peers = new Map<string, { gain: GainNode; el: HTMLAudioElement; src: MediaStreamAudioSourceNode }>()
  private volumes = new Map<string, number>()
  private levelFns: ((db: number) => void)[] = []
  private failFns: ((why: string) => void)[] = []
  private gateFns: ((open: boolean) => void)[] = []
  private gateGain: GainNode | null = null
  private gateMode: GateMode = 'closed'
  private threshold = -50
  private lastSpeech = 0
  private gateOpen = false
  private meter: ReturnType<typeof setInterval> | null = null
  private deaf = false
  private last = { at: 0, sent: 0, recv: 0 }

  constructor(private o: EngineOptions) {}

  onLevel(fn: (db: number) => void) { this.levelFns.push(fn) }
  onFailed(fn: (why: string) => void) { this.failFns.push(fn) }
  onGate(fn: (open: boolean) => void) { this.gateFns.push(fn) }

  private async openMic() {
    this.ctx = new AudioContext({ latencyHint: 'interactive' })
    this.master = this.ctx.createGain()
    this.master.connect(this.ctx.destination)
    await this.setSink()
    if (this.o.testTone) {
      const osc = this.ctx.createOscillator()
      osc.frequency.value = 440
      const g = this.ctx.createGain()
      g.gain.value = 0.08
      const dst = this.ctx.createMediaStreamDestination()
      osc.connect(g).connect(dst)
      osc.start()
      this.tone = osc
      this.mic = dst.stream
    } else {
      const music = this.o.musicMode
      this.mic = await navigator.mediaDevices.getUserMedia({
        audio: {
          deviceId: this.o.inputDevice ? { exact: this.o.inputDevice } : undefined,
          echoCancellation: !music && this.o.echoCancellation,
          noiseSuppression: !music && this.o.noiseSuppression,
          autoGainControl: !music && this.o.autoGain,
          channelCount: music ? 2 : 1,
        },
      })
    }
    // Mic -> meter (now) and mic -> 60 ms delay -> gate -> what we send. The gate decides on the
    // undelayed level, so it opens before the delayed word start arrives (no cut-off first syllable).
    const src = micBoost(this.ctx, this.ctx.createMediaStreamSource(this.mic), this.o.inputGain)
    this.boost = src
    const an = this.ctx.createAnalyser()
    an.fftSize = 512
    src.connect(an)
    const delay = this.ctx.createDelay(0.2)
    delay.delayTime.value = 0.06
    this.gateGain = this.ctx.createGain()
    this.gateGain.gain.value = 0
    const dst = this.ctx.createMediaStreamDestination()
    src.connect(delay).connect(this.gateGain).connect(dst)
    this.sendTrack = dst.stream.getAudioTracks()[0]
    this.applyGate(true)
    const buf = new Float32Array(an.fftSize)
    let tick = 0
    this.meter = setInterval(() => {
      an.getFloatTimeDomainData(buf)
      let sum = 0
      for (const v of buf) sum += v * v
      const db = Math.max(-100, 20 * Math.log10(Math.sqrt(sum / buf.length) || 1e-5))
      if (this.gateMode === 'vad') {
        if (db >= this.threshold) this.lastSpeech = performance.now()
        this.applyGate()
      }
      if (++tick % 2 === 0) this.levelFns.forEach((f) => f(db))
    }, 20)
  }

  private async setSink() {
    const id = this.o.outputDevice
    const c = this.ctx as any
    if (id && c?.setSinkId) await c.setSinkId(id).catch(() => {})
  }

  async answer(offerSdp: string): Promise<string> {
    if (!this.pc) {
      await this.openMic()
      const pc = new RTCPeerConnection({ bundlePolicy: 'max-bundle' })
      this.pc = pc
      pc.ontrack = (e) => this.addPeer(e.streams[0]?.id ?? e.track.id, e.track, e.transceiver?.mid ?? e.track.id)
      pc.onconnectionstatechange = () => {
        if (pc.connectionState === 'failed') this.failFns.forEach((f) => f('The voice connection failed. The server may not be reachable over UDP.'))
      }
      await pc.setRemoteDescription({ type: 'offer', sdp: offerSdp })
      pc.addTrack(this.sendTrack!, new MediaStream([this.sendTrack!]))
    } else {
      await this.pc.setRemoteDescription({ type: 'offer', sdp: offerSdp })
    }
    const ans = await this.pc.createAnswer()
    await this.pc.setLocalDescription(ans)
    await this.applyBitrate()
    await gathered(this.pc)
    return this.pc.localDescription!.sdp
  }

  /** Which person each receiving transceiver (mid) carries: the SFU reuses transceivers, so one
   *  that carried someone who left may now carry someone else (same track id!). */
  private byMid = new Map<string, string>()

  private dropPeer(token: string) {
    const p = this.peers.get(token)
    if (!p) return
    p.gain.disconnect(); p.el.srcObject = null
    this.peers.delete(token)
  }

  private addPeer(token: string, track: MediaStreamTrack, mid: string) {
    if (!this.ctx || !this.master) return
    const prev = this.byMid.get(mid)
    if (prev && prev !== token) this.dropPeer(prev)
    this.byMid.set(mid, token)
    this.dropPeer(token)
    const stream = new MediaStream([track])
    // Chrome only feeds remote WebRTC audio into Web Audio when an element also plays it (muted).
    const el = new Audio()
    el.muted = true
    el.srcObject = stream
    el.play().catch(() => {})
    const src = this.ctx.createMediaStreamSource(stream)
    const gain = this.ctx.createGain()
    gain.gain.value = this.volumes.get(token) ?? 1
    src.connect(gain).connect(this.master)
    this.peers.set(token, { gain, el, src })
    track.onended = () => {
      const p = this.peers.get(token)
      if (p?.src === src) this.dropPeer(token)
    }
  }

  private async applyBitrate() {
    const s = this.pc?.getSenders().find((x) => x.track?.kind === 'audio')
    if (!s) return
    const p = s.getParameters()
    if (!p.encodings?.length) p.encodings = [{}]
    p.encodings[0].maxBitrate = (this.o.musicMode ? 510 : this.o.bitrateKbps) * 1000
    await s.setParameters(p).catch(() => {})
  }

  setGate(mode: GateMode, thresholdDb: number) {
    this.gateMode = mode
    this.threshold = thresholdDb
    this.applyGate()
  }

  private applyGate(force = false) {
    const open = this.gateMode === 'open' || (this.gateMode === 'vad' && performance.now() - this.lastSpeech < 400)
    if (open === this.gateOpen && !force) return
    this.gateOpen = open
    if (this.gateGain) this.gateGain.gain.setTargetAtTime(open ? 1 : 0, this.gateGain.context.currentTime, 0.008)
    this.gateFns.forEach((f) => f(open))
  }

  setDeafened(on: boolean) {
    this.deaf = on
    if (this.master) this.master.gain.value = on ? 0 : 1
  }

  setVolume(token: string, gain: number) {
    this.volumes.set(token, gain)
    const p = this.peers.get(token)
    if (p) p.gain.gain.value = gain
  }

  async update(o: EngineOptions) {
    const reopen = o.inputDevice !== this.o.inputDevice || o.musicMode !== this.o.musicMode || o.testTone !== this.o.testTone ||
      o.echoCancellation !== this.o.echoCancellation || o.noiseSuppression !== this.o.noiseSuppression || o.autoGain !== this.o.autoGain
    const sink = o.outputDevice !== this.o.outputDevice
    this.o = o
    this.boost?.setGain(o.inputGain)
    if (sink) await this.setSink()
    if (reopen && this.pc && this.ctx) {
      this.mic?.getTracks().forEach((t) => t.stop())
      this.sendTrack?.stop()
      this.tone?.stop()
      if (this.meter) clearInterval(this.meter)
      const old = { ctx: this.ctx, master: this.master }
      await this.openMic()
      // Keep playback on the old context (peers are connected to it). The new context now carries
      // the mic graph and must stay open (closing it silenced the send track); close the previous
      // mic-only context, if any.
      if (this.micCtx && this.micCtx !== old.ctx) this.micCtx.close().catch(() => {})
      this.micCtx = this.ctx
      this.ctx = old.ctx
      this.master = old.master
      const s = this.pc.getSenders().find((x) => x.track?.kind === 'audio' || !x.track)
      await s?.replaceTrack(this.sendTrack)
    }
    await this.applyBitrate()
  }

  async stats(): Promise<EngineStats> {
    if (!this.pc) return {}
    const r = await this.pc.getStats()
    const out: EngineStats = {}
    let sent = 0, recv = 0, lost = 0, got = 0, jitter = 0
    r.forEach((s: any) => {
      if (s.type === 'candidate-pair' && s.nominated && s.state === 'succeeded') {
        if (s.currentRoundTripTime !== undefined) out.rttMs = Math.round(s.currentRoundTripTime * 1000)
        const local = r.get(s.localCandidateId) as any, remote = r.get(s.remoteCandidateId) as any
        if (local && remote) out.path = `${local.candidateType} ${local.address ?? ''} -> ${remote.address}:${remote.port}`
      }
      if (s.type === 'outbound-rtp' && s.kind === 'audio') sent += s.bytesSent ?? 0
      if (s.type === 'inbound-rtp' && s.kind === 'audio') {
        recv += s.bytesReceived ?? 0
        lost += Math.max(0, s.packetsLost ?? 0)
        got += s.packetsReceived ?? 0
        jitter = Math.max(jitter, (s.jitter ?? 0) * 1000)
      }
    })
    const now = performance.now()
    if (this.last.at) {
      const dt = (now - this.last.at) / 1000
      out.sendKbps = Math.round(((sent - this.last.sent) * 8) / 1000 / dt)
      out.recvKbps = Math.round(((recv - this.last.recv) * 8) / 1000 / dt)
    }
    this.last = { at: now, sent, recv }
    if (got + lost > 0) out.lossPct = Math.round((lost / (got + lost)) * 1000) / 10
    out.jitterMs = Math.round(jitter)
    return out
  }

  close() {
    if (this.meter) clearInterval(this.meter)
    this.mic?.getTracks().forEach((t) => t.stop())
    this.sendTrack?.stop()
    this.tone?.stop()
    for (const p of this.peers.values()) p.el.srcObject = null
    this.peers.clear()
    this.pc?.close()
    this.ctx?.close().catch(() => {})
    this.micCtx?.close().catch(() => {})
    this.micCtx = null
    this.pc = null
  }
}

export function gathered(pc: RTCPeerConnection) {
  if (pc.iceGatheringState === 'complete') return Promise.resolve()
  return new Promise<void>((res) => {
    const t = setTimeout(res, 2000)
    pc.addEventListener('icegatheringstatechange', () => {
      if (pc.iceGatheringState === 'complete') { clearTimeout(t); res() }
    })
  })
}

export async function browserDevices() {
  const ds = await navigator.mediaDevices?.enumerateDevices().catch(() => []) ?? []
  const pick = (k: MediaDeviceKind) => ds.filter((d) => d.kind === k && d.deviceId !== 'default' && d.deviceId !== 'communications')
    .map((d, i) => ({ id: d.deviceId, label: d.label || `${k === 'audioinput' ? 'Microphone' : 'Speaker'} ${i + 1}` }))
  return { inputs: pick('audioinput'), outputs: pick('audiooutput') }
}

/** Soft knee, same as the native engine: unchanged up to 90% of full scale, peaks above are squeezed. */
export function softKnee(x: number): number {
  const a = Math.abs(x)
  const y = a <= 0.9 ? a : 0.9 + 0.1 * Math.tanh((a - 0.9) / 0.1)
  return Math.sign(x) * y
}

/** Input volume (mic boost) for the browser engine and the mic test: gain, then a soft knee so a
 *  boosted voice is squeezed instead of clipping. Returns the output node with a live setGain(). */
export function micBoost(ctx: BaseAudioContext, src: AudioNode, gain: number): AudioNode & { setGain(g: number): void } {
  const g = ctx.createGain()
  const knee = ctx.createWaveShaper()
  // A shaper only reads -1..1, so the gain stage also divides by 4 and the curve covers -4..4 (400%).
  const n = 8193
  const curve = new Float32Array(n)
  for (let i = 0; i < n; i++) curve[i] = softKnee(((i / (n - 1)) * 2 - 1) * 4)
  knee.curve = curve
  knee.oversample = '2x'
  src.connect(g).connect(knee)
  const out = knee as unknown as AudioNode & { setGain(g: number): void }
  out.setGain = (v: number) => { g.gain.value = clampInputGain(v) / 4 }
  out.setGain(gain)
  return out
}
