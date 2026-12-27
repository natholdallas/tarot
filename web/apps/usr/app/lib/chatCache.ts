import type {
  ChatSyncOut,
  Conversation,
  ConversationDetail,
  ConversationMember,
  ConversationsPage,
  Config,
  Message,
  MessageSender,
  PublicUser,
} from '@sdk/client/usr'

export type PageKey = 'latest' | `before:${number}` | `after:${number}` | `around:${number}`

export interface CachedPage {
  ids: number[]
  hasMore: boolean
  hasMoreNewer: boolean
}

export interface CachedMedia {
  attachmentId: number
  kind: string
  size: number
  mime: string
  name: string
  lastAccessMs: number
  storageKey: string
}

export interface ChatCacheDriver {
  open(): Promise<void>
  readKv(key: string): Promise<string | null>
  writeKv(key: string, value: string): Promise<void>
  deleteKvPrefix(prefix: string): Promise<void>
  listConversations(userId: number): Promise<Conversation[]>
  getConversation(userId: number, id: number): Promise<Conversation | null>
  putConversation(userId: number, item: Conversation): Promise<void>
  deleteConversation(userId: number, id: number): Promise<void>
  getDetail(userId: number, id: number): Promise<ConversationDetail | null>
  putDetail(userId: number, detail: ConversationDetail): Promise<void>
  deleteDetail(userId: number, id: number): Promise<void>
  putMessages(userId: number, msgs: Message[]): Promise<void>
  getMessages(userId: number, ids: number[]): Promise<Message[]>
  listMessages(
    userId: number,
    convId: number,
    q: { before?: number; after?: number; limit: number },
  ): Promise<Message[]>
  deleteMessages(userId: number, ids: number[]): Promise<void>
  deleteConversationMessages(userId: number, convId: number): Promise<void>
  getPage(userId: number, convId: number, key: PageKey): Promise<CachedPage | null>
  putPage(userId: number, convId: number, key: PageKey, page: CachedPage): Promise<void>
  listPages(userId: number, convId: number): Promise<Record<string, CachedPage>>
  deletePages(userId: number, convId: number): Promise<void>
  getProfiles(userId: number, ids: number[]): Promise<PublicUser[]>
  putProfiles(userId: number, users: PublicUser[]): Promise<void>
  listProfiles(userId: number): Promise<PublicUser[]>
  getMedia(userId: number, attachmentId: number): Promise<CachedMedia | null>
  listMedia(userId: number): Promise<CachedMedia[]>
  putMedia(userId: number, entry: CachedMedia): Promise<void>
  touchMedia(userId: number, attachmentId: number, lastAccessMs: number): Promise<void>
  deleteMedia(userId: number, attachmentIds: number[]): Promise<void>
  clearUser(userId: number): Promise<void>
}

export const MESSAGE_PAGE_SIZE = 20

const LATEST_PAGE_LIMIT = 20

function sortConversations(a: Conversation, b: Conversation): number {
  if (!!a.pinned !== !!b.pinned) return a.pinned ? -1 : 1
  const at = a.lastMessageAt ? Date.parse(a.lastMessageAt) : 0
  const bt = b.lastMessageAt ? Date.parse(b.lastMessageAt) : 0
  return bt - at || b.id - a.id
}

function isTauri(): boolean {
  return typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window
}

let driver: ChatCacheDriver | null = null
let tail: Promise<void> = Promise.resolve()

// The boot plugin announces the user whose cache is being opened so store
// entry points can wait for owner binding and hydration before reading.
let readyPromise: Promise<undefined> = Promise.resolve(undefined)
let readyUserId = 0
let readyResolve: (() => void) | null = null

export function beginCacheInit(userId: number): void {
  readyUserId = userId
  const { promise, resolve } = Promise.withResolvers<undefined>()
  readyPromise = promise
  readyResolve = () => resolve(undefined)
}

export function completeCacheInit(userId: number): void {
  if (readyUserId !== userId) return
  readyResolve?.()
  readyResolve = null
}

export async function waitCacheReady(userId: number): Promise<void> {
  if (readyUserId === userId) await readyPromise
}

