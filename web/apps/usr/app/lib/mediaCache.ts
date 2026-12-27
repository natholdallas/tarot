import { convertFileSrc, invoke } from '@tauri-apps/api/core'
import { api } from '@sdk/client/usr'
import type { Attachment } from '@sdk/client/usr'
import { chatCache } from './chatCache'
import type { CachedMedia } from './chatCache'

export const MEDIA_CACHE_MAX_BYTES = 512 * 1024 * 1024
export const MEDIA_CACHE_MAX_ITEM_BYTES = 100 * 1024 * 1024

export interface MediaHandle {
  src: string
  path?: string
}

function isTauri(): boolean {
  return typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window
}

function cacheName(userId: number): string {
  return `chat-media-${userId}`
}

function storageKeyOf(attachmentId: number): string {
  return `${window.location.origin}/__chat-media/${attachmentId}`
}

function warnCache(err: unknown): void {
  console.warn('media cache operation failed', err)
}

function extensionFor(attachment: Attachment): string {
  const mime = (attachment.mime || '').toLowerCase()
  if (mime.includes('png')) return 'png'
  if (mime.includes('webp')) return 'webp'
  if (mime.includes('gif')) return 'gif'
  if (mime.includes('jpeg') || mime.includes('jpg')) return 'jpg'
  if (mime.includes('wav')) return 'wav'
  if (mime.includes('mpeg') || mime.includes('mp3')) return 'mp3'
  if (mime.includes('ogg')) return 'ogg'
  if (mime.includes('mp4')) return 'mp4'
  const name = attachment.name || ''
  const match = /\.([a-z0-9]{1,8})$/i.exec(name)
  if (match?.[1]) return match[1].toLowerCase()
  const urlMatch = /\.([a-z0-9]{1,8})(?:\?|$)/i.exec(attachment.url || '')
  return urlMatch?.[1]?.toLowerCase() || 'bin'
}

async function freshURL(attachmentId: number): Promise<string> {
  try {
    const out = await api.attachment.refreshAttachmentURL(attachmentId, { meta: { silent: true } })
    return useAppStore().apiUrl(out.url)
  } catch {
    return ''
  }
}

async function downloadWeb(url: string, maxBytes: number): Promise<Blob | null> {
  let res: Response
  try {
    res = await fetch(url, { credentials: 'include' })
  } catch {
    return null
  }
  if (!res.ok) return null
  const lengthHeader = Number(res.headers.get('content-length') ?? '0')
  if (Number.isFinite(lengthHeader) && lengthHeader > maxBytes) return null
  const reader = res.body?.getReader()
  if (!reader) {
    const blob = await res.blob()
    return blob.size > maxBytes ? null : blob
  }
  const chunks: Uint8Array[] = []
  let total = 0
  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    if (!value) continue
    total += value.byteLength
    if (total > maxBytes) {
      void reader.cancel()
      return null
    }
    chunks.push(value)
  }
  return new Blob(chunks as BlobPart[], { type: res.headers.get('content-type') ?? '' })
}

async function readWebEntry(uid: number, entry: CachedMedia): Promise<MediaHandle | null> {
  if (typeof caches === 'undefined') return null
  const cache = await caches.open(cacheName(uid))
  const res = await cache.match(entry.storageKey)
  if (!res) return null
  const blob = await res.blob()
  return { src: URL.createObjectURL(blob) }
}

async function readTauriEntry(uid: number, entry: CachedMedia): Promise<MediaHandle | null> {
  try {
    const path = await invoke<string | null>('media_cache_path', {
      userId: uid,
      attachmentId: entry.attachmentId,
    })
    if (!path) return null
    return { src: convertFileSrc(path), path }
  } catch {
    return null
  }
}

async function readCachedEntry(uid: number, attachmentId: number): Promise<MediaHandle | null> {
  const entry = await chatCache.getMedia(uid, attachmentId)
  if (!entry) return null
  const handle = isTauri() ? await readTauriEntry(uid, entry) : await readWebEntry(uid, entry)
  if (!handle) {
    await chatCache.deleteMedia(uid, [attachmentId]).catch(warnCache)
    return null
  }
  await chatCache.touchMedia(uid, attachmentId, Date.now()).catch(warnCache)
  return handle
}

async function removeBinary(uid: number, entry: CachedMedia): Promise<void> {
  if (isTauri()) {
    await invoke('media_cache_remove', { userId: uid, attachmentId: entry.attachmentId }).catch(warnCache)
    return
  }
  if (typeof caches === 'undefined') return
  const cache = await caches.open(cacheName(uid))
  await cache.delete(entry.storageKey).catch(warnCache)
}

async function evict(uid: number): Promise<void> {
  const entries = await chatCache.listMedia(uid)
  let total = entries.reduce((sum, entry) => sum + (entry.size || 0), 0)
  if (total <= MEDIA_CACHE_MAX_BYTES) return
  entries.sort((a, b) => a.lastAccessMs - b.lastAccessMs)
  const removed: CachedMedia[] = []
  for (const entry of entries) {
    if (total <= MEDIA_CACHE_MAX_BYTES) break
    total -= entry.size || 0
    removed.push(entry)
  }
  for (const entry of removed) await removeBinary(uid, entry)
  if (removed.length)
    await chatCache.deleteMedia(
      uid,
      removed.map((entry) => entry.attachmentId),
    )
}

