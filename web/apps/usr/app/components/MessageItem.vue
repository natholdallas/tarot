<script setup lang="ts">
import {
  Check,
  Copy,
  Forward,
  ListChecks,
  MoreHorizontal,
  Pencil,
  Reply,
  RotateCcw,
  SmilePlus,
  Trash2,
} from '@lucide/vue'
import { toast } from 'vue-sonner'
import type { ConversationDetail, Message, Sticker } from '@sdk/client/usr'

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
  canEdit: boolean
}>()

const emit = defineEmits<{
  reply: [msg: Message]
  edit: [msg: Message]
  forward: [msg: Message]
  select: [msg: Message]
  toggle: [msg: Message]
  jump: [messageId: number]
  saveSticker: [sticker: Sticker]
  delete: [msg: Message]
}>()

const { t, locale } = useI18n()
const chat = useChatStore()
const app = useAppStore()
const stickers = useStickerStore()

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
const senderBadge = computed(() => {
  if (props.detail.type !== 'group') return ''
  const sender = props.msg.sender
  if (!sender) return ''
  if (sender.role === 'owner') return t('group.role.owner')
  if (sender.role === 'admin') return t('group.role.admin')
  return sender.tag ?? ''
})
const SENDER_NAME_CLASSES = [
  'text-rose-700 dark:text-rose-400',
  'text-orange-700 dark:text-orange-400',
  'text-emerald-700 dark:text-emerald-400',
  'text-sky-700 dark:text-sky-400',
  'text-violet-700 dark:text-violet-400',
  'text-amber-700 dark:text-amber-400',
]
const hasBubbleContent = computed(() => hasTextContent.value || !!voiceAttachment.value)
const hasAttachedContent = computed(
  () => props.msg.kind === 'sticker' || !!fileAttachment.value || mediaAttachments.value.length > 0,
)
const canSaveSticker = computed(
  () => props.msg.kind === 'sticker' && !!props.msg.sticker && !stickers.$hasSticker(props.msg.sticker),
)
const metaInsideBubble = computed(() => hasBubbleContent.value && !hasAttachedContent.value)
const senderNameClass = computed(() => {
  const id = props.msg.sender?.id ?? 0
  if (metaInsideBubble.value && props.isSelf) return 'text-primary-foreground'
  return SENDER_NAME_CLASSES[Math.abs(id) % SENDER_NAME_CLASSES.length]
})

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

