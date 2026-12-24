import { RealtimeClient } from '~/lib/realtime'
import type { RealtimeStatus } from '~/lib/realtime'

export const useRealtimeStore = defineStore('realtime', () => {
  const status = ref<RealtimeStatus>('disconnected')
  let client: RealtimeClient | null = null
  let off: (() => void) | null = null
  const lastTyping = new Map<number, number>()

  function handleEvent(event: { type: string; data: unknown }) {
    const chat = useChatStore()
    const contact = useContactStore()
    switch (event.type) {
      case 'message.new':
        chat.$applyMessage(event.data as never)
        break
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
      case 'friend.changed':
        void contact.$refresh()
        break
      case 'typing': {
        const data = event.data as { conversationId?: number; userId?: number }
        if (typeof data.conversationId === 'number' && typeof data.userId === 'number') {
          chat.$setTyping(data.conversationId, data.userId)
        }
        break
      }
      case 'resync':
        void chat.$resync()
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
