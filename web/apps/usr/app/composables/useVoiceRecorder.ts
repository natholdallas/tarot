import { invoke } from '@tauri-apps/api/core'
import { ref } from 'vue'

export type RecordedVoice = {
  blob: Blob
  durationMs: number
}

const SAMPLE_RATE = 16000
const MIN_DURATION_MS = 300
const MAX_DURATION_MS = 60000

function isTauri(): boolean {
  return typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window
}

// parseWavDuration reads the data chunk size from a PCM16 mono 16 kHz WAV.
export function wavDurationMs(buffer: ArrayBuffer): number {
  const view = new DataView(buffer)
  if (view.byteLength < 44) return 0
  let offset = 12
  while (offset + 8 <= view.byteLength) {
    const id = String.fromCharCode(
      view.getUint8(offset),
      view.getUint8(offset + 1),
      view.getUint8(offset + 2),
      view.getUint8(offset + 3),
    )
    const size = view.getUint32(offset + 4, true)
    if (id === 'fmt ') {
      const sampleRate = view.getUint32(offset + 12, true)
      const channels = view.getUint16(offset + 10, true)
      const bits = view.getUint16(offset + 22, true)
      if (!sampleRate || !channels || !bits) return 0
      const dataOffset = offset + 8 + size + (size % 2)
      if (dataOffset + 8 <= view.byteLength) {
        const dataSize = view.getUint32(dataOffset + 4, true)
        return Math.round((dataSize / (sampleRate * channels * (bits / 8))) * 1000)
      }
      return 0
    }
    offset += 8 + size + (size % 2)
  }
  return 0
}

function encodeWAV(samples: Float32Array, sampleRate: number): ArrayBuffer {
  const buffer = new ArrayBuffer(44 + samples.length * 2)
  const view = new DataView(buffer)
  const writeString = (offset: number, text: string) => {
    for (let i = 0; i < text.length; i++) view.setUint8(offset + i, text.charCodeAt(i))
  }
  writeString(0, 'RIFF')
  view.setUint32(4, 36 + samples.length * 2, true)
  writeString(8, 'WAVE')
  writeString(12, 'fmt ')
  view.setUint32(16, 16, true)
  view.setUint16(20, 1, true)
  view.setUint16(22, 1, true)
  view.setUint32(24, sampleRate, true)
  view.setUint32(28, sampleRate * 2, true)
  view.setUint16(32, 2, true)
  view.setUint16(34, 16, true)
  writeString(36, 'data')
  view.setUint32(40, samples.length * 2, true)
  let offset = 44
  for (const sample of samples) {
    const clamped = Math.max(-1, Math.min(1, sample))
    view.setInt16(offset, clamped < 0 ? clamped * 0x8000 : clamped * 0x7fff, true)
    offset += 2
  }
  return buffer
}

function resampleTo16k(input: Float32Array, inputRate: number): Float32Array {
  if (inputRate === SAMPLE_RATE) return input
  const ratio = inputRate / SAMPLE_RATE
  const outputLength = Math.max(1, Math.floor(input.length / ratio))
  const output = new Float32Array(outputLength)
  for (let i = 0; i < outputLength; i++) {
    const position = i * ratio
    const index = Math.floor(position)
    const fraction = position - index
    const a = input[index] ?? 0
    const b = input[index + 1] ?? a
    output[i] = a + (b - a) * fraction
  }
  return output
}

const WORKLET_SOURCE = `
class PcmCaptureProcessor extends AudioWorkletProcessor {
  process(inputs) {
    const channels = inputs[0]
    if (!channels || !channels.length) return true
    const length = channels[0].length
    const mixed = new Float32Array(length)
    for (let c = 0; c < channels.length; c++) {
      const data = channels[c]
      for (let i = 0; i < length; i++) mixed[i] += data[i] / channels.length
    }
    this.port.postMessage(mixed, [mixed.buffer])
    return true
  }
}
registerProcessor('pcm-capture-processor', PcmCaptureProcessor)
`

