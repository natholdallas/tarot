import { api } from '@sdk/client/usr'
import type {
  Conversation,
  ConversationDetail,
  ConversationGroupInfo,
  Message,
  MessageEditIn,
  MessageIn,
  PublicUser,
} from '@sdk/client/usr'

type TypingEntry = { userId: number; at: number }
type Preference = { conversationId?: number; pinned?: boolean; muted?: boolean }

const MESSAGE_PAGE_SIZE = 20

function sortByActivity(a: Conversation, b: Conversation) {
  if (!!a.pinned !== !!b.pinned) return a.pinned ? -1 : 1
  const at = a.lastMessageAt ? Date.parse(a.lastMessageAt) : 0
  const bt = b.lastMessageAt ? Date.parse(b.lastMessageAt) : 0
  return bt - at || b.id - a.id
}

export const useChatStore = defineStore('chat', () => {
  const conversations = ref<Conversation[]>([])
  const conversationsTotal = ref(0)
  const conversationsLoading = ref(false)
  let loadedPage = 0

  const activeId = ref<number | null>(null)
  const details = ref<Record<number, ConversationDetail>>({})
  const messagesByConv = ref<Record<number, Message[]>>({})
  const hasMoreByConv = ref<Record<number, boolean>>({})
  const hasNewerByConv = ref<Record<number, boolean>>({})
  const loadingMessages = ref<Record<number, boolean>>({})
  const typing = ref<Record<number, TypingEntry>>({})
  const typingTimers = new Map<number, ReturnType<typeof setTimeout>>()

  const conversationsHasMore = computed(() => conversations.value.length < conversationsTotal.value)
  const activeMessages = computed<Message[]>(() => (activeId.value ? (messagesByConv.value[activeId.value] ?? []) : []))
  const activeHasMore = computed(() => (activeId.value ? !!hasMoreByConv.value[activeId.value] : false))
  const activeHasNewer = computed(() => (activeId.value ? !!hasNewerByConv.value[activeId.value] : false))
  const activeMessagesLoading = computed(() => (activeId.value ? !!loadingMessages.value[activeId.value] : false))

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

  async function $loadConversations(reset = false) {
    if (conversationsLoading.value) return
    if (reset) {
      loadedPage = 0
      conversations.value = []
      conversationsTotal.value = 0
    }
    conversationsLoading.value = true
    try {
      const next = loadedPage + 1
      const data = await api.chat.listConversations({ page: next, size: 30 })
      loadedPage = next
      conversationsTotal.value = data.total
      const incoming = data.content ?? []
      if (next === 1) {
        conversations.value = [...incoming]
      } else {
        const seen = new Set(conversations.value.map((c) => c.id))
        conversations.value.push(...incoming.filter((c) => !seen.has(c.id)))
      }
      conversations.value.sort(sortByActivity)
    } finally {
      conversationsLoading.value = false
    }
  }

  async function $loadDetail(id: number, force = false): Promise<ConversationDetail> {
    if (!force && details.value[id]) return details.value[id]!
    const detail = await api.chat.findConversation(id)
    details.value = { ...details.value, [id]: detail }
    patchListFromDetail(detail)
    return detail
  }

  async function $loadMessages(convId: number, before?: number) {
    if (loadingMessages.value[convId]) return
    loadingMessages.value = { ...loadingMessages.value, [convId]: true }
    try {
      const data = await api.chat.listMessages(
        convId,
        before ? { before, limit: MESSAGE_PAGE_SIZE } : { limit: MESSAGE_PAGE_SIZE },
      )
      const incoming = data.content ?? []
      if (!before) {
        messagesByConv.value = { ...messagesByConv.value, [convId]: [...incoming] }
        hasNewerByConv.value = { ...hasNewerByConv.value, [convId]: false }
      } else {
        const existing = messagesByConv.value[convId] ?? []
        const seen = new Set(existing.map((m) => m.id))
        const merged = [...incoming.filter((m) => !seen.has(m.id)), ...existing].sort((a, b) => a.id - b.id)
        messagesByConv.value = { ...messagesByConv.value, [convId]: merged }
      }
      hasMoreByConv.value = { ...hasMoreByConv.value, [convId]: !!data.hasMore }
    } finally {
      loadingMessages.value = { ...loadingMessages.value, [convId]: false }
    }
  }

  async function $loadActiveConversation(convId: number) {
    activeId.value = convId
    await $loadDetail(convId)
    await $loadMessages(convId)
    const last = activeMessages.value.at(-1)
    if (last) await $markRead(convId, last.id)
  }

  async function $loadAround(convId: number, messageId: number) {
    loadingMessages.value = { ...loadingMessages.value, [convId]: true }
    try {
      const data = await api.chat.listMessages(convId, { around: messageId, limit: 50 })
      messagesByConv.value = { ...messagesByConv.value, [convId]: [...(data.content ?? [])] }
      hasMoreByConv.value = { ...hasMoreByConv.value, [convId]: !!data.hasMore }
      hasNewerByConv.value = { ...hasNewerByConv.value, [convId]: !!data.hasMoreNewer }
    } finally {
      loadingMessages.value = { ...loadingMessages.value, [convId]: false }
    }
  }

  async function $loadNewer(convId: number, afterId: number) {
    if (loadingMessages.value[convId]) return
    loadingMessages.value = { ...loadingMessages.value, [convId]: true }
    try {
      const data = await api.chat.listMessages(convId, { after: afterId, limit: MESSAGE_PAGE_SIZE })
      const incoming = data.content ?? []
      const existing = messagesByConv.value[convId] ?? []
      const seen = new Set(existing.map((m) => m.id))
      const merged = [...existing, ...incoming.filter((m) => !seen.has(m.id))].sort((a, b) => a.id - b.id)
      messagesByConv.value = { ...messagesByConv.value, [convId]: merged }
      hasNewerByConv.value = { ...hasNewerByConv.value, [convId]: !!data.hasMoreNewer }
    } finally {
      loadingMessages.value = { ...loadingMessages.value, [convId]: false }
    }
  }

  async function $sendMessage(convId: number, payload: MessageIn): Promise<Message> {
    const msg = await api.chat.sendMessage(convId, payload)
    $applyMessage(msg)
    return msg
  }

  async function $editMessage(convId: number, messageId: number, body: MessageEditIn): Promise<Message> {
    const msg = await api.chat.editMessage(convId, messageId, body)
    $applyEdited(msg)
    return msg
  }

  async function $forward(targetConvId: number, messageIds: number[]): Promise<Message[]> {
    const out = await api.chat.forwardMessages({ conversationId: targetConvId, messageIds })
    const messages = out.content ?? []
    for (const msg of messages) $applyMessage(msg)
    return messages
  }

  async function $setPreference(convId: number, preference: { pinned: boolean; muted: boolean }) {
    await api.chat.updateConversationPreference(convId, preference)
    $applyPreference({ conversationId: convId, ...preference })
  }

  async function $markRead(convId: number, messageId: number) {
    if (!messageId) return
    try {
      await api.chat.readMessage(convId, { messageId })
    } catch {
      // A transient failure just leaves the unread badge until the next open.
    }
    const conv = conversations.value.find((c) => c.id === convId)
    if (conv) conv.unreadCount = 0
  }

  async function $recall(convId: number, messageId: number) {
    await api.chat.recallMessage(convId, messageId)
    $applyRecalled({ conversationId: convId, messageId })
  }

  async function $hide(convId: number, messageId: number) {
    await api.chat.hideMessage(convId, messageId)
    $applyHidden({ conversationId: convId, messageId })
  }

  async function $createPrivate(userId: number): Promise<ConversationDetail> {
    const detail = await api.chat.createPrivateConversation({ userId })
    details.value = { ...details.value, [detail.id]: detail }
    if (!conversations.value.some((c) => c.id === detail.id)) {
      await $loadConversations(true)
    } else {
      patchListFromDetail(detail)
    }
    return detail
  }

  function bumpUnread(conv: Conversation) {
    conv.unreadCount = (conv.unreadCount ?? 0) + 1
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
  }

  function $applyMessage(msg: Message) {
    if (!msg || typeof msg.id !== 'number') return
    const convId = msg.conversationId
    const list = messagesByConv.value[convId] ?? []
    const isNew = !list.some((m) => m.id === msg.id)
    if (isNew) {
      const next = [...list, msg].sort((a, b) => a.id - b.id)
      messagesByConv.value = { ...messagesByConv.value, [convId]: next }
    }
    const conv = conversations.value.find((c) => c.id === convId)
    const selfId = useAuthStore().id
    if (!conv) {
      void $loadConversations(true)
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
      if (isNew && msg.senderId !== selfId) {
        if (activeId.value === convId) void $markRead(convId, msg.id)
        else bumpUnread(conv)
      }
      conversations.value.sort(sortByActivity)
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
      void $loadConversations(true)
    }
  }

  function $applyRead(data: { conversationId?: number }) {
    if (typeof data?.conversationId !== 'number') return
    const conv = conversations.value.find((c) => c.id === data.conversationId)
    if (conv) conv.unreadCount = 0
  }

  async function $onConversationChanged(data: { conversationId?: number }) {
    if (typeof data?.conversationId !== 'number') return
    const id = data.conversationId
    if (activeId.value === id || details.value[id]) {
      await $loadDetail(id, true).catch(() => undefined)
    }
    await $loadConversations(true).catch(() => undefined)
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
    await $loadConversations(true).catch(() => undefined)
    if (activeId.value) {
      const id = activeId.value
      await $loadDetail(id, true).catch(() => undefined)
      await $loadMessages(id).catch(() => undefined)
      const last = messagesByConv.value[id]?.at(-1)
      if (last) await $markRead(id, last.id)
    }
  }

  function $reset() {
    conversations.value = []
    conversationsTotal.value = 0
    loadedPage = 0
    activeId.value = null
    details.value = {}
    messagesByConv.value = {}
    hasMoreByConv.value = {}
    hasNewerByConv.value = {}
    loadingMessages.value = {}
    typing.value = {}
    for (const timer of typingTimers.values()) clearTimeout(timer)
    typingTimers.clear()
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
    activeMessages,
    activeHasMore,
    activeHasNewer,
    activeMessagesLoading,
    $loadConversations,
    $loadDetail,
    $loadMessages,
    $loadAround,
    $loadNewer,
    $loadActiveConversation,
    $sendMessage,
    $editMessage,
    $forward,
    $setPreference,
    $markRead,
    $recall,
    $hide,
    $createPrivate,
    $applyMessage,
    $applyEdited,
    $applyPreference,
    $applyRecalled,
    $applyHidden,
    $applyRead,
    $onConversationChanged,
    $onConversationRemoved,
    $setTyping,
    typingUser,
    $resync,
    $reset,
  }
})

export type ChatPeer = PublicUser
export type ChatGroupInfo = ConversationGroupInfo
