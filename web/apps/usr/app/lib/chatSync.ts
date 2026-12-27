import { api } from '@sdk/client/usr'
import type { ChatSyncOut } from '@sdk/client/usr'
import { chatCache } from './chatCache'
import { mediaCache } from './mediaCache'

let userId = 0
let stopped = true
let pulling: Promise<void> | null = null
let again = false

function warn(err: unknown): void {
  console.warn('chat sync failed', err)
}

function bindWakeups() {
  if (typeof window === 'undefined') return
  window.addEventListener('online', onTrigger)
  document.addEventListener('visibilitychange', onVisible)
}

function unbindWakeups() {
  if (typeof window === 'undefined') return
  window.removeEventListener('online', onTrigger)
  document.removeEventListener('visibilitychange', onVisible)
}

function onTrigger() {
  void request()
}

function onVisible() {
  if (document.visibilityState === 'visible') void request()
}

async function collectStaleAttachments(uid: number, out: ChatSyncOut): Promise<number[]> {
  const ids: number[] = []
  for (const cs of out.conversations ?? []) {
    if (cs.removed || cs.resetHistory) {
      const convIds = await chatCache.conversationAttachmentIds(uid, cs.conversationId).catch(() => [])
      ids.push(...convIds)
    }
  }
  for (const ms of out.messages ?? []) {
    if (ms.removed || ms.message?.recalledAt) {
      const cached = await chatCache.getMessages(uid, [ms.messageId]).catch(() => [])
      for (const msg of cached) {
        for (const att of msg.attachments ?? []) ids.push(att.id)
      }
    }
  }
  return [...new Set(ids)]
}

async function resetUser(uid: number, cursor: number): Promise<void> {
  const store = useChatStore()
  await chatCache.clearUser(uid)
  await mediaCache.clearStorage(uid).catch(warn)
  await chatCache.writeCursor(uid, 0)
  store.$reset()
  const page = await api.chat.listConversations({ page: 1, size: 30 }, { meta: { silent: true } })
  await chatCache.applySeed(uid, page, cursor)
  await store.$hydrate()
}

async function applyBatch(uid: number, out: ChatSyncOut): Promise<void> {
  const stale = await collectStaleAttachments(uid, out)
  await chatCache.applySync(uid, out)
  if (stale.length) void mediaCache.removeAttachments(uid, stale).catch(warn)
  useChatStore().$applySync(out)
}

async function pullOnce(): Promise<void> {
  const uid = userId
  if (stopped || uid <= 0) return
  const auth = useAuthStore()
  if (!auth.accessToken || auth.offline || auth.id !== uid) return
  const raw = await chatCache.readCursor(uid)
  let cursor = raw === null || raw === '' ? null : Number(raw)
  if (cursor === null || !Number.isFinite(cursor)) {
    const first = await api.chat.sync({ after: 0, limit: 200 }, { meta: { silent: true } })
    await resetUser(uid, first.cursor)
    return
  }
  while (!stopped && userId === uid) {
    const current = useAuthStore()
    if (!current.accessToken || current.offline || current.id !== uid) return
    const out = await api.chat.sync({ after: cursor, limit: 200 }, { meta: { silent: true } })
    if (out.reset) {
      await resetUser(uid, out.cursor)
      return
    }
    await applyBatch(uid, out)
    cursor = out.cursor
    if (!out.hasMore) return
  }
}

async function run(): Promise<void> {
  try {
    do {
      again = false
      await pullOnce()
    } while (again && !stopped)
  } catch (err) {
    // Network and 5xx failures stop silently; the next trigger replays the same
    // cursor because applySync only advances it after every write succeeded.
    warn(err)
  }
}

function start(uid: number): void {
  if (!stopped && userId === uid) return
  unbindWakeups()
  userId = uid
  stopped = false
  bindWakeups()
}

function stop(): void {
  stopped = true
  userId = 0
  again = false
  unbindWakeups()
}

function markRealtime(): void {
  if (pulling) again = true
}

function request(): Promise<void> {
  const auth = useAuthStore()
  if (auth.id <= 0 || auth.offline || !auth.accessToken) return Promise.resolve()
  start(auth.id)
  if (pulling) {
    again = true
    return pulling.then(
      () => {
        if (again && !stopped) return request()
      },
      () => undefined,
    )
  }
  const p = run().finally(() => {
    if (pulling === p) pulling = null
  })
  pulling = p
  return p
}

export const chatSync = { start, stop, request, markRealtime }
