import type { Conversation, ConversationDetail, Message, PublicUser } from '@sdk/client/usr'
import type { CachedMedia, CachedPage, ChatCacheDriver, PageKey } from './chatCache'
import type Database from '@tauri-apps/plugin-sql'

type SqlDatabase = Database

function sortByActivity(a: Conversation, b: Conversation): number {
  if (!!a.pinned !== !!b.pinned) return a.pinned ? -1 : 1
  const at = a.lastMessageAt ? Date.parse(a.lastMessageAt) : 0
  const bt = b.lastMessageAt ? Date.parse(b.lastMessageAt) : 0
  return bt - at || b.id - a.id
}

interface KvRow {
  value: string
}

interface JsonRow {
  data: string
}

interface PageRow {
  page_key: string
  page: string
}

interface MediaRow {
  attachment_id: number
  kind: string
  size: number
  mime: string
  name: string
  last_access_ms: number
  storage_key: string
}

const SQL_PLACEHOLDER_CHUNK = 200

function placeholders(count: number): string {
  return Array.from({ length: count }, () => '?').join(', ')
}

export class SqliteChatCacheDriver implements ChatCacheDriver {
  private db: SqlDatabase | null = null

  async open(): Promise<void> {
    if (this.db) return
    // The SQL plugin only exists inside the Tauri shell; importing it lazily
    // keeps the web build from loading a native-only module.
    const { default: Database } = await import('@tauri-apps/plugin-sql')
    this.db = await Database.load('sqlite:tarot-chat.db')
  }

  private requireDB(): SqlDatabase {
    if (!this.db) throw new Error('sqlite cache is not open')
    return this.db
  }

  async readKv(key: string): Promise<string | null> {
    const rows = await this.requireDB().select<KvRow[]>('SELECT value FROM chat_kv WHERE key = ?', [key])
    return rows[0]?.value ?? null
  }

  async writeKv(key: string, value: string): Promise<void> {
    await this.requireDB().execute(
      'INSERT INTO chat_kv (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value',
      [key, value],
    )
  }

  async deleteKvPrefix(prefix: string): Promise<void> {
    await this.requireDB().execute('DELETE FROM chat_kv WHERE key LIKE ?', [`${prefix}%`])
  }

  async listConversations(userId: number): Promise<Conversation[]> {
    const rows = await this.requireDB().select<JsonRow[]>(
      'SELECT item AS data FROM chat_conversations WHERE user_id = ?',
      [userId],
    )
    return rows.map((row) => JSON.parse(row.data) as Conversation).sort(sortByActivity)
  }

  async getConversation(userId: number, id: number): Promise<Conversation | null> {
    const rows = await this.requireDB().select<JsonRow[]>(
      'SELECT item AS data FROM chat_conversations WHERE user_id = ? AND id = ?',
      [userId, id],
    )
    return rows[0] ? (JSON.parse(rows[0].data) as Conversation) : null
  }

  async putConversation(userId: number, item: Conversation): Promise<void> {
    await this.requireDB().execute(
      'INSERT INTO chat_conversations (user_id, id, item) VALUES (?, ?, ?) ON CONFLICT(user_id, id) DO UPDATE SET item = excluded.item',
      [userId, item.id, JSON.stringify(item)],
    )
  }

  async deleteConversation(userId: number, id: number): Promise<void> {
    const db = this.requireDB()
    await db.execute('DELETE FROM chat_messages WHERE user_id = ? AND conversation_id = ?', [userId, id])
    await db.execute('DELETE FROM chat_pages WHERE user_id = ? AND conversation_id = ?', [userId, id])
    await db.execute('DELETE FROM chat_details WHERE user_id = ? AND conversation_id = ?', [userId, id])
    await db.execute('DELETE FROM chat_conversations WHERE user_id = ? AND id = ?', [userId, id])
  }

  async getDetail(userId: number, id: number): Promise<ConversationDetail | null> {
    const rows = await this.requireDB().select<JsonRow[]>(
      'SELECT detail AS data FROM chat_details WHERE user_id = ? AND conversation_id = ?',
      [userId, id],
    )
    return rows[0] ? (JSON.parse(rows[0].data) as ConversationDetail) : null
  }

  async putDetail(userId: number, detail: ConversationDetail): Promise<void> {
    await this.requireDB().execute(
      'INSERT INTO chat_details (user_id, conversation_id, detail) VALUES (?, ?, ?) ON CONFLICT(user_id, conversation_id) DO UPDATE SET detail = excluded.detail',
      [userId, detail.id, JSON.stringify(detail)],
    )
  }

  async deleteDetail(userId: number, id: number): Promise<void> {
    await this.requireDB().execute('DELETE FROM chat_details WHERE user_id = ? AND conversation_id = ?', [userId, id])
  }

