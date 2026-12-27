import type { ConversationDetail, Message, PublicUser } from '@sdk/client/usr'

export type ReceiptSummary = { recipients: PublicUser[]; readers: PublicUser[]; unread: PublicUser[] }

export function receiptSummary(detail: ConversationDetail, msg: Message): ReceiptSummary {
  const members = detail.members ?? []
  const createdAt = Date.parse(msg.createdAt)
  const recipients: PublicUser[] = []
  const readers: PublicUser[] = []
  const unread: PublicUser[] = []
  for (const member of members) {
    if (member.user.id === msg.senderId) continue
    if (!Number.isNaN(createdAt)) {
      const joinedAt = Date.parse(member.joinedAt)
      if (!Number.isNaN(joinedAt) && joinedAt > createdAt) continue
    }
    recipients.push(member.user)
    if ((member.lastReadMessageId ?? 0) >= msg.id) readers.push(member.user)
    else unread.push(member.user)
  }
  return { recipients, readers, unread }
}
