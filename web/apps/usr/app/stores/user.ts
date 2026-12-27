import { api, Profile } from '@sdk/client/usr'
import type { PublicUser } from '@sdk/client/usr'
import { chatCache, waitCacheReady } from '~/lib/chatCache'

// Current user's profile, shared by the settings page and the header avatar so
// both stay in sync after an avatar upload or profile edit.
export const useUserStore = defineStore('user', () => {
  const profile = ref<Profile>(inst(Profile))
  const loading = ref(false)

  function cacheWarn(err: unknown): void {
    console.warn('user cache write failed', err)
  }

  function publicUserOfSelf(): PublicUser | null {
    const uid = useAuthStore().id
    if (uid <= 0) return null
    return {
      id: uid,
      tarotNo: profile.value.tarotNo,
      username: profile.value.username,
      nickname: profile.value.nickname,
      avatar: profile.value.avatar,
      bio: profile.value.bio,
      birthday: profile.value.birthday,
    }
  }

  async function $load(force = false) {
    if (!force && profile.value.id) return
    const uid = useAuthStore().id
    loading.value = true
    try {
      Object.assign(profile.value, await api.profile.find())
      const self = publicUserOfSelf()
      if (self && uid > 0) {
        void (async () => {
          await waitCacheReady(uid)
          if (chatCache.isOpen()) await chatCache.writeSelf(uid, self)
        })().catch(cacheWarn)
      }
    } catch {
      // 401 is handled by the SDK; any other failure keeps the previous value
      // so the page still renders (offline uses the hydrated cached subset).
    } finally {
      loading.value = false
    }
  }

  async function $hydrateCache() {
    const uid = useAuthStore().id
    if (uid <= 0 || !chatCache.isOpen()) return
    const self = await chatCache.readSelf(uid).catch(() => null)
    if (!self) return
    profile.value = {
      ...profile.value,
      tarotNo: self.tarotNo,
      username: self.username,
      nickname: self.nickname,
      avatar: self.avatar,
      bio: self.bio,
      birthday: self.birthday,
    }
  }

  function $applyPublicUser(user: PublicUser) {
    profile.value = {
      ...profile.value,
      tarotNo: user.tarotNo,
      username: user.username,
      nickname: user.nickname,
      avatar: user.avatar,
      bio: user.bio,
      birthday: user.birthday,
    }
    const uid = useAuthStore().id
    if (uid > 0 && uid === user.id && chatCache.isOpen()) {
      void chatCache.writeSelf(uid, user).catch(cacheWarn)
    }
  }

  function $reset() {
    profile.value = inst(Profile)
  }

  return { profile, loading, $load, $hydrateCache, $applyPublicUser, $reset }
})