function requireDriver(): ChatCacheDriver {
  if (!driver) throw new Error('chat cache is not open')
  return driver
}

function serial<T>(fn: (drv: ChatCacheDriver) => Promise<T>): Promise<T> {
  const run = tail.then(
    () => fn(requireDriver()),
    () => fn(requireDriver()),
  )
  tail = run.then(
    () => undefined,
    () => undefined,
  )
  return run
}

async function readThrough<T>(fn: (drv: ChatCacheDriver) => Promise<T>): Promise<T> {
  await tail
  return fn(requireDriver())
}

function emptyProfile(id: number, patch: Partial<PublicUser> = {}): PublicUser {
  return {
    id,
    tarotNo: patch.tarotNo ?? 0,
    username: patch.username ?? '',
    nickname: patch.nickname ?? '',
    avatar: patch.avatar ?? '',
    bio: patch.bio ?? '',
    birthday: patch.birthday ?? '',
  }
}

function profilePatchOfSender(sender: MessageSender | null | undefined): PublicUser | null {
  if (!sender || typeof sender.id !== 'number' || sender.id <= 0) return null
  return emptyProfile(sender.id, { nickname: sender.nickname, avatar: sender.avatar })
}

function profilePatchesOfMessages(msgs: Message[]): PublicUser[] {
  const byID = new Map<number, PublicUser>()
  for (const msg of msgs) {
    const sender = profilePatchOfSender(msg.sender)
    if (sender) byID.set(sender.id, sender)
    const replySender = profilePatchOfSender(msg.replyTo?.sender)
    if (replySender) byID.set(replySender.id, replySender)
  }
  return [...byID.values()]
}

function profilePatchesOfDetail(detail: ConversationDetail): PublicUser[] {
  const byID = new Map<number, PublicUser>()
  if (detail.peer) byID.set(detail.peer.id, detail.peer)
  for (const member of detail.members ?? []) {
    if (member.user && typeof member.user.id === 'number') byID.set(member.user.id, member.user)
  }
  return [...byID.values()]
}

async function mergeAndPutProfiles(drv: ChatCacheDriver, userId: number, patches: PublicUser[]): Promise<void> {
  if (!patches.length) return
  const ids = patches.map((p) => p.id)
  const existing = await drv.getProfiles(userId, ids)
  const byID = new Map(existing.map((p) => [p.id, p]))
  const merged: PublicUser[] = []
  for (const patch of patches) {
    const current = byID.get(patch.id)
    if (current) {
      merged.push({
        ...current,
        nickname: patch.nickname || current.nickname,
        avatar: patch.avatar || current.avatar,
        username: patch.username || current.username,
        bio: patch.bio || current.bio,
        birthday: patch.birthday || current.birthday,
        tarotNo: patch.tarotNo || current.tarotNo,
      })
    } else {
      merged.push(patch)
    }
  }
  await drv.putProfiles(userId, merged)
}

function applyMessageOverlay(msg: Message, byID: Map<number, PublicUser>): Message {
  let next = msg
  const senderProfile = msg.sender ? byID.get(msg.sender.id) : undefined
  if (senderProfile && msg.sender) {
    next = { ...next, sender: { ...msg.sender, nickname: senderProfile.nickname, avatar: senderProfile.avatar } }
  }
  const replySender = msg.replyTo?.sender
  const replyProfile = replySender ? byID.get(replySender.id) : undefined
  if (replyProfile && msg.replyTo && replySender) {
    next = {
      ...next,
      replyTo: {
        ...msg.replyTo,
        sender: { ...replySender, nickname: replyProfile.nickname, avatar: replyProfile.avatar },
      },
    }
  }
  return next
}

function applyConversationOverlay(item: Conversation, byID: Map<number, PublicUser>): Conversation {
  const peer = item.peer
  const profile = peer ? byID.get(peer.id) : undefined
  if (!peer || !profile) return item
  return {
    ...item,
    peer: { ...peer, ...profile },
    title: profile.nickname,
    avatar: profile.avatar,
  }
}

