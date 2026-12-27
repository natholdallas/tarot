import type { Message } from '@sdk/client/usr'
import { notificationPermission, showNotification } from '~/lib/notify'

type Translate = (key: string) => string

function bodyPreview(msg: Message, t: Translate): string {
  switch (msg.kind) {
    case 'image':
      return `[${t('chat.image.preview')}]`
    case 'video':
      return `[${t('chat.video.preview')}]`
    case 'album':
      return `[${t('chat.album.preview')}]`
    case 'voice':
      return `[${t('chat.voice.preview')}]`
    case 'file': {
      const name = msg.attachments?.[0]?.name
      return name ? name : `[${t('chat.file.preview')}]`
    }
    case 'sticker':
      return `[${t('chat.sticker.preview')}]`
    case 'invitation':
      return t('chat.invitation.preview')
    default: {
      const text = msg.text ?? ''
      return text.length > 80 ? `${text.slice(0, 80)}…` : text
    }
  }
}

export async function notifyNewMessage(msg: Message, t: Translate): Promise<void> {
  const conf = useConfStore()
  if (!conf.notifications) return
  if (useAuthStore().id === msg.senderId) return
  if (msg.recalledAt) return
  const chat = useChatStore()
  const conv = chat.conversations.find((c) => c.id === msg.conversationId)
  if (conv?.muted) return
  if (
    chat.activeId === msg.conversationId &&
    typeof document !== 'undefined' &&
    document.visibilityState === 'visible' &&
    document.hasFocus()
  ) {
    return
  }
  if ((await notificationPermission()) !== 'granted') return
  const title = conv?.title || msg.sender?.nickname || t('app.name')
  let body = bodyPreview(msg, t)
  if (conv?.type === 'group' && msg.sender?.nickname) {
    body = `${msg.sender.nickname}: ${body}`
  }
  await showNotification(title, body, `/chats/${msg.conversationId}`)
}
