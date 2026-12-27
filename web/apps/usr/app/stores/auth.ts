import type { RefreshResult } from '@sdk/client'
import { api } from '@sdk/client/usr'
import type { Auth as AuthType } from '@sdk/client/usr'
import { chatCache } from '~/lib/chatCache'
import { mediaCache } from '~/lib/mediaCache'

// One in-flight refresh shared by every caller: a page load, a poller and a
// user action must not each rotate the same cookie.
let refreshing: Promise<RefreshResult> | null = null

// Bumped on every clear so a response that arrives after the session changed
// (account switch, sign-out) is discarded instead of resurrecting old state.
let epoch = 0

const OFFLINE_KEY = 'usr:offline-id'
const OFFLINE_MIN_DELAY = 5000
const OFFLINE_MAX_DELAY = 60_000

function rememberOffline(id: number): void {
  if (!import.meta.client || id <= 0) return
  try {
    localStorage.setItem(OFFLINE_KEY, String(id))
  } catch {
    // Storage may be unavailable in private browsing; offline mode simply stays off.
  }
}

function readOfflineId(): number {
  if (!import.meta.client) return 0
  try {
    const value = Number(localStorage.getItem(OFFLINE_KEY) ?? '0')
    return Number.isFinite(value) && value > 0 ? value : 0
  } catch {
    return 0
  }
}

function forgetOffline(): void {
  if (!import.meta.client) return
  try {
    localStorage.removeItem(OFFLINE_KEY)
  } catch {
    // Nothing to clean up when storage is blocked.
  }
}

function resetSessionStores() {
  useUserStore().$reset()
  useStickerStore().$reset()
  useChatStore().$reset()
  useContactStore().$reset()
  useRealtimeStore().$reset()
}

// The router target must be a local path, never an absolute or protocol-relative
// URL that would bounce the user to another origin after sign-in.
function safeRedirect(raw: unknown): string | null {
  if (typeof raw !== 'string') return null
  if (!raw.startsWith('/') || raw.startsWith('//') || raw.includes('\\')) return null
  return raw
}