export function useVoiceRecorder() {
  const recording = ref(false)
  const starting = ref(false)

  let mediaStream: MediaStream | null = null
  let audioContext: AudioContext | null = null
  let source: MediaStreamAudioSourceNode | null = null
  let worklet: AudioWorkletNode | null = null
  let workletUrl = ''
  let chunks: Float32Array[] = []
  let capturedRate = 48000
  let startedAt = 0
  let usingNative = false

  async function start() {
    if (recording.value || starting.value) return
    starting.value = true
    try {
      // Prefer the native recorder (reliable WAV capture on desktop); fall
      // back to Web Audio when the shell has no audio command or denies it.
      if (isTauri()) {
        try {
          await invoke('voice_recorder_start')
          usingNative = true
          startedAt = Date.now()
          recording.value = true
          return
        } catch {
          usingNative = false
        }
      }
      if (!navigator.mediaDevices?.getUserMedia) {
        throw new Error('microphone unavailable')
      }
      mediaStream = await navigator.mediaDevices.getUserMedia({ audio: true })
      audioContext = new AudioContext()
      capturedRate = audioContext.sampleRate
      workletUrl = URL.createObjectURL(new Blob([WORKLET_SOURCE], { type: 'application/javascript' }))
      await audioContext.audioWorklet.addModule(workletUrl)
      source = audioContext.createMediaStreamSource(mediaStream)
      worklet = new AudioWorkletNode(audioContext, 'pcm-capture-processor')
      chunks = []
      worklet.port.onmessage = (event) => {
        if (recording.value && event.data instanceof Float32Array) chunks.push(event.data)
      }
      source.connect(worklet)
      // Connect to the destination through a zero gain node so the worklet is
      // pulled by the audio graph without echoing the microphone.
      const sink = audioContext.createGain()
      sink.gain.value = 0
      worklet.connect(sink)
      sink.connect(audioContext.destination)
      startedAt = Date.now()
      recording.value = true
    } catch (err) {
      cleanupBrowser()
      throw err
    } finally {
      starting.value = false
    }
  }

  function cleanupBrowser() {
    worklet?.port.postMessage(null)
    worklet?.disconnect()
    source?.disconnect()
    worklet = null
    source = null
    for (const track of mediaStream?.getTracks() ?? []) track.stop()
    mediaStream = null
    if (audioContext) void audioContext.close()
    audioContext = null
    if (workletUrl) URL.revokeObjectURL(workletUrl)
    workletUrl = ''
  }

  async function stop(): Promise<RecordedVoice> {
    if (!recording.value) throw new Error('not recording')
    const elapsed = Date.now() - startedAt
    recording.value = false
    if (usingNative) {
      usingNative = false
      const raw = await invoke<number[] | Uint8Array>('voice_recorder_stop')
      const bytes = raw instanceof Uint8Array ? raw : new Uint8Array(raw)
      const buffer = bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer
      const durationMs = wavDurationMs(buffer) || elapsed
      if (durationMs < MIN_DURATION_MS) throw new Error('recording too short')
      if (durationMs > MAX_DURATION_MS) throw new Error('recording too long')
      return { blob: new Blob([buffer], { type: 'audio/wav' }), durationMs }
    }
    cleanupBrowser()
    const total = chunks.reduce((sum, chunk) => sum + chunk.length, 0)
    const merged = new Float32Array(total)
    let offset = 0
    for (const chunk of chunks) {
      merged.set(chunk, offset)
      offset += chunk.length
    }
    chunks = []
    const resampled = resampleTo16k(merged, capturedRate)
    const durationMs = Math.round((resampled.length / SAMPLE_RATE) * 1000)
    if (durationMs < MIN_DURATION_MS) throw new Error('recording too short')
    if (durationMs > MAX_DURATION_MS) {
      return {
        blob: new Blob([encodeWAV(resampled.slice(0, SAMPLE_RATE * 60), SAMPLE_RATE)], { type: 'audio/wav' }),
        durationMs: MAX_DURATION_MS,
      }
    }
    const wav = encodeWAV(resampled, SAMPLE_RATE)
    return { blob: new Blob([wav], { type: 'audio/wav' }), durationMs }
  }

  async function cancel() {
    if (!recording.value && !starting.value) return
    recording.value = false
    chunks = []
    if (usingNative) {
      usingNative = false
      try {
        await invoke('voice_recorder_cancel')
      } catch {
        // Nothing to release.
      }
      return
    }
    cleanupBrowser()
  }

  return { recording, starting, start, stop, cancel }
}

export { MAX_DURATION_MS, MIN_DURATION_MS }
