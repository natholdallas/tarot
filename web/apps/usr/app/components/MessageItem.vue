<script setup lang="ts">
import { Check, Copy, Forward, ListChecks, MoreHorizontal, Pencil, Reply, RotateCcw } from '@lucide/vue'
import { toast } from 'vue-sonner'
import type { ConversationDetail, Message } from '@sdk/client/usr'

const props = defineProps<{
  msg: Message
  detail: ConversationDetail
  isSelf: boolean
  showDay: boolean
  dayLabel: string
  showName: boolean
  showAvatar: boolean
  selecting: boolean
  selected: boolean
  highlighted: boolean
  canRecall: boolean
}>()

const emit = defineEmits<{
  reply: [msg: Message]
  edit: [msg: Message]
  forward: [msg: Message]
  select: [msg: Message]
  toggle: [msg: Message]
  jump: [messageId: number]
}>()

const { t, locale } = useI18n()
const chat = useChatStore()
const app = useAppStore()

function formatClock(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return d.toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit' })
}

const rowEl = ref<HTMLElement | null>(null)
let pressTimer: ReturnType<typeof setTimeout> | null = null
let pressX = 0
let pressY = 0

const hasTextContent = computed(() => props.msg.text.trim().length > 0 || props.msg.entities.length > 0)
const mediaAttachments = computed(() =>
  (props.msg.attachments ?? []).filter((a) => a.kind === 'image' || a.kind === 'video'),
)
const voiceAttachment = computed(() => (props.msg.attachments ?? []).find((a) => a.kind === 'voice'))
const fileAttachment = computed(() => (props.msg.attachments ?? []).find((a) => a.kind === 'file'))
const canEdit = computed(
  () => props.isSelf && !props.msg.recalledAt && ['text', 'image', 'video', 'album'].includes(props.msg.kind),
)

function senderInitial(msg: Message): string {
  return (msg.sender?.username || '?').slice(0, 1).toUpperCase()
}

function openMenuAt(clientX: number, clientY: number) {
  const el = rowEl.value
  if (!el) return
  el.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX, clientY }))
}

function clearPress() {
  if (pressTimer) {
    clearTimeout(pressTimer)
    pressTimer = null
  }
}

function onPointerDown(event: PointerEvent) {
  if (props.selecting) {
    event.preventDefault()
    event.stopImmediatePropagation()
    return
  }
  if (props.msg.recalledAt || event.pointerType === 'mouse') return
  pressX = event.clientX
  pressY = event.clientY
  clearPress()
  pressTimer = setTimeout(() => {
    pressTimer = null
    openMenuAt(pressX, pressY)
  }, 450)
}

function onPointerMove(event: PointerEvent) {
  if (!pressTimer) return
  if (Math.hypot(event.clientX - pressX, event.clientY - pressY) > 10) clearPress()
}

function onContextMenu(event: MouseEvent) {
  if (!props.selecting) return
  event.preventDefault()
  event.stopImmediatePropagation()
}

function onRowClick() {
  if (props.selecting && !props.msg.recalledAt) emit('toggle', props.msg)
}

function onMoreClick(event: MouseEvent) {
  event.stopPropagation()
  const el = event.currentTarget instanceof HTMLElement ? event.currentTarget : rowEl.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const x = event.clientX || rect.left
  const y = event.clientY || rect.bottom
  openMenuAt(x, y)
}

async function copyText() {
  if (!props.msg.text) return
  try {
    await navigator.clipboard.writeText(props.msg.text)
    toast.success(t('chat.copied'))
  } catch {
    toast.error(t('chat.copy.failed'))
  }
}

async function recall() {
  try {
    await chat.$recall(props.msg.conversationId, props.msg.id)
  } catch {
    toast.error(t('chat.recall.failed'))
  }
}

onBeforeUnmount(clearPress)
</script>