function applyDetailOverlay(detail: ConversationDetail, byID: Map<number, PublicUser>): ConversationDetail {
  const peerProfile = detail.peer ? byID.get(detail.peer.id) : undefined
  const members = detail.members ?? []
  const nextMembers: ConversationMember[] = members.map((member) => {
    const profile = byID.get(member.user.id)
    if (!profile) return member
    return { ...member, user: { ...member.user, ...profile } }
  })
  if (!peerProfile && nextMembers === members) return detail
  let next: ConversationDetail = { ...detail, members: nextMembers }
  if (detail.peer && peerProfile) {
    next = {
      ...next,
      peer: { ...detail.peer, ...peerProfile },
      title: peerProfile.nickname,
      avatar: peerProfile.avatar,
    }
  }
  return next
}

async function filterPagesForRemovedMessage(
  drv: ChatCacheDriver,
  userId: number,
  convId: number,
  messageIds: number[],
): Promise<void> {
  if (!messageIds.length) return
  const pages = await drv.listPages(userId, convId)
  await deleteEmptyPages(drv, userId, convId, pages, new Set(messageIds))
}

async function deleteEmptyPages(
  drv: ChatCacheDriver,
  userId: number,
  convId: number,
  pages: Record<string, CachedPage>,
  removed: Set<number>,
): Promise<void> {
  const keptPages: Record<string, CachedPage> = {}
  for (const [key, page] of Object.entries(pages)) {
    const kept = {
      ...page,
      ids: page.ids.filter((id) => !removed.has(id)),
    }
    if (kept.ids.length > 0) keptPages[key] = kept
  }
  await drv.deletePages(userId, convId)
  for (const [key, page] of Object.entries(keptPages)) {
    await drv.putPage(userId, convId, key as PageKey, page)
  }
}

async function touchLatestPage(
  drv: ChatCacheDriver,
  userId: number,
  convId: number,
  addedIds: number[],
): Promise<void> {
  if (!addedIds.length) return
  const existing = await drv.getPage(userId, convId, 'latest')
  let ids: number[]
  if (existing) {
    const merged = new Set<number>([...existing.ids, ...addedIds])
    ids = [...merged].sort((a, b) => a - b).slice(-LATEST_PAGE_LIMIT)
  } else {
    const latest = await drv.listMessages(userId, convId, { limit: LATEST_PAGE_LIMIT })
    ids = latest.map((m) => m.id)
    if (!ids.length) ids = [...addedIds].sort((a, b) => a - b).slice(-LATEST_PAGE_LIMIT)
  }
  await drv.putPage(userId, convId, 'latest', { ids, hasMore: true, hasMoreNewer: false })
}

async function seedConversationsSerial(
  drv: ChatCacheDriver,
  userId: number,
  data: ConversationsPage,
  page?: number,
): Promise<void> {
  for (const item of data.content ?? []) {
    await drv.putConversation(userId, item)
    if (item.peer) await mergeAndPutProfiles(drv, userId, [item.peer])
  }
  await drv.writeKv(`user:${userId}:conv_page`, String(page ?? 1))
  await drv.writeKv(`user:${userId}:conv_total`, String(data.total ?? 0))
}