function saveSticker() {
  if (props.msg.sticker) emit('saveSticker', props.msg.sticker)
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
        class="rounded-lg"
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
          class="flex items-center justify-center rounded-lg py-1 text-xs italic text-muted-foreground transition-colors duration-500 anim-list-in"
          :class="props.highlighted ? 'bg-primary/10' : ''"
        >
          {{ props.isSelf ? $t('chat.recalled.self') : $t('chat.recalled.other') }}
        </div>
        <div
          v-else
          class="rounded-lg py-0.5 transition-colors duration-500"
          :class="props.highlighted ? 'bg-primary/10' : ''"
        >
          <UiMessage :align="props.isSelf ? 'end' : 'start'" class="items-end gap-2">
            <UiMessageAvatar v-if="props.showAvatar" class="size-8 shrink-0 border">
              <UiAvatar class="size-8">
                <UiAvatarImage v-if="props.msg.sender?.avatar" :src="app.mediaUrl(props.msg.sender.avatar)" alt="" />
                <UiAvatarFallback>{{ senderInitial(props.msg) }}</UiAvatarFallback>
              </UiAvatar>
            </UiMessageAvatar>
            <div
              v-else-if="props.detail.type === 'group' && !props.isSelf"
              class="size-8 shrink-0"
              aria-hidden="true"
            />

            <UiMessageContent class="max-w-[min(78%,560px)] gap-1">
              <div
                v-if="props.selecting"
                class="flex items-center gap-1 px-1 text-[11px]"
                :class="props.isSelf ? 'self-end' : ''"
                aria-hidden="true"
              >
                <span
                  class="grid size-4 place-items-center rounded-full border"
                  :class="
                    props.selected ? 'border-primary bg-primary text-primary-foreground' : 'border-border bg-card'
                  "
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
              <div
                v-if="!metaInsideBubble"
                class="flex min-w-0 max-w-full items-baseline gap-1.5 px-1 text-[11px] leading-tight"
                :class="props.isSelf ? 'self-end' : 'self-start'"
              >
                <span v-if="props.showName" class="min-w-0 truncate font-semibold" :class="senderNameClass">
                  {{ props.msg.sender?.username }}
                </span>
                <span
                  v-if="senderBadge"
                  class="shrink-0 rounded-full bg-muted px-1.5 py-px text-[10px] leading-tight font-medium text-muted-foreground"
                >
                  {{ senderBadge }}
                </span>
                <span class="ml-auto shrink-0 text-[10px] text-muted-foreground">
                  {{ formatClock(props.msg.createdAt) }}
                </span>
                <span v-if="props.msg.editedAt" class="shrink-0 text-[10px] text-muted-foreground">
                  {{ $t('chat.edited') }}
                </span>
                <button
                  v-if="!props.selecting"
                  type="button"
                  class="grid size-5 shrink-0 place-items-center rounded text-muted-foreground opacity-0 transition-[opacity,transform] duration-150 hover:text-foreground focus-visible:opacity-100 group-hover/message:opacity-100 active:scale-90 [@media(hover:none)]:opacity-100"
                  :aria-label="$t('chat.menu.more')"
                  :title="$t('chat.menu.more')"
                  @click="onMoreClick"
                >
                  <MoreHorizontal class="size-3.5" />
                </button>
              </div>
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
                v-if="hasBubbleContent"
                :variant="props.isSelf ? 'default' : 'secondary'"
                :align="props.isSelf ? 'end' : 'start'"
              >
                <UiBubbleContent class="flex flex-col gap-0.5 px-2.5 py-1.5 leading-snug">
                  <div
                    v-if="metaInsideBubble"
                    class="flex min-w-0 max-w-full items-baseline gap-1.5 text-[11px] leading-tight"
                  >
                    <span v-if="props.showName" class="min-w-0 truncate font-semibold" :class="senderNameClass">
                      {{ props.msg.sender?.username }}
                    </span>
                    <span
                      v-if="senderBadge"
                      class="shrink-0 rounded-full bg-background/25 px-1.5 py-px text-[10px] leading-tight font-medium"
                    >
                      {{ senderBadge }}
                    </span>
                    <span class="ml-auto shrink-0 text-[10px] opacity-60">
                      {{ formatClock(props.msg.createdAt) }}
                    </span>
                    <span v-if="props.msg.editedAt" class="shrink-0 text-[10px] opacity-60">
                      {{ $t('chat.edited') }}
                    </span>
                    <button
                      v-if="!props.selecting"
                      type="button"
                      class="grid size-5 shrink-0 place-items-center rounded text-current opacity-0 transition-[opacity,transform] duration-150 focus-visible:opacity-100 group-hover/message:opacity-100 active:scale-90 [@media(hover:none)]:opacity-100"
                      :aria-label="$t('chat.menu.more')"
                      :title="$t('chat.menu.more')"
                      @click="onMoreClick"
                    >
                      <MoreHorizontal class="size-3.5" />
                    </button>
                  </div>
                  <VoiceBubble v-if="voiceAttachment" :attachment="voiceAttachment" />
                  <RichTextContent v-if="hasTextContent" :text="props.msg.text" :entities="props.msg.entities" />
                </UiBubbleContent>
              </UiBubble>
            </UiMessageContent>
          </UiMessage>
        </div>
      </div>
    </UiContextMenuTrigger>

    <UiContextMenuContent v-if="!props.selecting && !props.msg.recalledAt" class="w-44">
      <UiContextMenuItem v-if="hasTextContent" @click="copyText">
        <Copy class="size-4" />{{ $t('chat.menu.copy') }}
      </UiContextMenuItem>
      <UiContextMenuItem v-if="canSaveSticker" @click="saveSticker">
        <SmilePlus class="size-4" />{{ $t('chat.menu.saveSticker') }}
      </UiContextMenuItem>
      <UiContextMenuItem @click="emit('reply', props.msg)">
        <Reply class="size-4" />{{ $t('chat.menu.reply') }}
      </UiContextMenuItem>
      <UiContextMenuItem v-if="props.canEdit" @click="emit('edit', props.msg)">
        <Pencil class="size-4" />{{ $t('chat.menu.edit') }}
      </UiContextMenuItem>
      <UiContextMenuItem v-if="props.canRecall" variant="destructive" @click="recall">
        <RotateCcw class="size-4" />{{ $t('chat.menu.recall') }}
      </UiContextMenuItem>
      <UiContextMenuItem variant="destructive" @click="emit('delete', props.msg)">
        <Trash2 class="size-4" />{{ $t('chat.menu.delete') }}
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
