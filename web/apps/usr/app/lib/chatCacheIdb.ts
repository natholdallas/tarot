import { openDB } from 'idb'
import type { DBSchema, IDBPDatabase } from 'idb'
import type { Conversation, ConversationDetail, Message, PublicUser } from '@sdk/client/usr'
import type { CachedMedia, CachedPage, ChatCacheDriver, PageKey } from './chatCache'

interface KvRow {
  key: string
  value: string
}

interface ConversationRow {
  userId: number
  id: number
  item: Conversation
}

interface DetailRow {
  userId: number
  conversationId: number
  detail: ConversationDetail
}

interface MessageRow {
  userId: number
  id: number
  conversationId: number
  message: Message
}

interface PageRow {
  userId: number
  conversationId: number
  pageKey: string
  page: CachedPage
}

interface ProfileRow {
  userId: number
  id: number
  profile: PublicUser
}

interface MediaRow extends CachedMedia {
  userId: number
}

interface ChatDB extends DBSchema {
  kv: { key: string; value: KvRow }
  conversations: {
    key: [number, number]
    value: ConversationRow
    indexes: { user: number }
  }
  details: {
    key: [number, number]
    value: DetailRow
    indexes: { user: number }
  }
  messages: {
    key: [number, number]
    value: MessageRow
    indexes: { user: number; byConv: [number, number, number] }
  }
  pages: {
    key: [number, number, string]
    value: PageRow
    indexes: { user: number; byConv: [number, number] }
  }
  profiles: {
    key: [number, number]
    value: ProfileRow
    indexes: { user: number }
  }
  media: {
    key: [number, number]
    value: MediaRow
    indexes: { user: number }
  }
}

const DB_NAME = 'tarot-chat'
const DB_VERSION = 1

function sortByActivity(a: Conversation, b: Conversation): number {
  if (!!a.pinned !== !!b.pinned) return a.pinned ? -1 : 1
  const at = a.lastMessageAt ? Date.parse(a.lastMessageAt) : 0
  const bt = b.lastMessageAt ? Date.parse(b.lastMessageAt) : 0
  return bt - at || b.id - a.id
}

export class IdbChatCacheDriver implements ChatCacheDriver {
  private db: IDBPDatabase<ChatDB> | null = null

  async open(): Promise<void> {
    if (this.db) return
    this.db = await openDB<ChatDB>(DB_NAME, DB_VERSION, {
      upgrade(db) {
        db.createObjectStore('kv', { keyPath: 'key' })
        const conversations = db.createObjectStore('conversations', { keyPath: ['userId', 'id'] })
        conversations.createIndex('user', 'userId')
        const details = db.createObjectStore('details', { keyPath: ['userId', 'conversationId'] })
        details.createIndex('user', 'userId')
        const messages = db.createObjectStore('messages', { keyPath: ['userId', 'id'] })
        messages.createIndex('user', 'userId')
        messages.createIndex('byConv', ['userId', 'conversationId', 'id'])
        const pages = db.createObjectStore('pages', { keyPath: ['userId', 'conversationId', 'pageKey'] })
        pages.createIndex('user', 'userId')
        pages.createIndex('byConv', ['userId', 'conversationId'])
        const profiles = db.createObjectStore('profiles', { keyPath: ['userId', 'id'] })
        profiles.createIndex('user', 'userId')
        const media = db.createObjectStore('media', { keyPath: ['userId', 'attachmentId'] })
        media.createIndex('user', 'userId')
      },
    })
    if (typeof navigator !== 'undefined' && navigator.storage?.persist) {
      try {
        await navigator.storage.persist()
      } catch {
        // Persistence is a hint; private mode or older browsers may reject it.
      }
    }
  }

  private requireDB(): IDBPDatabase<ChatDB> {
    if (!this.db) throw new Error('indexeddb cache is not open')
    return this.db
  }

  async readKv(key: string): Promise<string | null> {
    const row = await this.requireDB().get('kv', key)
    return row ? row.value : null
  }

  async writeKv(key: string, value: string): Promise<void> {
    await this.requireDB().put('kv', { key, value })
  }

