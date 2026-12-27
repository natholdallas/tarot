<script setup lang="ts">
import { ArrowLeft, ChevronRight, Forward, Menu, Megaphone, Search, X } from '@lucide/vue'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import type { Message, Sticker } from '@sdk/client/usr'

const props = withDefaults(defineProps<{ conversationId: number; showBack?: boolean }>(), { showBack: false })

const route = useRoute()
const chat = useChatStore()
const contact = useContactStore()
const realtime = useRealtimeStore()
const app = useAppStore()
const stickers = useStickerStore()
const conf = useConfStore()
const { t, locale } = useI18n()

const detail = computed(() => chat.details[props.conversationId])
const messages = computed(() => chat.messagesByConv[props.conversationId] ?? [])
const groupPanelOpen = ref(false)
const privatePanelOpen = ref(false)
const searchOpen = ref(false)
const announcementOpen = ref(false)
const replyTo = ref<Message | null>(null)
const editing = ref<Message | null>(null)
const selecting = ref(false)
const selectedIds = ref<number[]>([])
const forwardOpen = ref(false)
const forwardIds = ref<number[]>([])
const highlightId = ref<number | null>(null)
const stickerSaveOpen = ref(false)
const stickerSaveTarget = ref<Sticker | null>(null)
const deleteTarget = ref<Message | null>(null)
const readTarget = ref<Message | null>(null)
const composerRef = ref<{ insertMention: (member: { id: number; nickname: string }) => void } | null>(null)
const clock = ref(Date.now())
let clockTimer: ReturnType<typeof setInterval> | null = null
let highlightTimer: ReturnType<typeof setTimeout> | null = null
const selfId = computed(() => useAuthStore().id)
const offline = computed(() => useAuthStore().offline)
const myRole = computed(() => detail.value?.role || detail.value?.group?.role || 'member')

const peerRelation = computed(() => {
  const peer = detail.value?.peer
  if (!peer) return 'none'
  return contact.relationOf(peer.id)
})

const isGroupMuted = computed(() => {
  return detail.value?.type === 'group' && !!detail.value.group?.muteAll && myRole.value === 'member'
})

const canSend = computed(() => {
  if (!detail.value || offline.value) return false
  if (detail.value.type === 'private') {
    return !!detail.value.peer && peerRelation.value === 'friend'
  }
  return !isGroupMuted.value
})

const typingLabel = computed(() => {
  const userId = chat.typingUser(props.conversationId)
  if (!userId) return ''
  const member = detail.value?.members.find((m) => m.user.id === userId)
  const name = member?.user.nickname || t('chat.someone')
  return detail.value?.type === 'group' ? t('chat.typing.named', { name }) : t('chat.typing')
})

type Row = { msg: Message; dayLabel: string; showDay: boolean; showName: boolean; showAvatar: boolean }
const rows = computed<Row[]>(() => {
  const list = messages.value
  const out: Row[] = []
  let lastDay = ''
  for (let i = 0; i < list.length; i++) {
    const msg = list[i]!
    const day = dayKey(msg.createdAt)
    const showDay = i === 0 || day !== lastDay
    out.push({
      msg,
      dayLabel: showDay ? formatDay(msg.createdAt) : '',
      showDay,
      showName: detail.value?.type === 'group',
      showAvatar: true,
    })
    lastDay = day
  }
  return out
})

function dayKey(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toDateString()
}

function formatDay(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const now = new Date()
  if (d.toDateString() === now.toDateString()) return t('chat.today')
  return d.toLocaleDateString(locale.value, { year: 'numeric', month: 'short', day: 'numeric' })
}

function isSelf(msg: Message): boolean {
  return msg.senderId === selfId.value
}

function messageAlign(msg: Message): 'start' | 'end' {
  if (!isSelf(msg)) return 'start'
  return conf.chatSelfAlign === 'left' ? 'start' : 'end'
}

