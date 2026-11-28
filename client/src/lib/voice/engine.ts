/** A voice engine owns the WebRTC connection to one server's relay, the microphone and playback.
 *  Two implementations: the browser's WebRTC (local web client) and native libwebrtc in the desktop app. */
export interface EngineOptions {
  inputDevice: string
  outputDevice: string
  echoCancellation: boolean
  noiseSuppression: boolean
  autoGain: boolean
  /** Music mode: processing off, stereo, high bitrate. */
  musicMode: boolean
  bitrateKbps: number
  /** Debug: send a soft test tone instead of the microphone. */
  testTone: boolean
  /** Input volume (mic boost) after processing, 0.25..4 (1 = 100%). A soft limiter keeps peaks from clipping. */
  inputGain: number
}

export interface EngineStats {
  rttMs?: number
  lossPct?: number
  jitterMs?: number
  sendKbps?: number
  recvKbps?: number
  path?: string
}

export interface Device { id: string; label: string }
export type GateMode = 'open' | 'closed' | 'vad'

export interface VoiceEngine {
  readonly kind: 'browser' | 'native'
  /** Answer the server's offer (the first call also opens the microphone). */
  answer(offerSdp: string): Promise<string>
  /** Gate the outgoing audio: always open (push-to-talk held), closed (muted), or voice activity.
   *  Voice activity is decided inside the engine per frame, with a short look-ahead so word starts aren't cut. */
  setGate(mode: GateMode, thresholdDb: number): void
  /** The gate opened or closed (drives "you're transmitting"). */
  onGate(fn: (open: boolean) => void): void
  setDeafened(on: boolean): void
  /** Per-person playback gain, 0..2. */
  setVolume(token: string, gain: number): void
  /** Apply changed options (devices, processing, bitrate) while connected. */
  update(o: EngineOptions): Promise<void>
  /** Mic level in dBFS (-100..0), about 20 times a second, also while not transmitting. */
  onLevel(fn: (db: number) => void): void
  /** Called when the connection to the relay fails for good. */
  onFailed(fn: (why: string) => void): void
  /** Something the user should know, the call goes on (e.g. the headset was unplugged). Optional. */
  onNotice?(fn: (text: string) => void): void
  stats(): Promise<EngineStats>
  /** Voice clips (desktop app, native engine): keep the last `secs` of the people in `allow` (null = stop). */
  clipKeep?(secs: number | null): Promise<void>
  clipAllow?(tokens: string[]): void
  /** Saves the kept clip as a WAV file in Downloads; returns the path. */
  clipSave?(name: string): Promise<string>
  close(): void
}

export const DEFAULT_ENGINE: EngineOptions = {
  inputDevice: '', outputDevice: '', echoCancellation: true, noiseSuppression: true, autoGain: true,
  musicMode: false, bitrateKbps: 64, testTone: false, inputGain: 1,
}

/** Bitrate to use: the user's choice (music mode asks for the most), capped by the channel. */
export function effectiveBitrate(o: Pick<EngineOptions, 'bitrateKbps' | 'musicMode'>, channelMax: number) {
  const want = o.musicMode ? 510 : o.bitrateKbps
  return Math.max(8, Math.min(want, channelMax > 0 ? channelMax : 510))
}

/** Input volume as used by both engines: unset or invalid = 100%, otherwise 25%..400%. */
export function clampInputGain(g: unknown): number {
  return typeof g === 'number' && g > 0 && Number.isFinite(g) ? Math.min(4, Math.max(0.25, g)) : 1
}
