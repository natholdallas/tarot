import type { Message, PublicUser } from '@sdk/client/usr'
import { RealtimeClient } from '~/lib/realtime'
import type { RealtimeStatus } from '~/lib/realtime'
import { chatSync } from '~/lib/chatSync'
import { notifyNewMessage } from '~/lib/messageNotify'

export const useRealtimeStore = defineStore('realtime', () => {
  const nuxtApp = useNuxtApp()
  const status = ref<RealtimeStatus>('disconnected')
  let client: RealtimeClient | null = null
  let off: (() => void) | null = null
  const lastTyping = new Map<number, number>()

  function handleEvent(event: { type: string; data: unknown }) {
    const chat = useChatStore()
    const contact = useContactStore()
    switch (event.type) {
      case 'message.new':
      case 'message.recalled':
      case 'message.hidden':
      case 'message.edited':
      case 'conversation.preference':
      case 'conversation.read':
      case 'conversation.changed':
      case 'conversation.removed':
      case 'profile.changed':
        // A response already in flight may be older than this event; replay the
        // incremental sync after it lands so the server's final state wins.
        chatSync.markRealtime()
        break
      default:
        break
    }
    switch (event.type) {
      case 'message.new': {
        const msg = event.data as Message
        const isNew = !(chat.messagesByConv[msg.conversationId] ?? []).some((m) => m.id === msg.id)
        chat.$applyMessage(msg)
        if (isNew) void notifyNewMessage(msg, (key) => nuxtApp.$i18n.t(key))
        break
      }
      case 'message.recalled':
        chat.$applyRecalled(event.data as never)
        break
      case 'message.hidden':
        chat.$applyHidden(event.data as never)
        break
      case 'message.edited':
        chat.$applyEdited(event.data as never)
        break
      case 'conversation.preference':
        chat.$applyPreference(event.data as never)
        break
      case 'conversation.read':
        chat.$applyRead(event.data as never)
        break
      case 'conversation.changed':
        chat.$onConversationChanged(event.data as never)
        break
      case 'conversation.removed':
        chat.$onConversationRemoved(event.data as never)
        break
      case 'friend.changed': {
        const data = event.data as { userId?: number; friendId?: number }
        const selfId = useAuthStore().id
        const otherId = data.userId === selfId ? data.friendId : data.userId
        void contact.$refresh()
        if (typeof otherId === 'number' && otherId > 0) {
          void contact.$loadProfile(otherId, true).catch(() => undefined)
        }
        break
      }
      case 'profile.changed': {
        const user = event.data as PublicUser
        if (!user || typeof user.id !== 'number') break
        contact.$applyUserProfile(user)
        chat.$applyUserProfile(user)
        if (useAuthStore().id === user.id) useUserStore().$applyPublicUser(user)
        break
      }
      case 'typing': {
        const data = event.data as { conversationId?: number; userId?: number }
        if (typeof data.conversationId === 'number' && typeof data.userId === 'number') {
          chat.$setTyping(data.conversationId, data.userId)
        }
        break
      }
      case 'resync':
        void chatSync.request()
        void contact.$refresh()
        break
      case 'auth.revoked':
        void useAuthStore().$signOut(true)
        break
      default:
        break
    }
  }

  function connect() {
    if (client) return
    const auth = useAuthStore()
    if (!auth.accessToken || auth.offline) return
    client = new RealtimeClient((next) => {
      status.value = next
    })
    off = client.on(handleEvent)
    client.start()
  }

  function disconnect() {
    off?.()
    off = null
    client?.stop()
    client = null
    status.value = 'disconnected'
  }

  // Sends a typing event at most once every three seconds per conversation.
  function sendTyping(conversationId: number) {
    const now = Date.now()
    const last = lastTyping.get(conversationId) ?? 0
    if (now - last < 3000) return
    lastTyping.set(conversationId, now)
    client?.send({ type: 'typing', data: { conversationId } })
  }

  function $reset() {
    disconnect()
    lastTyping.clear()
  }

  return { status, connect, disconnect, sendTyping, $reset }
})