  async putMessages(userId: number, msgs: Message[]): Promise<void> {
    const db = this.requireDB()
    for (const message of msgs) {
      await db.execute(
        'INSERT INTO chat_messages (user_id, id, conversation_id, message) VALUES (?, ?, ?, ?) ON CONFLICT(user_id, id) DO UPDATE SET conversation_id = excluded.conversation_id, message = excluded.message',
        [userId, message.id, message.conversationId, JSON.stringify(message)],
      )
    }
  }

  async getMessages(userId: number, ids: number[]): Promise<Message[]> {
    if (!ids.length) return []
    const db = this.requireDB()
    const out: Message[] = []
    for (let i = 0; i < ids.length; i += SQL_PLACEHOLDER_CHUNK) {
      const chunk = ids.slice(i, i + SQL_PLACEHOLDER_CHUNK)
      const rows = await db.select<JsonRow[]>(
        `SELECT message AS data FROM chat_messages WHERE user_id = ? AND id IN (${placeholders(chunk.length)})`,
        [userId, ...chunk],
      )
      for (const row of rows) out.push(JSON.parse(row.data) as Message)
    }
    return out.sort((a, b) => a.id - b.id)
  }

  async listMessages(
    userId: number,
    convId: number,
    q: { before?: number; after?: number; limit: number },
  ): Promise<Message[]> {
    const db = this.requireDB()
    let rows: JsonRow[]
    if (q.before) {
      rows = await db.select<JsonRow[]>(
        'SELECT message AS data FROM chat_messages WHERE user_id = ? AND conversation_id = ? AND id < ? ORDER BY id DESC LIMIT ?',
        [userId, convId, q.before, q.limit],
      )
      rows.reverse()
    } else if (q.after) {
      rows = await db.select<JsonRow[]>(
        'SELECT message AS data FROM chat_messages WHERE user_id = ? AND conversation_id = ? AND id > ? ORDER BY id ASC LIMIT ?',
        [userId, convId, q.after, q.limit],
      )
    } else {
      rows = await db.select<JsonRow[]>(
        'SELECT message AS data FROM chat_messages WHERE user_id = ? AND conversation_id = ? ORDER BY id DESC LIMIT ?',
        [userId, convId, q.limit],
      )
      rows.reverse()
    }
    return rows.map((row) => JSON.parse(row.data) as Message)
  }

  async deleteMessages(userId: number, ids: number[]): Promise<void> {
    if (!ids.length) return
    const db = this.requireDB()
    for (let i = 0; i < ids.length; i += SQL_PLACEHOLDER_CHUNK) {
      const chunk = ids.slice(i, i + SQL_PLACEHOLDER_CHUNK)
      await db.execute(`DELETE FROM chat_messages WHERE user_id = ? AND id IN (${placeholders(chunk.length)})`, [
        userId,
        ...chunk,
      ])
    }
  }

  async deleteConversationMessages(userId: number, convId: number): Promise<void> {
    await this.requireDB().execute('DELETE FROM chat_messages WHERE user_id = ? AND conversation_id = ?', [
      userId,
      convId,
    ])
  }

  async getPage(userId: number, convId: number, key: PageKey): Promise<CachedPage | null> {
    const rows = await this.requireDB().select<JsonRow[]>(
      'SELECT page AS data FROM chat_pages WHERE user_id = ? AND conversation_id = ? AND page_key = ?',
      [userId, convId, key],
    )
    return rows[0] ? (JSON.parse(rows[0].data) as CachedPage) : null
  }

  async putPage(userId: number, convId: number, key: PageKey, page: CachedPage): Promise<void> {
    await this.requireDB().execute(
      'INSERT INTO chat_pages (user_id, conversation_id, page_key, page) VALUES (?, ?, ?, ?) ON CONFLICT(user_id, conversation_id, page_key) DO UPDATE SET page = excluded.page',
      [userId, convId, key, JSON.stringify(page)],
    )
  }

  async listPages(userId: number, convId: number): Promise<Record<string, CachedPage>> {
    const rows = await this.requireDB().select<PageRow[]>(
      'SELECT page_key, page FROM chat_pages WHERE user_id = ? AND conversation_id = ?',
      [userId, convId],
    )
    const out: Record<string, CachedPage> = {}
    for (const row of rows) out[row.page_key] = JSON.parse(row.page) as CachedPage
    return out
  }

  async deletePages(userId: number, convId: number): Promise<void> {
    await this.requireDB().execute('DELETE FROM chat_pages WHERE user_id = ? AND conversation_id = ?', [userId, convId])
  }

