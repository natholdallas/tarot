import { api } from '@sdk/client/usr'
import type {
  ChatSyncOut,
  Conversation,
  ConversationDetail,
  ConversationGroupInfo,
  LastMessagePreview,
  Message,
  MessageEditIn,
  MessageIn,
  PublicUser,
} from '@sdk/client/usr'
import { chatCache, waitCacheReady } from '~/lib/chatCache'
import type { CachedPage, PageKey } from '~/lib/chatCache'
import { chatSync } from '~/lib/chatSync'
import { mediaCache } from '~/lib/mediaCache'

type TypingEntry = { userId: number; at: number }
type Preference = { conversationId?: number; pinned?: boolean; muted?: boolean }

const MESSAGE_PAGE_SIZE = 20
const DELETE_UNDO_MS = 5000
const CONVERSATION_PAGE_SIZE = 30

type DeleteScope = 'self' | 'all'
export interface MessageDeleteHandle {
  undo: () => boolean
  done: Promise<void>
}
type PendingDelete = {
  timer: ReturnType<typeof setTimeout>
  restore: () => void
  resolve: () => void
}

function cloneValue<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T
}

function previewOf(msg: Message): LastMessagePreview {
  return {
    id: msg.id,
    senderId: msg.senderId,
    kind: msg.kind,
    text: msg.recalledAt ? '' : msg.text,
    recalledAt: msg.recalledAt,
    editedAt: msg.editedAt,
    createdAt: msg.createdAt,
  }
}

function sortByActivity(a: Conversation, b: Conversation) {
  if (!!a.pinned !== !!b.pinned) return a.pinned ? -1 : 1
  const at = a.lastMessageAt ? Date.parse(a.lastMessageAt) : 0
  const bt = b.lastMessageAt ? Date.parse(b.lastMessageAt) : 0
  return bt - at || b.id - a.id
}

function warnCache(err: unknown): void {
  console.warn('chat cache write failed', err)
}

function pageKeyOf(kind: 'before' | 'after' | 'around', anchor: number): PageKey {
  return `${kind}:${anchor}` as PageKey
}

