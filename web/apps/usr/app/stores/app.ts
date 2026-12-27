import { api, Config } from '@sdk/client/usr'
import { chatCache, waitCacheReady } from '~/lib/chatCache'

type OAuthProvider = 'google' | 'github'
type OAuthMode = 'login' | 'bind'

export const useAppStore = defineStore('app', () => {
  const cfg = ref<Config>(inst(Config))
  const loaded = ref(false)

  function cacheWarn(err: unknown): void {
    console.warn('config cache write failed', err)
  }

  // Fetch the public backend config once (login providers, media base).
  // Failures are non-fatal: the page still renders, OAuth buttons just stay
  // hidden; the last successful config is reused so offline headers and media
  // bases still resolve.
  async function $load() {
    if (loaded.value) return
    const uid = useAuthStore().id
    try {
      const data = (await api.config.find({ meta: { silent: true } })) as unknown as Config
      Object.assign(cfg.value, data)
      loaded.value = true
      if (uid > 0) {
        void (async () => {
          await waitCacheReady(uid)
          if (chatCache.isOpen()) await chatCache.writeConfig(uid, data)
        })().catch(cacheWarn)
      }
    } catch {
      loaded.value = false
      if (uid > 0 && chatCache.isOpen()) {
        const cached = await chatCache.readConfig(uid).catch(() => null)
        if (cached) Object.assign(cfg.value, cached)
      }
    }
  }

  async function $hydrateCache() {
    const uid = useAuthStore().id
    if (uid <= 0 || !chatCache.isOpen()) return
    const cached = await chatCache.readConfig(uid).catch(() => null)
    if (cached) Object.assign(cfg.value, cached)
  }

  function hasUnsafeUrlChar(value: string): boolean {
    for (let i = 0; i < value.length; i++) {
      const code = value.charCodeAt(i)
      if (code < 0x20 || code === 0x7f || code === 0x5c) return true
    }
    return false
  }

  // Only http(s) URLs and single-leading-slash paths are safe to resolve.
  // Anything with another scheme, a protocol-relative prefix, a backslash or
  // control characters would let untrusted data redirect or corrupt the URL.
  function safePathOrUrl(raw: string): string {
    const value = raw.trim()
    if (!value || hasUnsafeUrlChar(value)) return ''
    if (/^https?:\/\//i.test(value)) return value
    if (value.startsWith('//')) return ''
    if (value.startsWith('/')) return value
    return ''
  }

  function resolveApiBase(): string {
    const raw = (useRuntimeConfig().public.apiBase || '').trim().replace(/\/+$/, '')
    if (!raw || raw === 'same-origin') return ''
    return safePathOrUrl(raw)
  }

  // Resolve a stored media path (or already-absolute URL) to a full URL using
  // the backend-provided media base (custom domain or same-origin route).
  function mediaUrl(path: string): string {
    if (!path) return ''
    const direct = safePathOrUrl(path)
    if (direct) {
      if (/^https?:\/\//i.test(direct)) return direct
      const apiBase = resolveApiBase()
      return apiBase ? `${apiBase}${direct}` : direct
    }
    // Relative stored media paths are resolved under the configured media base.
    if (/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(path) || hasUnsafeUrlChar(path)) {
      return ''
    }
    const apiBase = resolveApiBase()
    const mediaBase = safePathOrUrl(cfg.value.media || '/media') || '/media'
    if (/^https?:\/\//i.test(mediaBase)) return `${mediaBase.replace(/\/+$/, '')}/${path.replace(/^\/+/, '')}`
    const route = mediaBase.replace(/\/+$/, '') || '/media'
    return `${apiBase}${route}/${path.replace(/^\/+/, '')}`
  }

  // Public site origin used to build shareable links. Prefer the configured
  // site URL, fall back to the browser origin outside Tauri, and stay empty in
  // the desktop shell, which has no shareable web origin of its own.
  function siteOrigin(): string {
    const configured = (useRuntimeConfig().public.siteUrl || '').trim().replace(/\/+$/, '')
    if (configured) return configured
    if (typeof window === 'undefined' || '__TAURI_INTERNALS__' in window) return ''
    return window.location.origin
  }

  function inviteLink(code: string): string {
    if (!code) return ''
    const origin = siteOrigin()
    return origin ? `${origin}/join/${code}` : ''
  }

  // Resolve a root-relative API URL (such as a signed private attachment URL)
  // against the configured API base. An empty or same-origin base keeps the
  // path relative to the current origin.
  function apiUrl(path: string): string {
    const safe = safePathOrUrl(path)
    if (!safe) return ''
    if (/^https?:\/\//i.test(safe)) return safe
    const apiBase = resolveApiBase()
    if (!apiBase) return safe
    return `${apiBase}${safe}`
  }

  // Build a provider authorization URL. state carries a per-request nonce so a
  // forged callback (login CSRF) cannot bind an attacker's account. A provider
  // the backend did not advertise, or one missing its client id/redirect URI,
  // yields '' so the caller stays on the page instead of opening a dead redirect.
  function oauthAuthURL(provider: OAuthProvider, mode: OAuthMode): string {
    const p = cfg.value.oauth?.[provider]
    if (!p?.clientId || !p?.redirectUri) return ''
    const nonce =
      crypto.randomUUID?.() ??
      Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('')
    // Keyed by provider and mode: clicking Google and then GitHub in the same
    // tab must not overwrite the nonce the first callback is checked against.
    sessionStorage.setItem(`oauth:${provider}:${mode}`, nonce)
    const state = `${mode}:${nonce}`
    if (provider === 'google') {
      const q = new URLSearchParams({
        client_id: p.clientId,
        redirect_uri: p.redirectUri,
        response_type: 'code',
        scope: 'openid email profile',
        prompt: 'select_account',
        state,
      })
      return 'https://accounts.google.com/o/oauth2/v2/auth?' + q.toString()
    }
    const q = new URLSearchParams({
      client_id: p.clientId,
      redirect_uri: p.redirectUri,
      scope: 'read:user user:email',
      allow_signup: 'true',
      state,
    })
    return 'https://github.com/login/oauth/authorize?' + q.toString()
  }

  return { cfg, loaded, $load, $hydrateCache, mediaUrl, siteOrigin, inviteLink, apiUrl, oauthAuthURL }
})