function canRecall(msg: Message): boolean {
  if (!detail.value || msg.recalledAt) return false
  if (detail.value.type === 'group' && (myRole.value === 'owner' || detail.value.group?.recallAdmin)) {
    return myRole.value === 'owner' || myRole.value === 'admin'
  }
  if (!isSelf(msg)) return false
  return clock.value - new Date(msg.createdAt).getTime() <= 2 * 60 * 1000
}

function canEdit(msg: Message): boolean {
  if (!detail.value || !isSelf(msg) || msg.recalledAt) return false
  if (!['text', 'image', 'video', 'album'].includes(msg.kind)) return false
  if (detail.value.type === 'group' && detail.value.group?.editAdmin && myRole.value === 'member') return false
  return true
}

function confirmDelete(scope: 'self' | 'all') {
  const target = deleteTarget.value
  deleteTarget.value = null
  if (!target) return
  const { undo, done } = chat.$deleteMessage(target, scope)
  toast(t('chat.delete.pending'), {
    duration: 5000,
    action: {
      label: t('chat.delete.undo'),
      onClick: () => {
        if (undo()) toast.success(t('chat.delete.undone'))
      },
    },
  })
  done.catch(() => toast.error(t('chat.delete.failed')))
}

function openHeader() {
  if (!detail.value) return
  if (detail.value.type === 'private') {
    privatePanelOpen.value = true
  } else {
    groupPanelOpen.value = true
  }
}

function openSearch() {
  groupPanelOpen.value = false
  privatePanelOpen.value = false
  searchOpen.value = true
}

function openRead(msg: Message) {
  readTarget.value = msg
}

function startReply(msg: Message) {
  editing.value = null
  replyTo.value = msg
}

function startEdit(msg: Message) {
  replyTo.value = null
  editing.value = msg
}

function startMention(user: { id: number; nickname: string }) {
  groupPanelOpen.value = false
  composerRef.value?.insertMention(user)
}

function clearReply() {
  replyTo.value = null
}

function clearEdit() {
  editing.value = null
}

function startSelect(msg: Message) {
  if (msg.recalledAt) return
  selecting.value = true
  selectedIds.value = [msg.id]
}

function toggleSelect(msg: Message) {
  if (msg.recalledAt || msg.kind === 'invitation') return
  selectedIds.value = selectedIds.value.includes(msg.id)
    ? selectedIds.value.filter((id) => id !== msg.id)
    : [...selectedIds.value, msg.id]
}

function exitSelect() {
  selecting.value = false
  selectedIds.value = []
}

function openStickerSave(sticker: Sticker) {
  stickerSaveTarget.value = sticker
  stickerSaveOpen.value = true
}

function openForward(msg: Message) {
  if (msg.recalledAt) return
  forwardIds.value = [msg.id]
  forwardOpen.value = true
}

function openForwardSelected() {
  if (!selectedIds.value.length) return
  forwardIds.value = [...selectedIds.value]
  forwardOpen.value = true
}

function onForwarded() {
  exitSelect()
}

let stickerClientId: string | null = null

async function sendSticker(sticker: Sticker) {
  if (offline.value) return
  const clientId = (stickerClientId ??= crypto.randomUUID())
  try {
    await chat.$sendMessage(props.conversationId, {
      clientId,
      text: '',
      entities: [],
      attachmentIds: [],
      stickerId: sticker.id,
      ...(replyTo.value ? { replyToMessageId: replyTo.value.id } : {}),
    })
    stickerClientId = null
    clearReply()
    await onSent()
  } catch {
    toast.error(t('chat.send.failed'))
  }
}

async function jumpToMessage(messageId: number) {
  searchOpen.value = false
  groupPanelOpen.value = false
  privatePanelOpen.value = false
  try {
    await chat.$loadAround(props.conversationId, messageId)
  } catch {
    toast.error(t('chat.search.failed'))
    return
  }
  await nextTick()
  const root = document.querySelector(`[data-chat-scroll="${props.conversationId}"]`)
  const el = root?.querySelector(`[data-message-id="${messageId}"]`)
  if (el instanceof HTMLElement) el.scrollIntoView({ block: 'center', behavior: 'smooth' })
  highlightId.value = messageId
  if (highlightTimer) clearTimeout(highlightTimer)
  highlightTimer = setTimeout(() => {
    highlightId.value = null
    highlightTimer = null
  }, 1500)
}

