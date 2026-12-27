import type { RefreshResult } from '@sdk/client'
import { api } from '@sdk/client/adm'
import type { Auth as AuthType } from '@sdk/client/adm'

// One in-flight refresh shared by every caller: a page load, a poller and a
// user action must not each rotate the same cookie.
let refreshing: Promise<RefreshResult> | null = null

// Bumped on every clear so a response that arrives after the session changed
// (account switch, sign-out) is discarded instead of resurrecting old state.
let epoch = 0

// The access token lives in memory only. The refresh token is an HttpOnly
// cookie the browser attaches to /auth/*, so nothing usable is readable from
// localStorage by an injected script.
export const useAuthStore = defineStore('auth', () => {
  const id = ref(0)
  const accessToken = ref('')
  let restored = false

  // Builds before the cookie migration kept the whole pair in localStorage.
  // Drop it once so a stale refresh token cannot be replayed from disk.
  if (import.meta.client) localStorage.removeItem('auth')

  function $clear() {
    epoch++
    id.value = 0
    accessToken.value = ''
    useProfileStore().$reset()
  }

  function $signIn({ data }: { data: AuthType }) {
    useProfileStore().$reset()
    id.value = data.id
    accessToken.value = data.accessToken
    if (import.meta.client) sessionStorage.removeItem('adm:logoutPending')
    navigateTo({ name: 'index' }, { replace: true })
  }

  async function $refresh(): Promise<RefreshResult> {
    if (refreshing) return refreshing
    const startEpoch = epoch
    const p = (async (): Promise<RefreshResult> => {
      try {
        const data = await api.auth.refresh({ meta: { isRefresh: true } })
        if (epoch !== startEpoch) return 'transient'
        id.value = data.id
        accessToken.value = data.accessToken
        return 'ok'
      } catch (err) {
        if (epoch !== startEpoch) return 'transient'
        // Only a definitive rejection means the session is gone. A network or
        // 5xx failure must not sign the admin out during a transient outage.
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

  // Bootstrap: the page has no token after a reload, only the cookie, so the
  // first guarded navigation trades it for a fresh access token.
  async function $restore(): Promise<boolean> {
    // Never during `nuxt generate`: prerendering has no browser session.
    if (!import.meta.client) return false
    // A previous logout request failed; retry it before considering any
    // session restoration so the server-side refresh token is still revoked.
    if (sessionStorage.getItem('adm:logoutPending')) {
      try {
        await api.auth.logout({ meta: { noRefresh: true, silent: true } })
        sessionStorage.removeItem('adm:logoutPending')
      } catch {
        // Keep the marker so the next page load retries the revocation.
      }
      return false
    }
    if (accessToken.value) return true
    if (restored) return false
    const result = await $refresh()
    if (result !== 'transient') restored = true
    return result === 'ok'
  }

  async function $signOut(skipServer = false) {
    // Clear first: the logout request must not be able to re-enter the 401
    // handler with a token this store no longer holds.
    $clear()
    if (!skipServer && import.meta.client) {
      try {
        await api.auth.logout({ meta: { noRefresh: true, silent: true } })
        sessionStorage.removeItem('adm:logoutPending')
      } catch {
        // The server revocation did not complete; retry on the next restore.
        sessionStorage.setItem('adm:logoutPending', '1')
      }
    }
    navigateTo({ name: 'entrance' }, { replace: true })
  }

  return { id, accessToken, $signIn, $refresh, $restore, $clear, $signOut }
})
