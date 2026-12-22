<script setup lang="ts">
import { ArrowLeft, ChevronRight, Copy, RotateCcw } from '@lucide/vue'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import type { Message } from '@sdk/client/usr'

const props = withDefaults(defineProps<{ conversationId: number; showBack?: boolean }>(), { showBack: false })

const route = useRoute()
const chat = useChatStore()
const contact = useContactStore()
const realtime = useRealtimeStore()
const app = useAppStore()
const { t, locale } = useI18n()

const detail = computed(() => chat.details[props.conversationId])
const messages = computed(() => chat.messagesByConv[props.conversationId] ?? [])
const groupPanelOpen = ref(false)
const clock = ref(Date.now())
let clockTimer: ReturnType<typeof setInterval> | null = null
const selfId = computed(() => useAuthStore().id)

const peerRelation = computed(() => {
  const peer = detail.value?.peer
  if (!peer) return 'none'
  return contact.relationOf(peer.id)
})

const canSend = computed(() => {
  if (!detail.value) return false
  if (detail.value.type === 'private') {
    return !!detail.value.peer && peerRelation.value === 'friend'
  }
  return true
})

const typingLabel = computed(() => {
  const userId = chat.typingUser(props.conversationId)
  if (!userId) return ''
  const member = detail.value?.members.find((m) => m.user.id === userId)
  const name = member?.user.username || t('chat.someone')
  return detail.value?.type === 'group' ? t('chat.typing.named', { name }) : t('chat.typing')
})

