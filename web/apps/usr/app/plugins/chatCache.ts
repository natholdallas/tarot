import { chatCache, beginCacheInit, completeCacheInit } from '~/lib/chatCache'
import { chatSync } from '~/lib/chatSync'
import { mediaCache } from '~/lib/mediaCache'

const OFFLINE_KEY = 'usr:offline-id'

export default defineNuxtPlugin(() => {
  if (!import.meta.client) return
  const auth = useAuthStore()
  let initializedUserId = 0
  let initializingUserId = 0
  let seq = 0

  async function initialize(userId: number) {
    const mySeq = ++seq
    beginCacheInit(userId)
    try {
      if (!chatCache.isOpen()) await chatCache.open()
      const ownerRaw = await chatCache.readKv('owner')
      const owner = ownerRaw ? Number(ownerRaw) : 0
      if (owner > 0 && owner !== userId) {
        await Promise.allSettled([chatCache.clearUser(owner), mediaCache.purgeUser(owner)])
        await chatCache.deleteKvPrefix(`user:${owner}:`)
      } else if (owner !== userId) {
        // No owner bound (for example after a failed purge): drop any leftover
        // rows for this account before binding it.
        await Promise.allSettled([chatCache.clearUser(userId), mediaCache.clearStorage(userId)])
      }
      try {
        if (Number(localStorage.getItem(OFFLINE_KEY) ?? '0') !== userId) {
          localStorage.setItem(OFFLINE_KEY, String(userId))
        }
      } catch {
        // Storage blocked: offline marker simply stays absent.
      }
      if (owner !== userId) await chatCache.writeKv('owner', String(userId))
      const chat = useChatStore()
      await chat.$hydrate()
      await useAppStore().$hydrateCache()
      await useUserStore().$hydrateCache()
      if (mySeq !== seq) return
      initializedUserId = userId
      initializingUserId = 0
      completeCacheInit(userId)
      const current = useAuthStore()
      if (current.id === userId && current.accessToken && !current.offline) {
        chatSync.start(userId)
        void chatSync.request()
        useRealtimeStore().connect()
      }
    } catch (err) {
      console.warn('chat cache initialization failed', err)
      if (mySeq === seq) {
        initializingUserId = 0
        completeCacheInit(userId)
      }
    }
  }

  function teardown() {
    seq += 1
    initializedUserId = 0
    initializingUserId = 0
    chatSync.stop()
    useRealtimeStore().disconnect()
    chatCache.close()
  }

  watch(
    () => [auth.id, auth.accessToken, auth.offline] as const,
    ([id, token, offline]) => {
      if (id <= 0) {
        if (initializedUserId !== 0 || chatCache.isOpen()) teardown()
        return
      }
      if (initializedUserId !== id || !chatCache.isOpen()) {
        if (initializingUserId !== id) {
          initializingUserId = id
          void initialize(id)
        }
        return
      }
      if (token && !offline) {
        chatSync.start(id)
        void chatSync.request()
        useRealtimeStore().connect()
      } else {
        chatSync.stop()
        useRealtimeStore().disconnect()
      }
    },
    { immediate: true, flush: 'sync' },
  )
})