async function onScroll(event: Event) {
  const el = event.target as HTMLElement
  if (chat.activeMessagesLoading) return
  const first = messages.value[0]
  const last = messages.value.at(-1)
  if (first && el.scrollTop <= 60 && chat.activeHasMore) {
    await chat.$loadMessages(props.conversationId, first.id).catch(() => undefined)
    await nextTick()
    return
  }
  if (last && el.scrollHeight - el.scrollTop - el.clientHeight <= 80 && chat.activeHasNewer) {
    await chat.$loadNewer(props.conversationId, last.id).catch(() => undefined)
  }
}

async function onSent() {
  if (chat.hasNewerByConv[props.conversationId]) {
    await chat.$loadMessages(props.conversationId).catch(() => undefined)
  }
  await nextTick()
  const el = document.querySelector(
    `[data-chat-scroll="${props.conversationId}"] [data-slot="message-scroller-viewport"]`,
  )
  if (el instanceof HTMLElement) el.scrollTop = el.scrollHeight
}

function scrollToBottom() {
  void nextTick(() => {
    const el = document.querySelector(
      `[data-chat-scroll="${props.conversationId}"] [data-slot="message-scroller-viewport"]`,
    )
    if (el instanceof HTMLElement) el.scrollTop = el.scrollHeight
  })
}

watch(
  () => [detail.value?.type, detail.value?.peer?.id, offline.value] as const,
  async ([type, peerId, isOffline]) => {
    if (type === 'private' && peerId && !isOffline) {
      await contact.$loadProfile(peerId).catch(() => undefined)
    }
  },
  { immediate: true },
)

watch(messages, (list) => {
  if (replyTo.value) {
    const target = list.find((m) => m.id === replyTo.value!.id)
    if (!target || target.recalledAt) replyTo.value = null
  }
  if (editing.value) {
    const target = list.find((m) => m.id === editing.value!.id)
    if (!target || target.recalledAt) editing.value = null
  }
})

watch(
  () => props.conversationId,
  () => {
    exitSelect()
    clearReply()
    clearEdit()
    forwardOpen.value = false
    searchOpen.value = false
    groupPanelOpen.value = false
    privatePanelOpen.value = false
    announcementOpen.value = false
    highlightId.value = null
    stickerSaveOpen.value = false
  },
)

watch(
  () => chat.activeId,
  (id) => {
    if (id === props.conversationId) scrollToBottom()
  },
)

onMounted(() => {
  clockTimer = setInterval(() => {
    clock.value = Date.now()
  }, 15000)
  void stickers.$load().catch(() => undefined)
})

onBeforeUnmount(() => {
  if (clockTimer) clearInterval(clockTimer)
  if (highlightTimer) clearTimeout(highlightTimer)
})

function memberCountLabel(): string {
  if (!detail.value) return ''
  if (detail.value.type === 'group') {
    return t('group.members.count', { count: detail.value.group?.memberCount ?? detail.value.members.length })
  }
  return ''
}

void route
</script>

