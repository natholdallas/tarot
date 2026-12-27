import { getCurrentScope, onScopeDispose, ref, toValue, watch } from 'vue'
import type { MaybeRefOrGetter } from 'vue'
import type { Attachment } from '@sdk/client/usr'
import { mediaCache } from '~/lib/mediaCache'
import { useAuthStore } from '~/stores/auth'

// Resolves an attachment to a locally cached media handle, downloading it on
// demand when online. Offline misses leave src/path empty so callers can show
// their failure placeholder instead of looping on a network request.
export function useCachedAttachment(attachment: MaybeRefOrGetter<Attachment | null | undefined>) {
  const auth = useAuthStore()
  const src = ref('')
  const path = ref('')
  const loading = ref(false)
  const failed = ref(false)
  let objectUrl: string | null = null
  let generation = 0
  let inflight: Promise<boolean> | null = null

  function releaseObjectUrl() {
    if (!objectUrl) return
    URL.revokeObjectURL(objectUrl)
    objectUrl = null
  }

  async function ensure(): Promise<boolean> {
    if (inflight) return inflight
    const current = toValue(attachment)
    if (!current?.id || auth.id <= 0) {
      failed.value = true
      return false
    }
    const seq = ++generation
    loading.value = true
    const task = (async () => {
      const handle = await mediaCache.resolveAttachment(auth.id, current)
      if (seq !== generation) {
        if (handle && handle.src.startsWith('blob:')) URL.revokeObjectURL(handle.src)
        return false
      }
      if (!handle) {
        releaseObjectUrl()
        src.value = ''
        path.value = ''
        failed.value = true
        return false
      }
      releaseObjectUrl()
      if (handle.src.startsWith('blob:')) objectUrl = handle.src
      src.value = handle.src
      path.value = handle.path ?? ''
      failed.value = false
      return true
    })()
    inflight = task
    try {
      return await task
    } finally {
      if (inflight === task) inflight = null
      if (seq === generation) loading.value = false
    }
  }

  async function open(): Promise<boolean> {
    const current = toValue(attachment)
    if (!current?.id) return false
    return mediaCache.openCachedFile(auth.id, current)
  }

  watch(
    () => {
      const current = toValue(attachment)
      return current ? `${current.id}:${current.url}` : ''
    },
    () => {
      generation += 1
      releaseObjectUrl()
      src.value = ''
      path.value = ''
      failed.value = false
      if (toValue(attachment)?.id) void ensure()
    },
  )

  if (getCurrentScope()) {
    onScopeDispose(() => {
      generation += 1
      releaseObjectUrl()
    })
  }

  return { src, path, loading, failed, open, ensure }
}