async function storeWebEntry(uid: number, attachment: Attachment, blob: Blob): Promise<MediaHandle> {
  const storageKey = storageKeyOf(attachment.id)
  if (typeof caches !== 'undefined') {
    const cache = await caches.open(cacheName(uid))
    await cache.put(
      storageKey,
      new Response(blob, {
        headers: { 'Content-Type': attachment.mime || blob.type || 'application/octet-stream' },
      }),
    )
  }
  await chatCache.putMedia(uid, {
    attachmentId: attachment.id,
    kind: attachment.kind,
    size: blob.size,
    mime: attachment.mime,
    name: attachment.name,
    lastAccessMs: Date.now(),
    storageKey,
  })
  await evict(uid)
  return { src: URL.createObjectURL(blob) }
}

async function storeTauriEntry(uid: number, attachment: Attachment, url: string): Promise<MediaHandle | null> {
  try {
    const path = await invoke<string>('media_cache_fetch', {
      userId: uid,
      attachmentId: attachment.id,
      url,
      extension: extensionFor(attachment),
      maxBytes: MEDIA_CACHE_MAX_ITEM_BYTES,
    })
    if (!path) return null
    await chatCache.putMedia(uid, {
      attachmentId: attachment.id,
      kind: attachment.kind,
      size: attachment.size,
      mime: attachment.mime,
      name: attachment.name,
      lastAccessMs: Date.now(),
      storageKey: path,
    })
    await evict(uid)
    return { src: convertFileSrc(path), path }
  } catch {
    return null
  }
}

async function resolveAttachment(uid: number, attachment: Attachment): Promise<MediaHandle | null> {
  if (!attachment || typeof attachment.id !== 'number' || attachment.id <= 0) return null
  if (!chatCache.isOpen() || uid <= 0) return null
  const hit = await readCachedEntry(uid, attachment.id)
  if (hit) return hit
  if (attachment.size > MEDIA_CACHE_MAX_ITEM_BYTES) return null
  const auth = useAuthStore()
  if (!auth.accessToken || auth.offline) return null
  const url = await freshURL(attachment.id)
  if (!url) return null
  if (isTauri()) return storeTauriEntry(uid, attachment, url)
  const blob = await downloadWeb(url, MEDIA_CACHE_MAX_ITEM_BYTES)
  if (!blob) return null
  try {
    return await storeWebEntry(uid, attachment, blob)
  } catch (err) {
    warnCache(err)
    return { src: URL.createObjectURL(blob) }
  }
}

async function removeAttachments(uid: number, ids: number[]): Promise<void> {
  const unique = [...new Set(ids.filter((id) => typeof id === 'number' && id > 0))]
  if (!unique.length || !chatCache.isOpen()) return
  const entries = await chatCache.listMedia(uid)
  const wanted = new Set(unique)
  for (const entry of entries) {
    if (wanted.has(entry.attachmentId)) await removeBinary(uid, entry)
  }
  await chatCache.deleteMedia(uid, unique)
}

async function clearStorage(uid: number): Promise<void> {
  if (isTauri()) {
    await invoke('media_cache_clear', { userId: uid }).catch(warnCache)
    return
  }
  if (typeof caches === 'undefined') return
  await caches.delete(cacheName(uid)).catch(warnCache)
}

async function purgeUser(uid: number): Promise<void> {
  if (uid <= 0) return
  await clearStorage(uid)
  if (!chatCache.isOpen()) return
  const entries = await chatCache.listMedia(uid).catch(() => [])
  if (entries.length)
    await chatCache
      .deleteMedia(
        uid,
        entries.map((entry) => entry.attachmentId),
      )
      .catch(warnCache)
}

async function openCachedFile(uid: number, attachment: Attachment): Promise<boolean> {
  const handle = await resolveAttachment(uid, attachment)
  if (!handle) return false
  if (handle.path) {
    try {
      const { openPath } = await import('@tauri-apps/plugin-opener')
      await openPath(handle.path)
      return true
    } catch {
      return false
    }
  }
  const link = document.createElement('a')
  link.href = handle.src
  link.download = attachment.name || `file-${attachment.id}`
  link.rel = 'noopener'
  document.body.appendChild(link)
  link.click()
  link.remove()
  return true
}

export const mediaCache = {
  resolveAttachment,
  readCachedAttachment: (uid: number, attachment: Attachment) =>
    attachment?.id ? readCachedEntry(uid, attachment.id) : Promise.resolve(null),
  removeAttachments,
  removeAttachment: (uid: number, id: number) => removeAttachments(uid, [id]),
  clearStorage,
  purgeUser,
  openCachedFile,
  freshURL,
}