export const chatCache = {
  async open(impl?: ChatCacheDriver): Promise<void> {
    if (impl) {
      driver = impl
      await impl.open()
      tail = Promise.resolve()
      return
    }
    if (isTauri()) {
      const { SqliteChatCacheDriver } = await import('./chatCacheSqlite')
      driver = new SqliteChatCacheDriver()
    } else {
      const { IdbChatCacheDriver } = await import('./chatCacheIdb')
      driver = new IdbChatCacheDriver()
    }
    await driver.open()
    tail = Promise.resolve()
  },

  close(): void {
    driver = null
    tail = Promise.resolve()
  },

  isOpen(): boolean {
    return driver !== null
  },

  readKv(key: string): Promise<string | null> {
    return readThrough((drv) => drv.readKv(key))
  },

  writeKv(key: string, value: string): Promise<void> {
    return serial((drv) => drv.writeKv(key, value))
  },

  deleteKvPrefix(prefix: string): Promise<void> {
    return serial((drv) => drv.deleteKvPrefix(prefix))
  },

  async listConversations(userId: number): Promise<Conversation[]> {
    return readThrough(async (drv) => {
      const items = await drv.listConversations(userId)
      const profiles = new Map((await drv.listProfiles(userId)).map((p) => [p.id, p]))
      return items.map((item) => applyConversationOverlay(item, profiles)).sort(sortConversations)
    })
  },

  async getConversation(userId: number, id: number): Promise<Conversation | null> {
    return readThrough(async (drv) => {
      const item = await drv.getConversation(userId, id)
      if (!item?.peer) return item
      const profiles = await drv.getProfiles(userId, [item.peer.id])
      return applyConversationOverlay(item, new Map(profiles.map((p) => [p.id, p])))
    })
  },

  putConversation(userId: number, item: Conversation): Promise<void> {
    return serial(async (drv) => {
      await drv.putConversation(userId, item)
      if (item.peer) await mergeAndPutProfiles(drv, userId, [item.peer])
    })
  },

  deleteConversation(userId: number, id: number): Promise<void> {
    return serial((drv) => drv.deleteConversation(userId, id))
  },

  conversationAttachmentIds(userId: number, convId: number): Promise<number[]> {
    return readThrough(async (drv) => {
      const msgs = await drv.listMessages(userId, convId, { limit: Number.MAX_SAFE_INTEGER })
      const ids: number[] = []
      for (const msg of msgs) {
        for (const att of msg.attachments ?? []) ids.push(att.id)
      }
      return ids
    })
  },

  async getDetail(userId: number, id: number): Promise<ConversationDetail | null> {
    return readThrough(async (drv) => {
      const detail = await drv.getDetail(userId, id)
      if (!detail) return detail
      const profiles = new Map((await drv.listProfiles(userId)).map((p) => [p.id, p]))
      return applyDetailOverlay(detail, profiles)
    })
  },

  putDetail(userId: number, detail: ConversationDetail): Promise<void> {
    return serial(async (drv) => {
      await drv.putDetail(userId, detail)
      await mergeAndPutProfiles(drv, userId, profilePatchesOfDetail(detail))
    })
  },

  async getMessages(userId: number, ids: number[]): Promise<Message[]> {
    return readThrough(async (drv) => {
      const msgs = await drv.getMessages(userId, ids)
      const profiles = new Map((await drv.listProfiles(userId)).map((p) => [p.id, p]))
      return msgs.map((m) => applyMessageOverlay(m, profiles))
    })
  },

  async listMessages(
    userId: number,
    convId: number,
    q: { before?: number; after?: number; limit: number },
  ): Promise<Message[]> {
    return readThrough(async (drv) => {
      const msgs = await drv.listMessages(userId, convId, q)
      const profiles = new Map((await drv.listProfiles(userId)).map((p) => [p.id, p]))
      return msgs.map((m) => applyMessageOverlay(m, profiles))
    })
  },

  putMessages(userId: number, msgs: Message[]): Promise<void> {
    return serial(async (drv) => {
      if (!msgs.length) return
      await drv.putMessages(userId, msgs)
      await mergeAndPutProfiles(drv, userId, profilePatchesOfMessages(msgs))
    })
  },

  // Writes newly arrived messages and folds their IDs into the latest page so
  // an offline open shows them even before a fresh page fetch.
  addMessages(userId: number, msgs: Message[]): Promise<void> {
    return serial(async (drv) => {
      if (!msgs.length) return
      await drv.putMessages(userId, msgs)
      await mergeAndPutProfiles(drv, userId, profilePatchesOfMessages(msgs))
      const byConv = new Map<number, number[]>()
      for (const msg of msgs) {
        const list = byConv.get(msg.conversationId) ?? []
        list.push(msg.id)
        byConv.set(msg.conversationId, list)
      }
      for (const [convId, ids] of byConv) {
        await touchLatestPage(drv, userId, convId, ids)
      }
    })
  },

  removeMessages(userId: number, ids: number[]): Promise<void> {
    return serial(async (drv) => {
      if (!ids.length) return
      const existing = await drv.getMessages(userId, ids)
      const byConv = new Map<number, number[]>()
      for (const msg of existing) {
        const list = byConv.get(msg.conversationId) ?? []
        list.push(msg.id)
        byConv.set(msg.conversationId, list)
      }
      for (const [convId, convIds] of byConv) {
        const pages = await drv.listPages(userId, convId)
        await deleteEmptyPages(drv, userId, convId, pages, new Set(convIds))
      }
      await drv.deleteMessages(userId, ids)
    })
  },

  cachePageData(userId: number, convId: number, key: PageKey, page: CachedPage, msgs: Message[]): Promise<void> {
    return serial(async (drv) => {
      if (msgs.length) {
        await drv.putMessages(userId, msgs)
        await mergeAndPutProfiles(drv, userId, profilePatchesOfMessages(msgs))
      }
      await drv.putPage(userId, convId, key, page)
    })
  },

  getPage(userId: number, convId: number, key: PageKey): Promise<CachedPage | null> {
    return readThrough((drv) => drv.getPage(userId, convId, key))
  },

  putPage(userId: number, convId: number, key: PageKey, page: CachedPage): Promise<void> {
    return serial((drv) => drv.putPage(userId, convId, key, page))
  },

  listPages(userId: number, convId: number): Promise<Record<string, CachedPage>> {
    return readThrough((drv) => drv.listPages(userId, convId))
  },

  deletePages(userId: number, convId: number): Promise<void> {
    return serial((drv) => drv.deletePages(userId, convId))
  },

  getProfiles(userId: number, ids: number[]): Promise<PublicUser[]> {
    return readThrough((drv) => drv.getProfiles(userId, ids))
  },

  listProfiles(userId: number): Promise<PublicUser[]> {
    return readThrough((drv) => drv.listProfiles(userId))
  },

  putProfiles(userId: number, users: PublicUser[]): Promise<void> {
    return serial((drv) => drv.putProfiles(userId, users))
  },

  getMedia(userId: number, attachmentId: number): Promise<CachedMedia | null> {
    return readThrough((drv) => drv.getMedia(userId, attachmentId))
  },

  listMedia(userId: number): Promise<CachedMedia[]> {
    return readThrough((drv) => drv.listMedia(userId))
  },

  putMedia(userId: number, entry: CachedMedia): Promise<void> {
    return serial((drv) => drv.putMedia(userId, entry))
  },

  touchMedia(userId: number, attachmentId: number, lastAccessMs: number): Promise<void> {
    return serial((drv) => drv.touchMedia(userId, attachmentId, lastAccessMs))
  },

  deleteMedia(userId: number, attachmentIds: number[]): Promise<void> {
    return serial((drv) => drv.deleteMedia(userId, attachmentIds))
  },

  clearUser(userId: number): Promise<void> {
    return serial((drv) => drv.clearUser(userId))
  },

  purgeUser(userId: number): Promise<void> {
    return serial(async (drv) => {
      const owner = await drv.readKv('owner')
      if (owner === String(userId)) await drv.deleteKvPrefix('owner')
      await drv.deleteKvPrefix(`user:${userId}:`)
      await drv.clearUser(userId)
    })
  },

  readCursor(userId: number): Promise<string | null> {
    return readThrough((drv) => drv.readKv(`user:${userId}:cursor`))
  },

  writeCursor(userId: number, cursor: number): Promise<void> {
    return serial((drv) => drv.writeKv(`user:${userId}:cursor`, String(cursor)))
  },

  readConvTotal(userId: number): Promise<number | null> {
    return readThrough(async (drv) => {
      const raw = await drv.readKv(`user:${userId}:conv_total`)
      if (raw === null) return null
      const n = Number(raw)
      return Number.isFinite(n) ? n : null
    })
  },

  writeConvTotal(userId: number, total: number): Promise<void> {
    return serial((drv) => drv.writeKv(`user:${userId}:conv_total`, String(total)))
  },

  async readConfig(userId: number): Promise<Config | null> {
    return readThrough(async (drv) => {
      const raw = await drv.readKv(`user:${userId}:config`)
      if (!raw) return null
      try {
        return JSON.parse(raw) as Config
      } catch {
        return null
      }
    })
  },

  writeConfig(userId: number, config: Config): Promise<void> {
    return serial((drv) => drv.writeKv(`user:${userId}:config`, JSON.stringify(config)))
  },

  async readSelf(userId: number): Promise<PublicUser | null> {
    return readThrough(async (drv) => {
      const raw = await drv.readKv(`user:${userId}:self`)
      if (!raw) return null
      try {
        return JSON.parse(raw) as PublicUser
      } catch {
        return null
      }
    })
  },

  writeSelf(userId: number, user: PublicUser): Promise<void> {
    return serial((drv) => drv.writeKv(`user:${userId}:self`, JSON.stringify(user)))
  },

  applySync(userId: number, out: ChatSyncOut): Promise<void> {
    return serial(async (drv) => {
      for (const cs of out.conversations ?? []) {
        if (cs.removed) {
          await drv.deleteConversation(userId, cs.conversationId)
          continue
        }
        if (cs.resetHistory) {
          await drv.deleteConversationMessages(userId, cs.conversationId)
          await drv.deletePages(userId, cs.conversationId)
          await drv.deleteDetail(userId, cs.conversationId)
        }
        if (cs.item) {
          await drv.putConversation(userId, cs.item)
          if (cs.item.peer) await mergeAndPutProfiles(drv, userId, [cs.item.peer])
        }
        if (cs.detail) {
          await drv.putDetail(userId, cs.detail)
          await mergeAndPutProfiles(drv, userId, profilePatchesOfDetail(cs.detail))
        }
      }
      for (const ms of out.messages ?? []) {
        if (ms.removed) {
          await filterPagesForRemovedMessage(drv, userId, ms.conversationId, [ms.messageId])
          await drv.deleteMessages(userId, [ms.messageId])
          continue
        }
        if (ms.message) {
          await drv.putMessages(userId, [ms.message])
          await mergeAndPutProfiles(drv, userId, profilePatchesOfMessages([ms.message]))
          await touchLatestPage(drv, userId, ms.conversationId, [ms.message.id])
        }
      }
      if (out.profiles?.length) {
        await drv.putProfiles(userId, out.profiles)
      }
      await drv.writeKv(`user:${userId}:cursor`, String(out.cursor))
      await drv.writeKv(`user:${userId}:conv_total`, String(out.total))
    })
  },

  applySeed(userId: number, data: ConversationsPage, cursor: number): Promise<void> {
    return serial(async (drv) => {
      await seedConversationsSerial(drv, userId, data)
      await drv.writeKv(`user:${userId}:cursor`, String(cursor))
    })
  },

  seedConversations(userId: number, data: ConversationsPage, page: number): Promise<void> {
    return serial((drv) => seedConversationsSerial(drv, userId, data, page))
  },

  readConvPage(userId: number): Promise<number> {
    return readThrough(async (drv) => {
      const raw = await drv.readKv(`user:${userId}:conv_page`)
      const n = raw === null ? 1 : Number(raw)
      return Number.isFinite(n) && n >= 1 ? n : 1
    })
  },

  writeConvPage(userId: number, page: number): Promise<void> {
    return serial((drv) => drv.writeKv(`user:${userId}:conv_page`, String(page)))
  },

  async updateReceipt(userId: number, convId: number, targetUserId: number, messageId: number): Promise<void> {
    return serial(async (drv) => {
      const detail = await drv.getDetail(userId, convId)
      if (detail) {
        const members = (detail.members ?? []).map((member) =>
          member.user.id === targetUserId
            ? { ...member, lastReadMessageId: Math.max(member.lastReadMessageId ?? 0, messageId) }
            : member,
        )
        await drv.putDetail(userId, { ...detail, members })
      }
      if (targetUserId === userId) {
        const item = await drv.getConversation(userId, convId)
        if (item) await drv.putConversation(userId, { ...item, unreadCount: 0 })
      }
    })
  },

  async updatePreference(userId: number, convId: number, pinned: boolean, muted: boolean): Promise<void> {
    return serial(async (drv) => {
      const detail = await drv.getDetail(userId, convId)
      if (detail) {
        await drv.putDetail(userId, { ...detail, pinned, muted })
      }
      const item = await drv.getConversation(userId, convId)
      if (item) {
        await drv.putConversation(userId, { ...item, pinned, muted })
      }
    })
  },
}