  async deleteKvPrefix(prefix: string): Promise<void> {
    const db = this.requireDB()
    const tx = db.transaction('kv', 'readwrite')
    const store = tx.objectStore('kv')
    const keys = await store.getAllKeys()
    for (const key of keys) {
      if (key.startsWith(prefix)) await store.delete(key)
    }
    await tx.done
  }

  async listConversations(userId: number): Promise<Conversation[]> {
    const rows = await this.requireDB().getAllFromIndex('conversations', 'user', userId)
    return rows.map((row) => row.item).sort(sortByActivity)
  }

  async getConversation(userId: number, id: number): Promise<Conversation | null> {
    const row = await this.requireDB().get('conversations', [userId, id])
    return row ? row.item : null
  }

  async putConversation(userId: number, item: Conversation): Promise<void> {
    await this.requireDB().put('conversations', { userId, id: item.id, item })
  }

  async deleteConversation(userId: number, id: number): Promise<void> {
    const db = this.requireDB()
    const tx = db.transaction(['conversations', 'details', 'messages', 'pages'], 'readwrite')
    await tx.objectStore('conversations').delete([userId, id])
    await tx.objectStore('details').delete([userId, id])
    const pages = await tx
      .objectStore('pages')
      .index('byConv')
      .getAllKeys(IDBKeyRange.only([userId, id]))
    for (const key of pages) await tx.objectStore('pages').delete(key)
    const messages = await tx
      .objectStore('messages')
      .index('byConv')
      .getAllKeys(IDBKeyRange.bound([userId, id, 0], [userId, id, Number.MAX_SAFE_INTEGER]))
    for (const key of messages) await tx.objectStore('messages').delete(key)
    await tx.done
  }

  async getDetail(userId: number, id: number): Promise<ConversationDetail | null> {
    const row = await this.requireDB().get('details', [userId, id])
    return row ? row.detail : null
  }

  async putDetail(userId: number, detail: ConversationDetail): Promise<void> {
    await this.requireDB().put('details', { userId, conversationId: detail.id, detail })
  }

  async deleteDetail(userId: number, id: number): Promise<void> {
    await this.requireDB().delete('details', [userId, id])
  }

  async putMessages(userId: number, msgs: Message[]): Promise<void> {
    const db = this.requireDB()
    const tx = db.transaction('messages', 'readwrite')
    for (const message of msgs) {
      await tx.store.put({ userId, id: message.id, conversationId: message.conversationId, message })
    }
    await tx.done
  }

  async getMessages(userId: number, ids: number[]): Promise<Message[]> {
    const db = this.requireDB()
    const tx = db.transaction('messages', 'readonly')
    const out: Message[] = []
    for (const id of ids) {
      const row = await tx.store.get([userId, id])
      if (row) out.push(row.message)
    }
    await tx.done
    return out.sort((a, b) => a.id - b.id)
  }

  async listMessages(
    userId: number,
    convId: number,
    q: { before?: number; after?: number; limit: number },
  ): Promise<Message[]> {
    const db = this.requireDB()
    const range = IDBKeyRange.bound([userId, convId, 0], [userId, convId, Number.MAX_SAFE_INTEGER])
    const rows = await db.getAllFromIndex('messages', 'byConv', range)
    let messages = rows.map((row) => row.message).sort((a, b) => a.id - b.id)
    if (q.before) messages = messages.filter((m) => m.id < q.before!)
    if (q.after) messages = messages.filter((m) => m.id > q.after!)
    if (q.after) return messages.slice(0, q.limit)
    return messages.slice(-q.limit)
  }

  async deleteMessages(userId: number, ids: number[]): Promise<void> {
    const db = this.requireDB()
    const tx = db.transaction('messages', 'readwrite')
    for (const id of ids) await tx.store.delete([userId, id])
    await tx.done
  }

  async deleteConversationMessages(userId: number, convId: number): Promise<void> {
    const db = this.requireDB()
    const tx = db.transaction('messages', 'readwrite')
    const keys = await tx.store
      .index('byConv')
      .getAllKeys(IDBKeyRange.bound([userId, convId, 0], [userId, convId, Number.MAX_SAFE_INTEGER]))
    for (const key of keys) await tx.store.delete(key)
    await tx.done
  }