<template>
  <div class="flex h-full min-h-0 flex-col bg-background" :data-chat-scroll="props.conversationId">
    <header class="flex shrink-0 items-center gap-2 border-b bg-card px-3 py-2">
      <button
        v-if="props.showBack"
        type="button"
        class="grid size-10 shrink-0 place-items-center rounded-lg text-muted-foreground transition-[background-color,transform] duration-150 hover:bg-muted active:scale-90 md:hidden"
        :aria-label="$t('chat.back')"
        @click="navigateTo({ name: 'chats' })"
      >
        <ArrowLeft class="size-5" />
      </button>
      <button
        type="button"
        class="flex min-w-0 flex-1 items-center gap-3 rounded-lg px-1 py-1 text-left transition-transform duration-150 active:scale-[0.99]"
        @click="openHeader"
      >
        <UiAvatar class="size-9 shrink-0 border">
          <UiAvatarImage v-if="detail?.avatar" :src="app.mediaUrl(detail.avatar)" alt="" />
          <UiAvatarFallback class="font-heading">{{
            (detail?.title || '?').slice(0, 1).toUpperCase()
          }}</UiAvatarFallback>
        </UiAvatar>
        <div class="min-w-0 flex-1">
          <p class="truncate text-sm font-semibold">{{ detail?.title }}</p>
          <p v-if="detail?.type === 'group'" class="truncate text-[11px] text-muted-foreground">
            {{ memberCountLabel() }}
          </p>
        </div>
        <Menu v-if="detail?.type === 'group'" class="size-4 shrink-0 text-muted-foreground" />
        <ChevronRight v-else class="size-4 shrink-0 text-muted-foreground" />
      </button>
      <button
        type="button"
        class="grid size-9 shrink-0 place-items-center rounded-lg text-muted-foreground transition-[background-color,color,transform] duration-150 hover:bg-muted hover:text-foreground active:scale-90"
        :aria-label="$t('chat.search.history')"
        :title="$t('chat.search.history')"
        @click="openSearch"
      >
        <Search class="size-4" />
      </button>
    </header>

    <button
      v-if="detail?.type === 'group' && detail.group?.announcement"
      type="button"
      class="flex shrink-0 items-center gap-2 border-b bg-muted/40 px-3 py-1.5 text-left text-xs transition-colors hover:bg-muted/70"
      @click="announcementOpen = true"
    >
      <Megaphone class="size-3.5 shrink-0 text-primary" />
      <span class="truncate text-muted-foreground">{{ detail.group.announcement }}</span>
    </button>

    <div v-if="selecting" class="flex shrink-0 items-center gap-2 border-b bg-muted/40 px-3 py-2">
      <button
        type="button"
        class="grid size-8 place-items-center rounded-lg text-muted-foreground transition-transform duration-150 hover:bg-muted active:scale-90"
        :aria-label="$t('chat.select.cancel')"
        @click="exitSelect"
      >
        <X class="size-4" />
      </button>
      <span class="text-sm font-medium">{{ $t('chat.select.title', { n: selectedIds.length }) }}</span>
    </div>

    <UiMessageScrollerProvider :auto-scroll="true" default-scroll-position="end">
      <UiMessageScrollerViewport class="min-h-0 flex-1 overflow-y-auto px-3 py-3" @scroll="onScroll">
        <UiMessageScrollerContent class="gap-1">
          <template v-if="!messages.length && !chat.activeMessagesLoading">
            <div class="flex flex-1 items-center justify-center py-10 text-xs text-muted-foreground">
              {{ $t('chat.no.messages') }}
            </div>
          </template>
          <UiMessageScrollerItem v-if="messages.length">
            <div class="flex h-8 items-center justify-center text-[11px] text-muted-foreground">
              <UiSpinner v-if="chat.activeMessagesLoading" class="size-4" />
              <span v-else-if="!chat.activeHasMore">{{ $t('chat.top.reached') }}</span>
            </div>
          </UiMessageScrollerItem>
          <UiMessageScrollerItem v-for="row in rows" :key="row.msg.id" :message-id="String(row.msg.id)">
            <MessageItem
              v-if="detail"
              :msg="row.msg"
              :detail="detail"
              :is-self="isSelf(row.msg)"
              :align="messageAlign(row.msg)"
              :show-day="row.showDay"
              :day-label="row.dayLabel"
              :show-name="row.showName"
              :show-avatar="row.showAvatar"
              :selecting="selecting"
              :selected="selectedIds.includes(row.msg.id)"
              :highlighted="highlightId === row.msg.id"
              :can-edit="canEdit(row.msg)"
              :fresh="!!chat.freshMessageIds[row.msg.id]"
              @mention="startMention"
              @reply="startReply"
              @edit="startEdit"
              @forward="openForward"
              @select="startSelect"
              @toggle="toggleSelect"
              @jump="jumpToMessage"
              @save-sticker="openStickerSave"
              @delete="deleteTarget = $event"
              @read="openRead"
            />
          </UiMessageScrollerItem>
        </UiMessageScrollerContent>
      </UiMessageScrollerViewport>
    </UiMessageScrollerProvider>

    <Transition name="fade">
      <div v-if="typingLabel && !selecting" class="shrink-0 px-4 pb-1 text-xs text-muted-foreground">
        {{ typingLabel }}
      </div>
    </Transition>

    <div v-if="selecting" class="flex shrink-0 items-center justify-end border-t bg-card px-3 py-2">
      <UiButton size="sm" :disabled="!selectedIds.length" @click="openForwardSelected">
        <Forward class="size-4" />{{ $t('chat.select.forward') }}
      </UiButton>
    </div>
    <template v-else>
      <div
        v-if="!canSend && !offline"
        class="shrink-0 border-t bg-muted/40 px-4 py-2 text-center text-xs text-muted-foreground"
      >
        {{ isGroupMuted ? $t('chat.group.muted') : $t('chat.not.friends') }}
      </div>
      <ChatComposer
        :key="props.conversationId"
        ref="composerRef"
        :conversation-id="props.conversationId"
        :disabled="!canSend"
        :reply-to="replyTo"
        :editing="editing"
        @sent="onSent"
        @typing="realtime.sendTyping(props.conversationId)"
        @cancel-reply="clearReply"
        @cancel-edit="clearEdit"
        @sticker="sendSticker"
      />
    </template>

    <GroupPanel
      v-if="detail?.type === 'group'"
      v-model:open="groupPanelOpen"
      :detail="detail"
      @mention="startMention"
    />
    <PrivateChatPanel
      v-if="detail?.type === 'private' && detail.peer"
      v-model:open="privatePanelOpen"
      :detail="detail"
    />
    <GroupAnnouncementDialog v-if="detail?.type === 'group'" v-model:open="announcementOpen" :detail="detail" />
    <ChatSearchSheet v-model:open="searchOpen" :conversation-id="props.conversationId" @jump="jumpToMessage" />
    <ForwardDialog v-model:open="forwardOpen" :message-ids="forwardIds" @forwarded="onForwarded" />
    <StickerSaveDialog v-model:open="stickerSaveOpen" :sticker="stickerSaveTarget" />
    <MessageReadDialog
      :open="!!readTarget"
      :detail="detail"
      :message="readTarget"
      @update:open="
        (value: boolean) => {
          if (!value) readTarget = null
        }
      "
    />
    <UiDialog
      :open="!!deleteTarget"
      @update:open="
        (value: boolean) => {
          if (!value) deleteTarget = null
        }
      "
    >
      <UiDialogContent class="sm:max-w-sm">
        <UiDialogHeader>
          <UiDialogTitle class="font-heading text-xl">{{ $t('chat.delete.title') }}</UiDialogTitle>
          <UiDialogDescription>{{ $t('chat.delete.desc') }}</UiDialogDescription>
        </UiDialogHeader>
        <p v-if="deleteTarget && !canRecall(deleteTarget)" class="text-xs text-muted-foreground">
          {{ $t('chat.delete.all.unavailable') }}
        </p>
        <UiDialogFooter class="flex-col gap-2 sm:flex-col">
          <UiButton variant="outline" class="w-full" @click="confirmDelete('self')">
            {{ $t('chat.delete.self') }}
          </UiButton>
          <UiButton
            variant="destructive"
            class="w-full"
            :disabled="!deleteTarget || !canRecall(deleteTarget)"
            @click="confirmDelete('all')"
          >
            {{ detail?.type === 'group' ? $t('chat.delete.all.group') : $t('chat.delete.all') }}
          </UiButton>
          <UiButton variant="ghost" class="w-full" @click="deleteTarget = null">{{ $t('cancel') }}</UiButton>
        </UiDialogFooter>
      </UiDialogContent>
    </UiDialog>
  </div>
</template>