type Row = { msg: Message; dayLabel: string; showDay: boolean; showName: boolean; showAvatar: boolean }
const rows = computed<Row[]>(() => {
  const list = messages.value
  const out: Row[] = []
  let lastDay = ''
  let lastSender = -1
  for (let i = 0; i < list.length; i++) {
    const msg = list[i]!
    const day = dayKey(msg.createdAt)
    const showDay = i === 0 || day !== lastDay
    const firstOfDay = i === 0 || showDay
    const showName = firstOfDay || msg.senderId !== lastSender || msg.senderId !== list[i - 1]?.senderId
    const isGroup = detail.value?.type === 'group'
    const isSelf = msg.senderId === selfId.value
    out.push({
      msg,
      dayLabel: showDay ? formatDay(msg.createdAt) : '',
      showDay,
      showName: isGroup && !isSelf && showName,
      showAvatar: isGroup && !isSelf && showName,
    })
    lastDay = day
    lastSender = msg.senderId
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

function formatClock(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return d.toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit' })
}

function isSelf(msg: Message): boolean {
  return msg.senderId === selfId.value
}

function canRecall(msg: Message): boolean {
  if (!isSelf(msg) || msg.recalledAt) return false
  return clock.value - new Date(msg.createdAt).getTime() <= 2 * 60 * 1000
}

function senderInitial(msg: Message): string {
  return (msg.sender?.username || '?').slice(0, 1).toUpperCase()
}

async function copyText(msg: Message) {
  if (!msg.text) return
  try {
    await navigator.clipboard.writeText(msg.text)
    toast.success(t('chat.copied'))
  } catch {
    toast.error(t('chat.copy.failed'))
  }
}

async function recall(msg: Message) {
  try {
    await chat.$recall(props.conversationId, msg.id)
  } catch {
    toast.error(t('chat.recall.failed'))
  }
}

function messageAttachments(msg: Message) {
  return msg.attachments.filter((a) => a.kind === 'image' || a.kind === 'video')
}

function voiceAttachment(msg: Message) {
  return msg.attachments.find((a) => a.kind === 'voice')
}

function hasTextContent(msg: Message): boolean {
  return msg.text.trim().length > 0 || msg.entities.length > 0
}
function openHeader() {
  if (!detail.value) return
  if (detail.value.type === 'private' && detail.value.peer) {
    void navigateTo({ name: 'user', params: { id: detail.value.peer.id } })
  } else {
    groupPanelOpen.value = true
  }
}

async function onScroll(event: Event) {
  const el = event.target as HTMLElement
  const first = messages.value[0]
  if (!first || el.scrollTop > 60 || !chat.activeHasMore || chat.activeMessagesLoading) return
  await chat.$loadMessages(props.conversationId, first.id).catch(() => undefined)
  await nextTick()
}

async function onSent() {
  await nextTick()
  const el = document.querySelector(
    `[data-chat-scroll="${props.conversationId}"] [data-slot="message-scroller-viewport"]`,
  )
  if (el instanceof HTMLElement) el.scrollTop = el.scrollHeight
}

watch(
  () => [detail.value?.type, detail.value?.peer?.id] as const,
  async ([type, peerId]) => {
    if (type === 'private' && peerId) {
      await contact.$loadProfile(peerId).catch(() => undefined)
    }
  },
  { immediate: true },
)

watch(
  () => detail.value?.id,
  (id) => {
    if (id) void chat.$loadDetail(id, true).catch(() => undefined)
  },
)

onMounted(() => {
  clockTimer = setInterval(() => {
    clock.value = Date.now()
  }, 15000)
})

onBeforeUnmount(() => {
  if (clockTimer) clearInterval(clockTimer)
})

function memberCountLabel(): string {
  if (!detail.value) return ''
  if (detail.value.type === 'group') {
    return t('group.members.count', { n: detail.value.group?.memberCount ?? detail.value.members.length })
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
        <ChevronRight class="size-4 shrink-0 text-muted-foreground" />
      </button>
    </header>

    <UiMessageScrollerProvider :auto-scroll="true" default-scroll-position="end">
      <UiMessageScrollerViewport class="min-h-0 flex-1 overflow-y-auto px-3 py-3" @scroll="onScroll">
        <UiMessageScrollerContent class="gap-1">
          <template v-if="!messages.length && !chat.activeMessagesLoading">
            <div class="flex flex-1 items-center justify-center py-10 text-xs text-muted-foreground">
              {{ $t('chat.no.messages') }}
            </div>
          </template>
          <UiMessageScrollerItem
            v-for="row in rows"
            :key="row.msg.id"
            :message-id="String(row.msg.id)"
            class="anim-message-in"
          >
            <div v-if="row.showDay" class="my-3 flex items-center justify-center">
              <span class="rounded-full bg-muted px-2.5 py-0.5 text-[11px] text-muted-foreground">{{
                row.dayLabel
              }}</span>
            </div>
            <div
              v-if="row.msg.recalledAt"
              class="flex items-center justify-center py-1 text-xs italic text-muted-foreground anim-list-in"
            >
              {{ isSelf(row.msg) ? $t('chat.recalled.self') : $t('chat.recalled.other') }}
            </div>
            <UiMessage v-else :align="isSelf(row.msg) ? 'end' : 'start'" class="items-end gap-2">
              <UiMessageAvatar v-if="row.showAvatar" class="size-8 shrink-0 border">
                <UiAvatar class="size-8">
                  <UiAvatarImage v-if="row.msg.sender?.avatar" :src="app.mediaUrl(row.msg.sender.avatar)" alt="" />
                  <UiAvatarFallback>{{ senderInitial(row.msg) }}</UiAvatarFallback>
                </UiAvatar>
              </UiMessageAvatar>
              <div
                v-else-if="detail?.type === 'group' && !isSelf(row.msg)"
                class="size-8 shrink-0"
                aria-hidden="true"
              />
              <UiMessageContent class="max-w-[min(78%,560px)] gap-1">
                <UiMessageHeader v-if="row.showName" class="px-1 text-[11px]">
                  {{ row.msg.sender?.username }}
                </UiMessageHeader>
                <MediaGallery
                  v-if="messageAttachments(row.msg).length"
                  :items="messageAttachments(row.msg)"
                  :class="isSelf(row.msg) ? 'self-end' : 'self-start'"
                />
                <UiBubble
                  v-if="hasTextContent(row.msg) || voiceAttachment(row.msg)"
                  :variant="isSelf(row.msg) ? 'default' : 'secondary'"
                  :align="isSelf(row.msg) ? 'end' : 'start'"
                  class="max-w-full"
                >
                  <UiBubbleContent class="px-3 py-2">
                    <VoiceBubble v-if="voiceAttachment(row.msg)" :attachment="voiceAttachment(row.msg)!" />
                    <RichTextContent v-if="hasTextContent(row.msg)" :text="row.msg.text" :entities="row.msg.entities" />
                  </UiBubbleContent>
                </UiBubble>
                <div class="flex items-center gap-1 px-1" :class="isSelf(row.msg) ? 'justify-end' : ''">
                  <span class="text-[10px] text-muted-foreground">{{ formatClock(row.msg.createdAt) }}</span>
                  <button
                    v-if="hasTextContent(row.msg)"
                    type="button"
                    class="grid size-6 place-items-center rounded text-muted-foreground opacity-0 transition-[opacity,color,transform] duration-150 hover:text-foreground focus-visible:opacity-100 group-hover/message:opacity-100 active:scale-90 md:group-hover/message:opacity-100"
                    :aria-label="$t('chat.copy')"
                    @click="copyText(row.msg)"
                  >
                    <Copy class="size-3.5" />
                  </button>
                  <button
                    v-if="canRecall(row.msg)"
                    type="button"
                    class="grid size-6 place-items-center rounded text-muted-foreground opacity-100 transition-[opacity,color,transform] duration-150 hover:text-destructive active:scale-90 md:opacity-0 md:focus-visible:opacity-100 md:group-hover/message:opacity-100"
                    :aria-label="$t('chat.recall')"
                    @click="recall(row.msg)"
                  >
                    <RotateCcw class="size-3.5" />
                  </button>
                </div>
              </UiMessageContent>
            </UiMessage>
          </UiMessageScrollerItem>
          <UiMessageScrollerItem v-if="chat.activeMessagesLoading && messages.length" message-id="loading-more">
            <div class="flex justify-center py-2">
              <UiSpinner class="size-4 text-muted-foreground" />
            </div>
          </UiMessageScrollerItem>
        </UiMessageScrollerContent>
      </UiMessageScrollerViewport>
    </UiMessageScrollerProvider>

    <Transition name="fade">
      <div v-if="typingLabel" class="shrink-0 px-4 pb-1 text-xs text-muted-foreground">{{ typingLabel }}</div>
    </Transition>

    <div v-if="!canSend" class="shrink-0 border-t bg-muted/40 px-4 py-2 text-center text-xs text-muted-foreground">
      {{ $t('chat.not.friends') }}
    </div>
    <ChatComposer
      :key="props.conversationId"
      :conversation-id="props.conversationId"
      :disabled="!canSend"
      @sent="onSent"
      @typing="realtime.sendTyping(props.conversationId)"
    />

    <GroupPanel v-if="detail?.type === 'group'" v-model:open="groupPanelOpen" :detail="detail" />
  </div>
</template>