  async getPage(userId: number, convId: number, key: PageKey): Promise<CachedPage | null> {
    const row = await this.requireDB().get('pages', [userId, convId, key])
    return row ? row.page : null
  }

  async putPage(userId: number, convId: number, key: PageKey, page: CachedPage): Promise<void> {
    await this.requireDB().put('pages', { userId, conversationId: convId, pageKey: key, page })
  }

  async listPages(userId: number, convId: number): Promise<Record<string, CachedPage>> {
    const rows = await this.requireDB().getAllFromIndex('pages', 'byConv', IDBKeyRange.only([userId, convId]))
    const out: Record<string, CachedPage> = {}
    for (const row of rows) out[row.pageKey] = row.page
    return out
  }

  async deletePages(userId: number, convId: number): Promise<void> {
    const db = this.requireDB()
    const tx = db.transaction('pages', 'readwrite')
    const keys = await tx.store.index('byConv').getAllKeys(IDBKeyRange.only([userId, convId]))
    for (const key of keys) await tx.store.delete(key)
    await tx.done
  }

  async getProfiles(userId: number, ids: number[]): Promise<PublicUser[]> {
    const db = this.requireDB()
    const tx = db.transaction('profiles', 'readonly')
    const out: PublicUser[] = []
    for (const id of ids) {
      const row = await tx.store.get([userId, id])
      if (row) out.push(row.profile)
    }
    await tx.done
    return out
  }

  async putProfiles(userId: number, users: PublicUser[]): Promise<void> {
    const db = this.requireDB()
    const tx = db.transaction('profiles', 'readwrite')
    for (const profile of users) {
      await tx.store.put({ userId, id: profile.id, profile })
    }
    await tx.done
  }

  async listProfiles(userId: number): Promise<PublicUser[]> {
    const rows = await this.requireDB().getAllFromIndex('profiles', 'user', userId)
    return rows.map((row) => row.profile)
  }

  async getMedia(userId: number, attachmentId: number): Promise<CachedMedia | null> {
    const row = await this.requireDB().get('media', [userId, attachmentId])
    if (!row) return null
    return {
      attachmentId: row.attachmentId,
      kind: row.kind,
      size: row.size,
      mime: row.mime,
      name: row.name,
      lastAccessMs: row.lastAccessMs,
      storageKey: row.storageKey,
    }
  }

  async listMedia(userId: number): Promise<CachedMedia[]> {
    const rows = await this.requireDB().getAllFromIndex('media', 'user', userId)
    return rows.map((row) => ({
      attachmentId: row.attachmentId,
      kind: row.kind,
      size: row.size,
      mime: row.mime,
      name: row.name,
      lastAccessMs: row.lastAccessMs,
      storageKey: row.storageKey,
    }))
  }

  async putMedia(userId: number, entry: CachedMedia): Promise<void> {
    await this.requireDB().put('media', { ...entry, userId })
  }

  async touchMedia(userId: number, attachmentId: number, lastAccessMs: number): Promise<void> {
    const db = this.requireDB()
    const row = await db.get('media', [userId, attachmentId])
    if (!row) return
    await db.put('media', { ...row, lastAccessMs })
  }

  async deleteMedia(userId: number, attachmentIds: number[]): Promise<void> {
    const db = this.requireDB()
    const tx = db.transaction('media', 'readwrite')
    for (const id of attachmentIds) await tx.store.delete([userId, id])
    await tx.done
  }

  async clearUser(userId: number): Promise<void> {
    const db = this.requireDB()
    const stores = ['conversations', 'details', 'messages', 'pages', 'profiles', 'media'] as const
    const tx = db.transaction([...stores, 'kv'], 'readwrite')
    for (const name of stores) {
      const store = tx.objectStore(name)
      const keys = await store.index('user').getAllKeys(IDBKeyRange.only(userId))
      for (const key of keys) await store.delete(key)
    }
    const kv = tx.objectStore('kv')
    const prefix = `user:${userId}:`
    for (const key of await kv.getAllKeys()) {
      if (key.startsWith(prefix)) await kv.delete(key)
    }
    await tx.done
  }
}