  async getProfiles(userId: number, ids: number[]): Promise<PublicUser[]> {
    if (!ids.length) return []
    const db = this.requireDB()
    const out: PublicUser[] = []
    for (let i = 0; i < ids.length; i += SQL_PLACEHOLDER_CHUNK) {
      const chunk = ids.slice(i, i + SQL_PLACEHOLDER_CHUNK)
      const rows = await db.select<JsonRow[]>(
        `SELECT profile AS data FROM chat_profiles WHERE user_id = ? AND id IN (${placeholders(chunk.length)})`,
        [userId, ...chunk],
      )
      for (const row of rows) out.push(JSON.parse(row.data) as PublicUser)
    }
    return out
  }

  async putProfiles(userId: number, users: PublicUser[]): Promise<void> {
    const db = this.requireDB()
    for (const profile of users) {
      await db.execute(
        'INSERT INTO chat_profiles (user_id, id, profile) VALUES (?, ?, ?) ON CONFLICT(user_id, id) DO UPDATE SET profile = excluded.profile',
        [userId, profile.id, JSON.stringify(profile)],
      )
    }
  }

  async listProfiles(userId: number): Promise<PublicUser[]> {
    const rows = await this.requireDB().select<JsonRow[]>(
      'SELECT profile AS data FROM chat_profiles WHERE user_id = ?',
      [userId],
    )
    return rows.map((row) => JSON.parse(row.data) as PublicUser)
  }

  async getMedia(userId: number, attachmentId: number): Promise<CachedMedia | null> {
    const rows = await this.requireDB().select<MediaRow[]>(
      'SELECT attachment_id, kind, size, mime, name, last_access_ms, storage_key FROM chat_media WHERE user_id = ? AND attachment_id = ?',
      [userId, attachmentId],
    )
    const row = rows[0]
    if (!row) return null
    return {
      attachmentId: row.attachment_id,
      kind: row.kind,
      size: row.size,
      mime: row.mime,
      name: row.name,
      lastAccessMs: row.last_access_ms,
      storageKey: row.storage_key,
    }
  }

  async listMedia(userId: number): Promise<CachedMedia[]> {
    const rows = await this.requireDB().select<MediaRow[]>(
      'SELECT attachment_id, kind, size, mime, name, last_access_ms, storage_key FROM chat_media WHERE user_id = ?',
      [userId],
    )
    return rows.map((row) => ({
      attachmentId: row.attachment_id,
      kind: row.kind,
      size: row.size,
      mime: row.mime,
      name: row.name,
      lastAccessMs: row.last_access_ms,
      storageKey: row.storage_key,
    }))
  }

  async putMedia(userId: number, entry: CachedMedia): Promise<void> {
    await this.requireDB().execute(
      'INSERT INTO chat_media (user_id, attachment_id, kind, size, mime, name, last_access_ms, storage_key) VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(user_id, attachment_id) DO UPDATE SET kind = excluded.kind, size = excluded.size, mime = excluded.mime, name = excluded.name, last_access_ms = excluded.last_access_ms, storage_key = excluded.storage_key',
      [
        userId,
        entry.attachmentId,
        entry.kind,
        entry.size,
        entry.mime,
        entry.name,
        entry.lastAccessMs,
        entry.storageKey,
      ],
    )
  }

  async touchMedia(userId: number, attachmentId: number, lastAccessMs: number): Promise<void> {
    await this.requireDB().execute('UPDATE chat_media SET last_access_ms = ? WHERE user_id = ? AND attachment_id = ?', [
      lastAccessMs,
      userId,
      attachmentId,
    ])
  }

  async deleteMedia(userId: number, attachmentIds: number[]): Promise<void> {
    if (!attachmentIds.length) return
    const db = this.requireDB()
    for (let i = 0; i < attachmentIds.length; i += SQL_PLACEHOLDER_CHUNK) {
      const chunk = attachmentIds.slice(i, i + SQL_PLACEHOLDER_CHUNK)
      await db.execute(
        `DELETE FROM chat_media WHERE user_id = ? AND attachment_id IN (${placeholders(chunk.length)})`,
        [userId, ...chunk],
      )
    }
  }

  async clearUser(userId: number): Promise<void> {
    const db = this.requireDB()
    await db.execute('DELETE FROM chat_conversations WHERE user_id = ?', [userId])
    await db.execute('DELETE FROM chat_details WHERE user_id = ?', [userId])
    await db.execute('DELETE FROM chat_messages WHERE user_id = ?', [userId])
    await db.execute('DELETE FROM chat_pages WHERE user_id = ?', [userId])
    await db.execute('DELETE FROM chat_profiles WHERE user_id = ?', [userId])
    await db.execute('DELETE FROM chat_media WHERE user_id = ?', [userId])
    await db.execute('DELETE FROM chat_kv WHERE key LIKE ?', [`user:${userId}:%`])
  }
}