<template>
  <UiContextMenu>
    <UiContextMenuTrigger as-child>
      <div
        ref="rowEl"
        class="rounded-lg transition-colors duration-500"
        :class="props.highlighted ? 'bg-primary/10' : ''"
        @contextmenu="onContextMenu"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="clearPress"
        @pointercancel="clearPress"
        @click="onRowClick"
      >
        <div v-if="props.showDay" class="my-3 flex items-center justify-center">
          <span class="rounded-full bg-muted px-2.5 py-0.5 text-[11px] text-muted-foreground">
            {{ props.dayLabel }}
          </span>
        </div>
        <div
          v-if="props.msg.recalledAt"
          class="flex items-center justify-center py-1 text-xs italic text-muted-foreground anim-list-in"
        >
          {{ props.isSelf ? $t('chat.recalled.self') : $t('chat.recalled.other') }}
        </div>
        <UiMessage v-else :align="props.isSelf ? 'end' : 'start'" class="items-end gap-2">
          <UiMessageAvatar v-if="props.showAvatar" class="size-8 shrink-0 border">
            <UiAvatar class="size-8">
              <UiAvatarImage v-if="props.msg.sender?.avatar" :src="app.mediaUrl(props.msg.sender.avatar)" alt="" />
              <UiAvatarFallback>{{ senderInitial(props.msg) }}</UiAvatarFallback>
            </UiAvatar>
          </UiMessageAvatar>
          <div v-else-if="props.detail.type === 'group' && !props.isSelf" class="size-8 shrink-0" aria-hidden="true" />

          <UiMessageContent class="max-w-[min(78%,560px)] gap-1">
            <UiMessageHeader v-if="props.showName" class="px-1 text-[11px]">
              {{ props.msg.sender?.username }}
            </UiMessageHeader>
            <div
              v-if="props.selecting"
              class="flex items-center gap-1 px-1 text-[11px]"
              :class="props.isSelf ? 'self-end' : ''"
              aria-hidden="true"
            >
              <span
                class="grid size-4 place-items-center rounded-full border"
                :class="props.selected ? 'border-primary bg-primary text-primary-foreground' : 'border-border bg-card'"
              >
                <Check v-if="props.selected" class="size-3" />
              </span>
            </div>
            <ReplyQuote
              v-if="props.msg.replyTo"
              :reply="props.msg.replyTo"
              :conversation-id="props.msg.conversationId"
              :class="props.isSelf ? 'self-end' : 'self-start'"
              @jump="(id) => emit('jump', id)"
            />
            <StickerView
              v-if="props.msg.kind === 'sticker'"
              :sticker="props.msg.sticker"
              :class="props.isSelf ? 'self-end' : 'self-start'"
            />
            <FileBubble
              v-else-if="props.msg.kind === 'file' && fileAttachment"
              :attachment="fileAttachment"
              :class="props.isSelf ? 'self-end' : 'self-start'"
            />
            <MediaGallery
              v-if="mediaAttachments.length"
              :items="mediaAttachments"
              :class="props.isSelf ? 'self-end' : 'self-start'"
            />
            <UiBubble
              v-if="hasTextContent || voiceAttachment"
              :variant="props.isSelf ? 'default' : 'secondary'"
              :align="props.isSelf ? 'end' : 'start'"
              class="max-w-full"
            >
              <UiBubbleContent class="px-3 py-2">
                <VoiceBubble v-if="voiceAttachment" :attachment="voiceAttachment" />
                <RichTextContent v-if="hasTextContent" :text="props.msg.text" :entities="props.msg.entities" />
              </UiBubbleContent>
            </UiBubble>
            <div class="flex items-center gap-1 px-1" :class="props.isSelf ? 'justify-end' : ''">
              <span class="text-[10px] text-muted-foreground">{{ formatClock(props.msg.createdAt) }}</span>
              <span v-if="props.msg.editedAt" class="text-[10px] text-muted-foreground">{{ $t('chat.edited') }}</span>
              <button
                v-if="!props.selecting"
                type="button"
                class="grid size-6 place-items-center rounded text-muted-foreground opacity-0 transition-[opacity,color,transform] duration-150 hover:text-foreground focus-visible:opacity-100 group-hover/message:opacity-100 active:scale-90 [@media(hover:none)]:opacity-100"
                :aria-label="$t('chat.menu.more')"
                :title="$t('chat.menu.more')"
                @click="onMoreClick"
              >
                <MoreHorizontal class="size-3.5" />
              </button>
            </div>
          </UiMessageContent>
        </UiMessage>
      </div>
    </UiContextMenuTrigger>

    <UiContextMenuContent v-if="!props.selecting && !props.msg.recalledAt" class="w-44">
      <UiContextMenuItem v-if="hasTextContent" @click="copyText">
        <Copy class="size-4" />{{ $t('chat.menu.copy') }}
      </UiContextMenuItem>
      <UiContextMenuItem @click="emit('reply', props.msg)">
        <Reply class="size-4" />{{ $t('chat.menu.reply') }}
      </UiContextMenuItem>
      <UiContextMenuItem v-if="canEdit" @click="emit('edit', props.msg)">
        <Pencil class="size-4" />{{ $t('chat.menu.edit') }}
      </UiContextMenuItem>
      <UiContextMenuItem v-if="props.canRecall" variant="destructive" @click="recall">
        <RotateCcw class="size-4" />{{ $t('chat.menu.recall') }}
      </UiContextMenuItem>
      <UiContextMenuItem @click="emit('forward', props.msg)">
        <Forward class="size-4" />{{ $t('chat.menu.forward') }}
      </UiContextMenuItem>
      <UiContextMenuItem @click="emit('select', props.msg)">
        <ListChecks class="size-4" />{{ $t('chat.menu.select') }}
      </UiContextMenuItem>
    </UiContextMenuContent>
  </UiContextMenu>
</template>