export const useAuthStore = defineStore('auth', () => {
  // The access token lives in memory only. The refresh token is an HttpOnly
  // cookie the browser attaches to /auth/*, so nothing usable is readable from
  // localStorage by an injected script.
  const id = ref(0)
  const accessToken = ref('')
  const offline = ref(false)
  let restored = false

  // Builds before the cookie migration kept the whole pair in localStorage.
  // Drop it once so a stale refresh token cannot be replayed from disk.
  if (import.meta.client) localStorage.removeItem('auth')

  let offlineTimer: ReturnType<typeof setTimeout> | null = null
  let offlineRetry = 0
  let offlineBound = false

  function clearOfflineTimer() {
    if (offlineTimer) {
      clearTimeout(offlineTimer)
      offlineTimer = null
    }
  }

  function scheduleOfflineRetry() {
    if (!import.meta.client || !offline.value || offlineTimer) return
    const delay = Math.min(OFFLINE_MAX_DELAY, OFFLINE_MIN_DELAY * 2 ** offlineRetry)
    offlineRetry += 1
    offlineTimer = setTimeout(() => {
      offlineTimer = null
      void $tryRefresh()
    }, delay)
  }

  function onOfflineTrigger() {
    void $tryRefresh()
  }

  function onOfflineVisible() {
    if (document.visibilityState === 'visible') void $tryRefresh()
  }

  function startOfflineWatch() {
    if (!import.meta.client || offlineBound) return
    offlineBound = true
    window.addEventListener('online', onOfflineTrigger)
    document.addEventListener('visibilitychange', onOfflineVisible)
    offlineRetry = 0
    scheduleOfflineRetry()
  }

  function stopOfflineWatch() {
    clearOfflineTimer()
    offlineRetry = 0
    if (!offlineBound) return
    offlineBound = false
    window.removeEventListener('online', onOfflineTrigger)
    document.removeEventListener('visibilitychange', onOfflineVisible)
  }

  function $clear() {
    epoch++
    id.value = 0
    accessToken.value = ''
    offline.value = false
    restored = false
    stopOfflineWatch()
    forgetOffline()
    resetSessionStores()
  }

  function $signIn({ data }: { data: AuthType }) {
    resetSessionStores()
    id.value = data.id
    accessToken.value = data.accessToken
    offline.value = false
    restored = true
    stopOfflineWatch()
    rememberOffline(data.id)
    if (import.meta.client) {
      const stored = sessionStorage.getItem('auth:redirect')
      sessionStorage.removeItem('auth:redirect')
      sessionStorage.removeItem('usr:logoutPending')
      const raw = stored ?? useRouter().currentRoute.value.query.redirect
      const target = safeRedirect(raw)
      navigateTo(target ? target : { name: 'index' }, { replace: true })
    } else {
      navigateTo({ name: 'index' }, { replace: true })
    }
  }

  async function $refresh(): Promise<RefreshResult> {
    if (refreshing) return refreshing
    const startEpoch = epoch
    const p = (async (): Promise<RefreshResult> => {
      try {
        const data = await api.auth.refresh({ meta: { isRefresh: true, silent: true } })
        if (epoch !== startEpoch) return 'transient'
        id.value = data.id
        accessToken.value = data.accessToken
        offline.value = false
        rememberOffline(data.id)
        return 'ok'
      } catch (err) {
        if (epoch !== startEpoch) return 'transient'
        // Only a definitive rejection means the session is gone. A network or
        // 5xx failure must not sign the user out during a transient outage.
        const status =
          err instanceof Error && 'status' in err && typeof err.status === 'number' ? err.status : undefined
        if (status === 400 || status === 401) {
          $clear()
          return 'expired'
        }
        return 'transient'
      }
    })()
    refreshing = p
    try {
      return await p
    } finally {
      if (refreshing === p) refreshing = null
    }
  }

  // Retries the refresh while offline until the session is restored; a
  // definitive expiry navigates back to the sign-in screen.
  async function $tryRefresh(): Promise<RefreshResult> {
    if (!import.meta.client) return 'transient'
    if (!offline.value) return $refresh()
    const result = await $refresh()
    if (result === 'ok') {
      offline.value = false
      stopOfflineWatch()
      return 'ok'
    }
    if (result === 'expired') {
      stopOfflineWatch()
      void navigateTo({ name: 'entrance' }, { replace: true })
      return 'expired'
    }
    scheduleOfflineRetry()
    return 'transient'
  }

  // Bootstrap: the page has no token after a reload, only the cookie, so the
  // first guarded navigation trades it for a fresh access token. A transient
  // refresh failure with a remembered account enters the read-only offline
  // chat view using the cached data.
  async function $restore(): Promise<boolean> {
    // Never during `nuxt generate`: prerendering has no browser session.
    if (!import.meta.client) return false
    // A previous logout request failed; retry it before considering any
    // session restoration so the server-side refresh token is still revoked.
    if (sessionStorage.getItem('usr:logoutPending')) {
      try {
        await api.auth.logout({ meta: { noRefresh: true, silent: true } })
        sessionStorage.removeItem('usr:logoutPending')
      } catch {
        // Keep the marker so the next page load retries the revocation.
      }
      return false
    }
    if (accessToken.value) return true
    if (offline.value && id.value > 0) return true
    if (restored && !offline.value) return false
    const result = await $refresh()
    if (result === 'ok') {
      restored = true
      offline.value = false
      rememberOffline(id.value)
      stopOfflineWatch()
      return true
    }
    if (result === 'expired') return false
    const marker = readOfflineId()
    if (marker > 0) {
      id.value = marker
      offline.value = true
      restored = true
      startOfflineWatch()
      return true
    }
    return false
  }

  async function $signOut(skipServer = false) {
    const uid = id.value
    if (!skipServer && import.meta.client && uid > 0) {
      const results = await Promise.allSettled([
        chatCache.isOpen() ? chatCache.purgeUser(uid) : Promise.resolve(),
        mediaCache.purgeUser(uid),
      ])
      for (const result of results) {
        if (result.status === 'rejected') console.warn('purge local chat cache failed', result.reason)
      }
    }
    // Clear first: the logout request must not be able to re-enter the 401
    // handler with a token this store no longer holds.
    $clear()
    if (!skipServer && import.meta.client) {
      try {
        await api.auth.logout({ meta: { noRefresh: true, silent: true } })
        sessionStorage.removeItem('usr:logoutPending')
      } catch {
        // The server revocation did not complete; retry on the next restore.
        sessionStorage.setItem('usr:logoutPending', '1')
      }
    }
    navigateTo({ name: 'entrance' }, { replace: true })
  }

  return { id, accessToken, offline, $signIn, $refresh, $tryRefresh, $restore, $clear, $signOut }
})