export const useChatStore = defineStore('chat', () => {
  const conversations = ref<Conversation[]>([])
  const conversationsTotal = ref(0)
  const conversationsLoading = ref(false)
  let loadingPromise: Promise<unknown> | null = null

  const activeId = ref<number | null>(null)
  const details = ref<Record<number, ConversationDetail>>({})
  const messagesByConv = ref<Record<number, Message[]>>({})
  const hasMoreByConv = ref<Record<number, boolean>>({})
  const hasNewerByConv = ref<Record<number, boolean>>({})
  const loadingMessages = ref<Record<number, boolean>>({})
  const typing = ref<Record<number, TypingEntry>>({})
  const typingTimers = new Map<number, ReturnType<typeof setTimeout>>()
  const pendingDeletes = new Map<string, PendingDelete>()
  const freshMessageIds = ref<Record<number, boolean>>({})
  const freshTimers = new Map<number, ReturnType<typeof setTimeout>>()

  const conversationsHasMore = computed(() => conversations.value.length < conversationsTotal.value)
  const activeMessages = computed<Message[]>(() => (activeId.value ? (messagesByConv.value[activeId.value] ?? []) : []))
  const activeHasMore = computed(() => (activeId.value ? !!hasMoreByConv.value[activeId.value] : false))
  const activeHasNewer = computed(() => (activeId.value ? !!hasNewerByConv.value[activeId.value] : false))
  const activeMessagesLoading = computed(() => (activeId.value ? !!loadingMessages.value[activeId.value] : false))

  function cacheUserId(): number {
    const auth = useAuthStore()
    if (auth.id <= 0 || !chatCache.isOpen()) return 0
    return auth.id
  }

  function canUseNetwork(): boolean {
    const auth = useAuthStore()
    return auth.id > 0 && !!auth.accessToken && !auth.offline
  }

  // Route entry points wait for the boot plugin to open the driver and bind
  // the owner so an early page never reads an empty cache.
  async function ensureCacheReady(): Promise<void> {
    const auth = useAuthStore()
    if (auth.id <= 0) return
    await waitCacheReady(auth.id)
  }

  function patchListFromDetail(detail: ConversationDetail) {
    const item = conversations.value.find((c) => c.id === detail.id)
    if (!item) return
    item.type = detail.type
    item.title = detail.title
    item.avatar = detail.avatar
    item.peer = detail.peer
    item.group = detail.group
    item.pinned = detail.pinned
    item.muted = detail.muted
    item.lastMessageAt = detail.lastMessageAt
    conversations.value.sort(sortByActivity)
  }

  function applyConversationsPage(incoming: Conversation[], replace: boolean) {
    if (replace) {
      conversations.value = [...incoming]
    } else {
      const seen = new Set(conversations.value.map((c) => c.id))
      conversations.value = [...conversations.value, ...incoming.filter((c) => !seen.has(c.id))]
    }
    conversations.value.sort(sortByActivity)
  }

  async function loadConversationsFromCache(): Promise<boolean> {
    const uid = cacheUserId()
    if (uid <= 0) return false
    const items = await chatCache.listConversations(uid)
    conversations.value = items
    const total = await chatCache.readConvTotal(uid)
    conversationsTotal.value = total ?? items.length
    return items.length > 0
  }

  async function fetchConversationPage(page: number, replace: boolean): Promise<void> {
    const uid = cacheUserId()
    const data = await api.chat.listConversations({ page, size: CONVERSATION_PAGE_SIZE })
    if (uid > 0) await chatCache.seedConversations(uid, data, page).catch(warnCache)
    applyConversationsPage(data.content ?? [], replace)
    conversationsTotal.value = data.total
  }

  async function $hydrate(): Promise<void> {
    const uid = cacheUserId()
    if (uid <= 0) return
    await loadConversationsFromCache()
    if (activeId.value) {
      const detail = await chatCache.getDetail(uid, activeId.value)
      const id = activeId.value
      if (detail) {
        details.value = { ...details.value, [id]: detail }
        patchListFromDetail(detail)
      }
      await $loadMessages(id)
    }
  }

  async function $loadConversations(reset = false): Promise<void> {
    await ensureCacheReady()
    const uid = cacheUserId()
    if (uid <= 0) return
    if (loadingPromise) {
      if (!reset) {
        await loadingPromise
        return
      }
      try {
        await loadingPromise
      } catch {
        // The superseded request's failure does not block the reset load.
      }
    }
    if (reset) {
      await chatSync.request()
      const hasCache = await loadConversationsFromCache()
      if (!hasCache && canUseNetwork()) await fetchConversationPage(1, true)
      return
    }
    conversationsLoading.value = true
    const p = (async () => {
      try {
        if (conversations.value.length === 0) {
          const hasCache = await loadConversationsFromCache()
          if (hasCache) {
            void chatSync.request()
            return
          }
          if (!canUseNetwork()) return
          await fetchConversationPage(1, true)
          void chatSync.request()
          return
        }
        if (conversationsTotal.value > 0 && conversations.value.length >= conversationsTotal.value) return
        if (!canUseNetwork()) return
        const cachedPage = await chatCache.readConvPage(uid)
        const next = cachedPage + 1
        const data = await api.chat.listConversations({ page: next, size: CONVERSATION_PAGE_SIZE })
        await chatCache.seedConversations(uid, data, next).catch(warnCache)
        applyConversationsPage(data.content ?? [], false)
        conversationsTotal.value = data.total
      } finally {
        conversationsLoading.value = false
      }
    })()
    loadingPromise = p
    try {
      await p
    } finally {
      if (loadingPromise === p) loadingPromise = null
    }
  }

  async function $loadDetail(id: number, force = false): Promise<ConversationDetail> {
    await ensureCacheReady()
    const uid = cacheUserId()
    const cached = uid > 0 ? await chatCache.getDetail(uid, id) : null
    if (!force && cached) {
      details.value = { ...details.value, [id]: cached }
      patchListFromDetail(cached)
      return cached
    }
    if (!canUseNetwork()) {
      if (cached) {
        details.value = { ...details.value, [id]: cached }
        patchListFromDetail(cached)
        return cached
      }
      throw new Error('conversation detail unavailable offline')
    }
    try {
      const detail = await api.chat.findConversation(id)
      details.value = { ...details.value, [id]: detail }
      patchListFromDetail(detail)
      if (uid > 0) void chatCache.putDetail(uid, detail).catch(warnCache)
      return detail
    } catch (err) {
      if (cached) {
        details.value = { ...details.value, [id]: cached }
        patchListFromDetail(cached)
        return cached
      }
      throw err
    }
  }

  interface LoadedPage {
    messages: Message[]
    page: CachedPage
  }

  function orderedPage(page: CachedPage, rows: Message[]): Message[] {
    const byID = new Map(rows.map((row) => [row.id, row]))
    const out: Message[] = []
    for (const id of page.ids) {
      const msg = byID.get(id)
      if (msg) out.push(msg)
    }
    return out
  }

  async function readCachedPage(convId: number, key: PageKey): Promise<LoadedPage | null> {
    const uid = cacheUserId()
    if (uid <= 0) return null
    const page = await chatCache.getPage(uid, convId, key)
    if (!page) return null
    const rows = page.ids.length ? await chatCache.getMessages(uid, page.ids) : []
    return { messages: orderedPage(page, rows), page }
  }

  async function synthesizeLatestPage(convId: number): Promise<LoadedPage | null> {
    const uid = cacheUserId()
    if (uid <= 0) return null
    const rows = await chatCache.listMessages(uid, convId, { limit: MESSAGE_PAGE_SIZE })
    if (!rows.length) return null
    const page: CachedPage = { ids: rows.map((msg) => msg.id), hasMore: true, hasMoreNewer: false }
    await chatCache.putPage(uid, convId, 'latest', page).catch(warnCache)
    return { messages: rows, page }
  }

  async function fetchAndCachePage(
    convId: number,
    key: PageKey,
    params: { before?: number; after?: number; around?: number } | undefined,
    limit: number,
  ): Promise<LoadedPage> {
    const uid = cacheUserId()
    const data = await api.chat.listMessages(convId, params ? { ...params, limit } : { limit })
    const messages = [...(data.content ?? [])].sort((a, b) => a.id - b.id)
    const page: CachedPage = {
      ids: messages.map((msg) => msg.id),
      hasMore: !!data.hasMore,
      hasMoreNewer: !!data.hasMoreNewer,
    }
    if (uid > 0) await chatCache.cachePageData(uid, convId, key, page, messages).catch(warnCache)
    return { messages, page }
  }

  function setPageFlags(convId: number, page: CachedPage) {
    hasMoreByConv.value = { ...hasMoreByConv.value, [convId]: !!page.hasMore }
    hasNewerByConv.value = { ...hasNewerByConv.value, [convId]: !!page.hasMoreNewer }
  }

  function applyLatestPage(convId: number, loaded: LoadedPage) {
    messagesByConv.value = { ...messagesByConv.value, [convId]: [...loaded.messages] }
    setPageFlags(convId, loaded.page)
  }

  function applyOlderPage(convId: number, loaded: LoadedPage) {
    const existing = messagesByConv.value[convId] ?? []
    const seen = new Set(existing.map((m) => m.id))
    const merged = [...loaded.messages.filter((m) => !seen.has(m.id)), ...existing].sort((a, b) => a.id - b.id)
    messagesByConv.value = { ...messagesByConv.value, [convId]: merged }
    hasMoreByConv.value = { ...hasMoreByConv.value, [convId]: !!loaded.page.hasMore }
  }

  function applyNewerPage(convId: number, loaded: LoadedPage) {
    const existing = messagesByConv.value[convId] ?? []
    const seen = new Set(existing.map((m) => m.id))
    const merged = [...existing, ...loaded.messages.filter((m) => !seen.has(m.id))].sort((a, b) => a.id - b.id)
    messagesByConv.value = { ...messagesByConv.value, [convId]: merged }
    hasNewerByConv.value = { ...hasNewerByConv.value, [convId]: !!loaded.page.hasMoreNewer }
  }

  function applyAroundPage(convId: number, loaded: LoadedPage) {
    messagesByConv.value = { ...messagesByConv.value, [convId]: [...loaded.messages] }
    setPageFlags(convId, loaded.page)
  }

  async function $loadMessages(convId: number, before?: number) {
    await ensureCacheReady()
    if (loadingMessages.value[convId]) return
    loadingMessages.value = { ...loadingMessages.value, [convId]: true }
    try {
      if (!before) {
        let loaded = await readCachedPage(convId, 'latest')
        if (!loaded) loaded = await synthesizeLatestPage(convId)
        if (loaded) {
          applyLatestPage(convId, loaded)
          void chatSync.request()
          return
        }
        if (!canUseNetwork()) {
          applyLatestPage(convId, { messages: [], page: { ids: [], hasMore: false, hasMoreNewer: false } })
          return
        }
        const fetched = await fetchAndCachePage(convId, 'latest', undefined, MESSAGE_PAGE_SIZE)
        applyLatestPage(convId, fetched)
        return
      }
      const key = pageKeyOf('before', before)
      const cached = await readCachedPage(convId, key)
      if (cached) {
        applyOlderPage(convId, cached)
        return
      }
      if (!canUseNetwork()) throw new Error('message page unavailable offline')
      const fetched = await fetchAndCachePage(convId, key, { before }, MESSAGE_PAGE_SIZE)
      applyOlderPage(convId, fetched)
    } finally {
      loadingMessages.value = { ...loadingMessages.value, [convId]: false }
    }
  }

  async function $loadActiveConversation(convId: number) {
    await $loadDetail(convId, true)
    activeId.value = convId
    await $loadMessages(convId)
    const last = activeMessages.value.at(-1)
    if (last) await $markRead(convId, last.id)
  }

  async function $loadAround(convId: number, messageId: number) {
    await ensureCacheReady()
    loadingMessages.value = { ...loadingMessages.value, [convId]: true }
    try {
      const key = pageKeyOf('around', messageId)
      const cached = await readCachedPage(convId, key)
      if (cached) {
        applyAroundPage(convId, cached)
        return
      }
      if (!canUseNetwork()) throw new Error('message page unavailable offline')
      const fetched = await fetchAndCachePage(convId, key, { around: messageId }, 50)
      applyAroundPage(convId, fetched)
    } finally {
      loadingMessages.value = { ...loadingMessages.value, [convId]: false }
    }
  }

  async function $loadNewer(convId: number, afterId: number) {
    await ensureCacheReady()
    if (loadingMessages.value[convId]) return
    loadingMessages.value = { ...loadingMessages.value, [convId]: true }
    try {
      const key = pageKeyOf('after', afterId)
      const cached = await readCachedPage(convId, key)
      if (cached) {
        applyNewerPage(convId, cached)
        return
      }
      if (!canUseNetwork()) throw new Error('message page unavailable offline')
      const fetched = await fetchAndCachePage(convId, key, { after: afterId }, MESSAGE_PAGE_SIZE)
      applyNewerPage(convId, fetched)
    } finally {
      loadingMessages.value = { ...loadingMessages.value, [convId]: false }
    }
  }

  async function $sendMessage(convId: number, payload: MessageIn): Promise<Message> {
    const msg = await api.chat.sendMessage(convId, payload, { meta: { silent: true } })
    $applyMessage(msg)
    void chatSync.request()
    return msg
  }

  async function $editMessage(convId: number, messageId: number, body: MessageEditIn): Promise<Message> {
    const msg = await api.chat.editMessage(convId, messageId, body)
    $applyEdited(msg)
    void chatSync.request()
    return msg
  }

  async function $forward(targetConvId: number, messageIds: number[]): Promise<Message[]> {
    const out = await api.chat.forwardMessages({ conversationId: targetConvId, messageIds })
    const messages = out.content ?? []
    for (const msg of messages) $applyMessage(msg)
    void chatSync.request()
    return messages
  }

  async function $acceptGroupInvitation(id: number): Promise<Message> {
    const msg = await api.group.acceptGroupInvitation(id, { meta: { silent: true } })
    $applyEdited(msg)
    void chatSync.request()
    return msg
  }

  async function $declineGroupInvitation(id: number): Promise<Message> {
    const msg = await api.group.declineGroupInvitation(id, { meta: { silent: true } })
    $applyEdited(msg)
    void chatSync.request()
    return msg
  }

  async function $setPreference(convId: number, preference: { pinned: boolean; muted: boolean }) {
    await api.chat.updateConversationPreference(convId, preference)
    $applyPreference({ conversationId: convId, ...preference })
    void chatSync.request()
    return undefined
  }

  async function $markRead(convId: number, messageId: number) {
    if (!messageId || !canUseNetwork()) return
    try {
      await api.chat.readMessage(convId, { messageId })
    } catch {
      // A transient failure just leaves the unread badge until the next open.
      return
    }
    const conv = conversations.value.find((c) => c.id === convId)
    if (conv) conv.unreadCount = 0
    const uid = cacheUserId()
    if (uid > 0) void chatCache.updateReceipt(uid, convId, uid, messageId).catch(warnCache)
    void chatSync.request()
  }

  async function $recall(convId: number, messageId: number) {
    await api.chat.recallMessage(convId, messageId)
    $applyRecalled({ conversationId: convId, messageId })
    void chatSync.request()
  }

  async function $hide(convId: number, messageId: number) {
    await api.chat.hideMessage(convId, messageId)
    $applyHidden({ conversationId: convId, messageId })
    void chatSync.request()
  }

  async function $hideConversation(convId: number) {
    await api.chat.hideConversation(convId)
    $onConversationRemoved({ conversationId: convId })
    void chatSync.request()
  }

  function $deleteMessage(msg: Message, scope: DeleteScope): MessageDeleteHandle {
    const convId = msg.conversationId
    const messageId = msg.id
    const key = `${convId}:${messageId}`
    const existing = pendingDeletes.get(key)
    if (existing) {
      clearTimeout(existing.timer)
      pendingDeletes.delete(key)
      existing.resolve()
    }
    const target = cloneValue(msg)
    const before = messagesByConv.value[convId] ?? []
    const replies = before.filter((m) => m.replyTo?.id === messageId).map((m) => cloneValue(m))
    const convBefore = conversations.value.find((c) => c.id === convId)
    const hadLast = convBefore?.lastMessage?.id === messageId
    const lastSnapshot = hadLast && convBefore?.lastMessage ? cloneValue(convBefore.lastMessage) : null
    let fallbackLastId: number | null = null

    if (scope === 'self') {
      const remaining = before.filter((m) => m.id !== messageId)
      messagesByConv.value = { ...messagesByConv.value, [convId]: remaining }
      if (convBefore && hadLast) {
        const last = remaining.at(-1)
        fallbackLastId = last ? last.id : null
        convBefore.lastMessage = last ? previewOf(last) : (null as never)
      }
    } else {
      $applyRecalled({ conversationId: convId, messageId })
    }

    const restore = () => {
      const current = messagesByConv.value[convId] ?? []
      const replySnapshots = new Map(replies.map((m) => [m.id, m]))
      const next = current.some((m) => m.id === messageId)
        ? current.map((m) => (m.id === messageId ? cloneValue(target) : m))
        : [...current, cloneValue(target)]
      const restored = next.map((m) => {
        const snapshot = replySnapshots.get(m.id)
        if (!snapshot) return m
        replySnapshots.delete(m.id)
        return { ...m, replyTo: cloneValue(snapshot.replyTo) }
      })
      for (const snapshot of replySnapshots.values()) restored.push(cloneValue(snapshot))
      restored.sort((a, b) => a.id - b.id)
      messagesByConv.value = { ...messagesByConv.value, [convId]: restored }
      const conv = conversations.value.find((c) => c.id === convId)
      if (conv && hadLast && lastSnapshot) {
        const currentLastId = conv.lastMessage?.id ?? null
        if (currentLastId === messageId || currentLastId === fallbackLastId) {
          conv.lastMessage = cloneValue(lastSnapshot)
        }
      }
    }

    const deferred = Promise.withResolvers<undefined>()
    const done = deferred.promise.then(() => {})
    const resolveDone = () => deferred.resolve(undefined)
    const rejectDone = deferred.reject

    const timer = setTimeout(() => {
      pendingDeletes.delete(key)
      const request =
        scope === 'self' ? api.chat.hideMessage(convId, messageId) : api.chat.recallMessage(convId, messageId)
      request.then(
        () => {
          if (scope === 'self') $applyHidden({ conversationId: convId, messageId })
          else $applyRecalled({ conversationId: convId, messageId })
          void chatSync.request()
          resolveDone()
        },
        (err: unknown) => {
          restore()
          rejectDone(err)
        },
      )
    }, DELETE_UNDO_MS)
    pendingDeletes.set(key, { timer, restore, resolve: resolveDone })

    const undo = (): boolean => {
      const entry = pendingDeletes.get(key)
      if (!entry) return false
      clearTimeout(entry.timer)
      pendingDeletes.delete(key)
      entry.restore()
      entry.resolve()
      return true
    }

    return { undo, done }
  }

  async function $createPrivate(userId: number): Promise<ConversationDetail> {
    const detail = await api.chat.createPrivateConversation({ userId }, { meta: { silent: true } })
    details.value = { ...details.value, [detail.id]: detail }
    const uid = cacheUserId()
    if (uid > 0) void chatCache.putDetail(uid, detail).catch(warnCache)
    if (!conversations.value.some((c) => c.id === detail.id)) {
      await chatSync.request()
      patchListFromDetail(detail)
    } else {
      patchListFromDetail(detail)
    }
    return detail
  }

  function bumpUnread(conv: Conversation) {
    conv.unreadCount = (conv.unreadCount ?? 0) + 1
  }

  function persistConversationAndMessages(uid: number, conv: Conversation | undefined, msgs: Message[]) {
    if (uid <= 0) return
    if (msgs.length) void chatCache.addMessages(uid, msgs).catch(warnCache)
    if (conv) void chatCache.putConversation(uid, conv).catch(warnCache)
  }

  function $applyEdited(msg: Message) {
    if (!msg || typeof msg.id !== 'number') return
    const convId = msg.conversationId
    const list = messagesByConv.value[convId]
    if (list?.some((m) => m.id === msg.id)) {
      const next = list.map((m) => (m.id === msg.id ? { ...m, ...msg } : m))
      messagesByConv.value = { ...messagesByConv.value, [convId]: next }
    }
    const conv = conversations.value.find((c) => c.id === convId)
    if (conv?.lastMessage?.id === msg.id) {
      conv.lastMessage.text = msg.recalledAt ? '' : msg.text
      conv.lastMessage.kind = msg.kind
      conv.lastMessage.editedAt = msg.editedAt
    }
    const uid = cacheUserId()
    if (uid > 0 && chatCache.isOpen()) {
      void chatCache.putMessages(uid, [msg]).catch(warnCache)
      if (conv) void chatCache.putConversation(uid, conv).catch(warnCache)
    }
  }

  function $applyPreference(data: Preference) {
    if (typeof data?.conversationId !== 'number') return
    const id = data.conversationId
    const pinned = !!data.pinned
    const muted = !!data.muted
    const detail = details.value[id]
    if (detail) {
      details.value = { ...details.value, [id]: { ...detail, pinned, muted } }
    }
    const conv = conversations.value.find((c) => c.id === id)
    if (conv) {
      conv.pinned = pinned
      conv.muted = muted
      conversations.value.sort(sortByActivity)
    }
    const uid = cacheUserId()
    if (uid > 0) void chatCache.updatePreference(uid, id, pinned, muted).catch(warnCache)
  }

  function $applyMessage(msg: Message) {
    if (!msg || typeof msg.id !== 'number') return
    const convId = msg.conversationId
    const list = messagesByConv.value[convId] ?? []
    const isNew = !list.some((m) => m.id === msg.id)
    if (isNew) {
      const next = [...list, msg].sort((a, b) => a.id - b.id)
      messagesByConv.value = { ...messagesByConv.value, [convId]: next }
      freshMessageIds.value = { ...freshMessageIds.value, [msg.id]: true }
      const timer = setTimeout(() => {
        freshTimers.delete(msg.id)
        if (!freshMessageIds.value[msg.id]) return
        const nextFresh = { ...freshMessageIds.value }
        Reflect.deleteProperty(nextFresh, msg.id)
        freshMessageIds.value = nextFresh
      }, 600)
      freshTimers.set(msg.id, timer)
    }
    const conv = conversations.value.find((c) => c.id === convId)
    const selfId = useAuthStore().id
    if (!conv) {
      void chatSync.request()
    } else {
      conv.lastMessage = {
        id: msg.id,
        senderId: msg.senderId,
        kind: msg.kind,
        text: msg.recalledAt ? '' : msg.text,
        recalledAt: msg.recalledAt,
        editedAt: msg.editedAt,
        createdAt: msg.createdAt,
      }
      conv.lastMessageAt = msg.createdAt
      if (isNew && msg.senderId !== selfId && activeId.value !== convId) bumpUnread(conv)
      conversations.value.sort(sortByActivity)
    }
    const uid = cacheUserId()
    if (uid > 0) {
      const targetConv = conversations.value.find((c) => c.id === convId)
      persistConversationAndMessages(uid, targetConv, [msg])
    }
    if (activeId.value === convId && msg.senderId !== selfId && isNew) {
      void $markRead(convId, msg.id)
    }
  }

  function $applyRecalled(data: { conversationId?: number; messageId?: number }) {
    if (typeof data?.conversationId !== 'number' || typeof data?.messageId !== 'number') return
    const { conversationId, messageId } = data
    const now = new Date().toISOString()
    const list = messagesByConv.value[conversationId]
    const target = list?.find((m) => m.id === messageId)
    if (target) {
      target.text = ''
      target.entities = []
      target.attachments = []
      target.sticker = null as never
      target.recalledAt = target.recalledAt || now
    }
    if (list) {
      for (const msg of list) {
        if (msg.replyTo?.id !== messageId) continue
        msg.replyTo.recalledAt = msg.replyTo.recalledAt || now
        msg.replyTo.text = ''
        msg.replyTo.sticker = null as never
        msg.replyTo.attachments = []
      }
      messagesByConv.value = { ...messagesByConv.value, [conversationId]: [...list] }
    }
    const conv = conversations.value.find((c) => c.id === conversationId)
    if (conv?.lastMessage?.id === messageId) {
      conv.lastMessage.text = ''
      conv.lastMessage.recalledAt = conv.lastMessage.recalledAt || now
    }
    const uid = cacheUserId()
    if (uid > 0) {
      const updated = (list ?? []).filter((m) => m.id === messageId || m.replyTo?.id === messageId)
      void (async () => {
        const cached = await chatCache.getMessages(uid, [messageId])
        const oldAtts: number[] = []
        for (const msg of cached) {
          for (const att of msg.attachments ?? []) oldAtts.push(att.id)
        }
        if (oldAtts.length) await mediaCache.removeAttachments(uid, oldAtts).catch(warnCache)
        if (updated.length) await chatCache.putMessages(uid, updated)
        if (conv) await chatCache.putConversation(uid, conv)
      })().catch(warnCache)
    }
  }

  function $applyHidden(data: { conversationId?: number; messageId?: number }) {
    if (typeof data?.conversationId !== 'number' || typeof data?.messageId !== 'number') return
    const { conversationId, messageId } = data
    const list = messagesByConv.value[conversationId]
    if (list?.some((m) => m.id === messageId)) {
      messagesByConv.value = {
        ...messagesByConv.value,
        [conversationId]: list.filter((m) => m.id !== messageId),
      }
    }
    const conv = conversations.value.find((c) => c.id === conversationId)
    if (conv?.lastMessage?.id === messageId) {
      void chatSync.request()
    }
    const uid = cacheUserId()
    if (uid > 0) {
      void (async () => {
        const cached = await chatCache.getMessages(uid, [messageId])
        const attIds: number[] = []
        for (const msg of cached) {
          for (const att of msg.attachments ?? []) attIds.push(att.id)
        }
        if (attIds.length) await mediaCache.removeAttachments(uid, attIds).catch(warnCache)
        await chatCache.removeMessages(uid, [messageId])
      })().catch(warnCache)
    }
  }

  function $applyRead(data: { conversationId?: number; userId?: number; messageId?: number }) {
    if (
      typeof data?.conversationId !== 'number' ||
      typeof data?.userId !== 'number' ||
      typeof data?.messageId !== 'number'
    ) {
      return
    }
    const { conversationId, userId, messageId } = data
    const detail = details.value[conversationId]
    if (detail) {
      const members = (detail.members ?? []).map((member) =>
        member.user.id === userId
          ? { ...member, lastReadMessageId: Math.max(member.lastReadMessageId ?? 0, messageId) }
          : member,
      )
      details.value = { ...details.value, [conversationId]: { ...detail, members } }
    }
    if (userId === useAuthStore().id) {
      const conv = conversations.value.find((c) => c.id === conversationId)
      if (conv) conv.unreadCount = 0
    }
    const uid = cacheUserId()
    if (uid > 0) void chatCache.updateReceipt(uid, conversationId, userId, messageId).catch(warnCache)
  }

  function $onConversationChanged(_data: { conversationId?: number }) {
    void chatSync.request()
  }

  function persistConversationRemoved(convId: number) {
    const uid = cacheUserId()
    if (uid <= 0) return
    void (async () => {
      const attachments = await chatCache.conversationAttachmentIds(uid, convId)
      await chatCache.deleteConversation(uid, convId)
      if (attachments.length) await mediaCache.removeAttachments(uid, attachments).catch(warnCache)
    })().catch(warnCache)
  }

  function $onConversationRemoved(data: { conversationId?: number }) {
    if (typeof data?.conversationId !== 'number') return
    const id = data.conversationId
    conversations.value = conversations.value.filter((c) => c.id !== id)
    conversationsTotal.value = Math.max(0, conversationsTotal.value - 1)
    const nextDetails = { ...details.value }
    Reflect.deleteProperty(nextDetails, id)
    details.value = nextDetails
    const nextMessages = { ...messagesByConv.value }
    Reflect.deleteProperty(nextMessages, id)
    messagesByConv.value = nextMessages
    persistConversationRemoved(id)
    if (activeId.value === id) {
      activeId.value = null
      void navigateTo({ name: 'chats' })
    }
  }

  function $setTyping(conversationId: number, userId: number) {
    typing.value = { ...typing.value, [conversationId]: { userId, at: Date.now() } }
    clearTimeout(typingTimers.get(conversationId))
    typingTimers.set(
      conversationId,
      setTimeout(() => {
        const entry = typing.value[conversationId]
        if (!entry || Date.now() - entry.at >= 3900) {
          const next = { ...typing.value }
          Reflect.deleteProperty(next, conversationId)
          typing.value = next
        }
        typingTimers.delete(conversationId)
      }, 4000),
    )
  }

  function typingUser(conversationId: number): number | null {
    const entry = typing.value[conversationId]
    if (!entry || Date.now() - entry.at > 4000) return null
    return entry.userId
  }

  async function $resync() {
    await chatSync.request()
  }

  async function $syncNow() {
    await chatSync.request()
  }

  function $applySync(out: ChatSyncOut) {
    const selfId = useAuthStore().id
    for (const cs of out.conversations ?? []) {
      if (cs.removed) {
        $onConversationRemoved({ conversationId: cs.conversationId })
        continue
      }
      if (cs.resetHistory) {
        const nextMessages = { ...messagesByConv.value }
        Reflect.deleteProperty(nextMessages, cs.conversationId)
        messagesByConv.value = nextMessages
        const nextHasMore = { ...hasMoreByConv.value }
        Reflect.deleteProperty(nextHasMore, cs.conversationId)
        hasMoreByConv.value = nextHasMore
        const nextHasNewer = { ...hasNewerByConv.value }
        Reflect.deleteProperty(nextHasNewer, cs.conversationId)
        hasNewerByConv.value = nextHasNewer
      }
      if (cs.item) {
        const item = cs.item
        const index = conversations.value.findIndex((c) => c.id === cs.conversationId)
        if (index >= 0) {
          const next = [...conversations.value]
          next[index] = item
          conversations.value = next
        } else {
          conversations.value = [...conversations.value, item]
        }
        conversations.value.sort(sortByActivity)
      }
      if (cs.detail) {
        details.value = { ...details.value, [cs.conversationId]: cs.detail }
      } else if (cs.resetHistory) {
        const nextDetails = { ...details.value }
        Reflect.deleteProperty(nextDetails, cs.conversationId)
        details.value = nextDetails
      }
    }
    const readTargets = new Map<number, number>()
    for (const ms of out.messages ?? []) {
      const list = messagesByConv.value[ms.conversationId]
      if (ms.removed) {
        if (list?.some((m) => m.id === ms.messageId)) {
          messagesByConv.value = {
            ...messagesByConv.value,
            [ms.conversationId]: list.filter((m) => m.id !== ms.messageId),
          }
        }
        continue
      }
      const msg = ms.message
      if (!msg || !list) continue
      const exists = list.some((m) => m.id === msg.id)
      const next = exists ? list.map((m) => (m.id === msg.id ? msg : m)) : [...list, msg].sort((a, b) => a.id - b.id)
      messagesByConv.value = { ...messagesByConv.value, [ms.conversationId]: next }
      if (activeId.value === ms.conversationId) {
        hasNewerByConv.value = { ...hasNewerByConv.value, [ms.conversationId]: false }
        if (!exists && msg.senderId !== selfId) {
          readTargets.set(ms.conversationId, Math.max(readTargets.get(ms.conversationId) ?? 0, msg.id))
        }
      }
    }
    for (const user of out.profiles ?? []) $applyUserProfile(user, false)
    if (typeof out.total === 'number') conversationsTotal.value = out.total
    for (const [convId, msgId] of readTargets) void $markRead(convId, msgId)
  }

  function $reset() {
    conversations.value = []
    conversationsTotal.value = 0
    activeId.value = null
    details.value = {}
    messagesByConv.value = {}
    hasMoreByConv.value = {}
    hasNewerByConv.value = {}
    loadingMessages.value = {}
    typing.value = {}
    freshMessageIds.value = {}
    for (const timer of typingTimers.values()) clearTimeout(timer)
    typingTimers.clear()
    for (const timer of freshTimers.values()) clearTimeout(timer)
    freshTimers.clear()
    for (const entry of pendingDeletes.values()) {
      clearTimeout(entry.timer)
      entry.resolve()
    }
    pendingDeletes.clear()
  }

  function $applyUserProfile(user: PublicUser, persist = true) {
    if (!user || typeof user.id !== 'number') return
    let conversationsChanged = false
    const nextConversations = conversations.value.map((conv) => {
      if (conv.peer?.id !== user.id) return conv
      conversationsChanged = true
      return {
        ...conv,
        peer: { ...conv.peer, ...user },
        title: user.nickname,
        avatar: user.avatar,
      }
    })
    if (conversationsChanged) conversations.value = nextConversations

    let detailsChanged = false
    const nextDetails = { ...details.value }
    for (const key of Object.keys(details.value)) {
      const id = Number(key)
      const detail = details.value[id]
      if (!detail) continue
      let next = detail
      if (detail.peer?.id === user.id) {
        next = {
          ...next,
          peer: { ...next.peer, ...user },
          title: user.nickname,
          avatar: user.avatar,
        }
      }
      if (detail.members?.some((m) => m.user.id === user.id)) {
        next = {
          ...next,
          members: next.members.map((m) => (m.user.id === user.id ? { ...m, user: { ...m.user, ...user } } : m)),
        }
      }
      if (next !== detail) {
        nextDetails[id] = next
        detailsChanged = true
      }
    }
    if (detailsChanged) details.value = nextDetails

    let messagesChanged = false
    const nextMessages = { ...messagesByConv.value }
    for (const key of Object.keys(messagesByConv.value)) {
      const id = Number(key)
      const list = messagesByConv.value[id]
      if (!list) continue
      let listChanged = false
      const mapped = list.map((m) => {
        let next = m
        if (m.sender && m.sender.id === user.id) {
          next = {
            ...next,
            sender: { ...m.sender, nickname: user.nickname, avatar: user.avatar },
          }
        }
        if (m.replyTo && m.replyTo.sender && m.replyTo.sender.id === user.id) {
          next = {
            ...next,
            replyTo: {
              ...m.replyTo,
              sender: { ...m.replyTo.sender, nickname: user.nickname, avatar: user.avatar },
            },
          }
        }
        if (next !== m) listChanged = true
        return next
      })
      if (listChanged) {
        nextMessages[id] = mapped
        messagesChanged = true
      }
    }
    if (messagesChanged) messagesByConv.value = nextMessages

    if (persist) {
      const uid = cacheUserId()
      if (uid > 0) void chatCache.putProfiles(uid, [user]).catch(warnCache)
    }
  }

  return {
    conversations,
    conversationsTotal,
    conversationsLoading,
    conversationsHasMore,
    activeId,
    details,
    messagesByConv,
    hasMoreByConv,
    hasNewerByConv,
    loadingMessages,
    typing,
    freshMessageIds,
    activeMessages,
    activeHasMore,
    activeHasNewer,
    activeMessagesLoading,
    $hydrate,
    $loadConversations,
    $loadDetail,
    $loadMessages,
    $loadAround,
    $loadNewer,
    $loadActiveConversation,
    $sendMessage,
    $editMessage,
    $forward,
    $acceptGroupInvitation,
    $declineGroupInvitation,
    $setPreference,
    $markRead,
    $recall,
    $hide,
    $hideConversation,
    $deleteMessage,
    $createPrivate,
    $applyMessage,
    $applyEdited,
    $applyPreference,
    $applyRecalled,
    $applyHidden,
    $applyRead,
    $applySync,
    $onConversationChanged,
    $onConversationRemoved,
    $setTyping,
    typingUser,
    $resync,
    $syncNow,
    $applyUserProfile,
    $reset,
  }
})

export type ChatPeer = PublicUser
export type ChatGroupInfo = ConversationGroupInfo
