import { api } from '@sdk/client/usr'

export type RealtimeEvent = { type: string; data: unknown }
export type RealtimeStatus = 'disconnected' | 'connecting' | 'connected'

type Listener = (event: RealtimeEvent) => void

const KICK_CLOSE_CODE = 4001
const MIN_BACKOFF = 1000
const MAX_BACKOFF = 30_000

function apiBase(): string {
  const raw = (useRuntimeConfig().public.apiBase || '').trim().replace(/\/+$/, '')
  if (!raw || raw === 'same-origin') return window.location.origin
  return raw
}

function wsURL(): string {
  const base = apiBase()
  if (/^wss?:\/\//i.test(base)) return base
  if (/^https:\/\//i.test(base)) return `wss://${base.slice(8)}`
  if (/^http:\/\//i.test(base)) return `ws://${base.slice(7)}`
  if (base.startsWith('//')) return `${window.location.protocol === 'https:' ? 'wss:' : 'ws:'}${base}`
  return base
}

function statusOf(err: unknown): number | undefined {
  if (err && typeof err === 'object' && 'status' in err) {
    const status = err.status
    return typeof status === 'number' ? status : undefined
  }
  return undefined
}

export class RealtimeClient {
  status: RealtimeStatus = 'disconnected'
  private ws: WebSocket | null = null
  private listeners = new Set<Listener>()
  private stopped = true
  private retry = 0
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null
  private onStatus: (status: RealtimeStatus) => void
  private wakeupsBound = false
  private visibilityListener = () => {
    if (document.visibilityState !== 'visible' || this.stopped) return
    this.emit({ type: 'resync', data: {} })
    if (this.status !== 'connected' && this.status !== 'connecting') {
      this.retry = 0
      void this.connect()
    }
  }

  private focusListener = () => {
    if (this.stopped) return
    if (this.status !== 'connected') {
      this.retry = 0
      void this.connect()
    }
  }

  constructor(onStatus: (status: RealtimeStatus) => void) {
    this.onStatus = onStatus
  }

  on(listener: Listener): () => void {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  private setStatus(status: RealtimeStatus) {
    this.status = status
    this.onStatus(status)
  }

  private emit(event: RealtimeEvent) {
    for (const listener of this.listeners) listener(event)
  }

  start() {
    this.stopped = false
    this.bindWakeups()
    void this.connect()
  }

  stop() {
    this.stopped = true
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
    this.ws?.close(1000, 'client closing')
    this.ws = null
    this.unbindWakeups()
    this.setStatus('disconnected')
  }

  private bindWakeups() {
    if (this.wakeupsBound) return
    this.wakeupsBound = true
    document.addEventListener('visibilitychange', this.visibilityListener)
    window.addEventListener('focus', this.focusListener)
  }

  private unbindWakeups() {
    if (!this.wakeupsBound) return
    this.wakeupsBound = false
    document.removeEventListener('visibilitychange', this.visibilityListener)
    window.removeEventListener('focus', this.focusListener)
  }

  private async connect() {
    if (this.stopped || this.status === 'connecting' || this.status === 'connected') return
    this.setStatus('connecting')
    let ticket: string
    try {
      const out = await api.realtime.createRealtimeTicket({ meta: { silent: true } })
      ticket = out.ticket
    } catch (err) {
      // A banned account gets 403 err.user.banned: never reconnect, sign out.
      if (statusOf(err) === 403) {
        this.stopped = true
        this.setStatus('disconnected')
        this.emit({ type: 'auth.revoked', data: {} })
        return
      }
      this.scheduleReconnect()
      return
    }
    if (this.stopped) return
    const url = `${wsURL()}/usr/api/v1/ws?ticket=${encodeURIComponent(ticket)}`
    let socket: WebSocket
    try {
      socket = new WebSocket(url)
    } catch {
      this.scheduleReconnect()
      return
    }
    this.ws = socket
    socket.addEventListener('open', () => {
      if (this.stopped || this.ws !== socket) {
        socket.close()
        return
      }
      this.retry = 0
      this.setStatus('connected')
      this.emit({ type: 'resync', data: {} })
    })
    socket.addEventListener('message', (event) => {
      if (typeof event.data !== 'string') return
      try {
        const envelope = JSON.parse(event.data) as { type?: unknown; data?: unknown }
        if (typeof envelope.type !== 'string') return
        this.emit({ type: envelope.type, data: envelope.data })
      } catch {
        // Malformed frame: ignore.
      }
    })
    socket.addEventListener('close', (event) => {
      if (this.ws === socket) this.ws = null
      if (event.code === KICK_CLOSE_CODE) {
        // Banned or forcibly disconnected: do not reconnect.
        this.stopped = true
        this.setStatus('disconnected')
        this.emit({ type: 'auth.revoked', data: {} })
        return
      }
      if (this.stopped) {
        this.setStatus('disconnected')
        return
      }
      this.scheduleReconnect()
    })
    socket.addEventListener('error', () => {
      // The close event follows and drives the reconnect policy.
    })
  }

  private scheduleReconnect() {
    if (this.stopped) return
    this.setStatus('disconnected')
    if (this.reconnectTimer) return
    const delay = Math.min(MAX_BACKOFF, MIN_BACKOFF * 2 ** this.retry)
    this.retry += 1
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null
      void this.connect()
    }, delay)
  }

  send(payload: unknown) {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return
    this.ws.send(JSON.stringify(payload))
  }
}
