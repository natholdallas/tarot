<script setup lang="ts">
import { FileText, Paperclip, Pencil, Reply, Send, Sparkles, X } from '@lucide/vue'
import { useLocalStorage } from '@vueuse/core'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import type { AttachmentUploadOut, Message, Sticker } from '@sdk/client/usr'
import { mentionUrl, mentionUserId, parseRichTextSyntax, validateRichText } from '~/lib/richtext'
import type { MentionSpan, RichText } from '~/lib/richtext'
import { cancelAttachmentUpload, retryAttachmentUpload, startAttachmentUpload } from '~/lib/attachmentUpload'
import type { AttachmentUploadTask } from '~/lib/attachmentUpload'
import { UPLOAD_MAX_ATTACHMENTS, fileMaxMB, formatBytes, mediaMaxMB, uploadErrorHint, uploadKindOf } from '~/lib/upload'
import type { RecordedVoice } from '~/composables/useVoiceRecorder'

const props = withDefaults(
  defineProps<{
    conversationId: number
    disabled?: boolean
    replyTo?: Message | null
    editing?: Message | null
  }>(),
  { disabled: false, replyTo: null, editing: null },
)
const emit = defineEmits<{
  'sent': []
  'typing': []
  'cancel-reply': []
  'cancel-edit': []
  'sticker': [sticker: Sticker]
}>()

const { t } = useI18n()
const chat = useChatStore()
const app = useAppStore()
const auth = useAuthStore()
const selfId = computed(() => auth.id)
const mediaLimit = computed(() => mediaMaxMB(app.cfg))
const mediaMaxBytes = computed(() => mediaLimit.value * 1024 * 1024)
const fileLimit = computed(() => fileMaxMB(app.cfg))
const fileMaxBytes = computed(() => fileLimit.value * 1024 * 1024)

type MentionTarget = { id: number; nickname: string }
type MentionCandidate = MentionTarget & { username: string; avatar: string }

const detail = computed(() => chat.details[props.conversationId])
const mentionMembers = computed<MentionCandidate[]>(() => {
  const current = detail.value
  if (!current || current.type !== 'group') return []
  return (current.members ?? [])
    .filter((member) => member.user.id !== selfId.value)
    .map((member) => ({
      id: member.user.id,
      nickname: member.user.nickname,
      username: member.user.username,
      avatar: member.user.avatar,
    }))
})

const input = ref<HTMLTextAreaElement | null>(null)
const text = ref('')
const richMode = useLocalStorage('chat.rich-syntax', true)
const sending = ref(false)
const uploading = ref(0)

type FileTask = AttachmentUploadTask & { filename: string; source: File }
const fileTask = ref<FileTask | null>(null)
let fileTaskGeneration = 0
const fileInput = ref<HTMLInputElement | null>(null)
const mentionSpans = ref<MentionSpan[]>([])
const mentionOpen = ref(false)
const mentionStart = ref(-1)
const mentionEnd = ref(-1)
const mentionQuery = ref('')
const mentionIndex = ref(0)
const mentionList = ref<HTMLElement | null>(null)
let skipMentionSync = false

const mentionCandidates = computed(() => {
  const query = mentionQuery.value.trim().toLowerCase()
  if (!query) return mentionMembers.value
  return mentionMembers.value.filter(
    (member) => member.nickname.toLowerCase().includes(query) || member.username.toLowerCase().includes(query),
  )
})

type PendingAttachment = AttachmentUploadOut & { previewUrl?: string; filename?: string }
const attachments = ref<PendingAttachment[]>([])
// Kept across a failed send so a retry reuses the same clientId and the server
// deduplicates it instead of storing two messages.
let pendingClientId: string | null = null

const hasVoice = computed(() => attachments.value.some((a) => a.kind === 'voice'))
const hasMedia = computed(() => attachments.value.some((a) => a.kind === 'image' || a.kind === 'video'))
const hasFile = computed(() => attachments.value.some((a) => a.kind === 'file'))
const busy = computed(() => sending.value || uploading.value > 0 || !!fileTask.value)
const inputDisabled = computed(() => props.disabled || busy.value || hasVoice.value || hasFile.value || !!props.editing)
const mentionAllowed = computed(
  () => mentionMembers.value.length > 0 && !props.disabled && !busy.value && !hasVoice.value && !hasFile.value,
)
const pickDisabled = computed(
  () =>
    props.disabled ||
    busy.value ||
    hasVoice.value ||
    hasFile.value ||
    attachments.value.length >= UPLOAD_MAX_ATTACHMENTS,
)
const micDisabled = computed(
  () => props.disabled || busy.value || hasMedia.value || hasFile.value || attachments.value.length > 0,
)
const stickerDisabled = computed(() => props.disabled || busy.value || hasVoice.value || hasFile.value)

const replySummary = computed(() => {
  const msg = props.replyTo
  if (!msg) return ''
  if (msg.sticker) return `[${t('chat.sticker.title')}]`
  const media = msg.attachments?.find((a) => a.kind !== 'voice')
  if (media) return media.kind === 'file' && media.name ? media.name : `[${t(`chat.reply.${media.kind}`)}]`
  return msg.text.slice(0, 60)
})

function revokePreview(item: PendingAttachment) {
  if (item.previewUrl) URL.revokeObjectURL(item.previewUrl)
}

function removeAttachment(index: number) {
  const item = attachments.value[index]
  if (!item) return
  revokePreview(item)
  attachments.value = attachments.value.filter((_, i) => i !== index)
}

function clearAttachments() {
  for (const item of attachments.value) revokePreview(item)
  attachments.value = []
  pendingClientId = null
}

function effectiveKind(file: File): 'image' | 'video' | 'file' {
  const kind = uploadKindOf(file)
  if ((kind === 'image' || kind === 'video') && file.size <= mediaMaxBytes.value) return kind
  return 'file'
}

function isMediaRejection(err: unknown): boolean {
  if (!err || typeof err !== 'object' || !('code' in err)) return false
  return (
    err.code === 'err.upload.invalid.type' || err.code === 'err.invalid.media' || err.code === 'err.attachment.invalid'
  )
}

function applyFileTask(task: AttachmentUploadTask, file: File, generation: number) {
  if (generation !== fileTaskGeneration) return
  fileTask.value = { ...task, filename: file.name, source: file }
}

function reportFileFailure(err: unknown) {
  const hint = uploadErrorHint(err, fileMaxBytes.value)
  toast.error(hint ? t(hint.key, hint.params ?? {}) : t('upload.failed'))
}

function startFileUpload(file: File) {
  fileTask.value = null
  const generation = ++fileTaskGeneration
  void startAttachmentUpload(file, (task) => applyFileTask(task, file, generation))
    .then((out) => {
      if (generation !== fileTaskGeneration) return
      attachments.value = [...attachments.value, { ...out, filename: file.name }]
      fileTask.value = null
    })
    .catch((err) => {
      if (generation !== fileTaskGeneration) return
      if (fileTask.value) {
        fileTask.value = { ...fileTask.value, status: 'failed' }
        return
      }
      fileTask.value = null
      reportFileFailure(err)
    })
}

function retryFileUpload() {
  const current = fileTask.value
  if (!current) return
  const generation = ++fileTaskGeneration
  const source = current.source
  fileTask.value = { ...current, status: 'uploading' }
  void retryAttachmentUpload(source, { ...current }, (task) => applyFileTask(task, source, generation))
    .then((out) => {
      if (generation !== fileTaskGeneration) return
      attachments.value = [...attachments.value, { ...out, filename: source.name }]
      fileTask.value = null
    })
    .catch((err) => {
      if (generation !== fileTaskGeneration) return
      if (fileTask.value) fileTask.value = { ...fileTask.value, status: 'failed' }
      reportFileFailure(err)
    })
}

function cancelFileUpload() {
  fileTaskGeneration += 1
  const current = fileTask.value
  fileTask.value = null
  if (current) void cancelAttachmentUpload(current.id)
}

async function uploadOne(file: File, kind: 'image' | 'video' | 'voice', previewUrl?: string, fallbackToFile = false) {
  uploading.value += 1
  try {
    const out = await api.attachment.upload({ file, kind }, { meta: { silent: true } })
    attachments.value = [...attachments.value, { ...out, previewUrl }]
  } catch (err) {
    if (previewUrl) URL.revokeObjectURL(previewUrl)
    if (fallbackToFile && attachments.value.length === 0 && isMediaRejection(err)) {
      startFileUpload(file)
      return
    }
    const hint = uploadErrorHint(err, mediaMaxBytes.value)
    toast.error(hint ? t(hint.key, hint.params ?? {}) : t('upload.failed'))
  } finally {
    uploading.value -= 1
  }
}

async function onPick(event: Event) {
  const target = event.target as HTMLInputElement
  const files = Array.from(target.files ?? [])
  target.value = ''
  if (!files.length) return
  const [only] = files
  if (files.length === 1 && only && effectiveKind(only) === 'file') {
    if (attachments.value.length > 0) {
      toast.error(t('chat.file.alone'))
      return
    }
    if (only.size > fileMaxBytes.value) {
      toast.error(t('upload.too.large', { size: formatBytes(fileMaxBytes.value) }))
      return
    }
    replaceComposerText('', [])
    closeMention()
    startFileUpload(only)
    return
  }
  if (files.some((file) => effectiveKind(file) === 'file')) {
    toast.error(t('chat.file.alone'))
    return
  }
  const remaining = UPLOAD_MAX_ATTACHMENTS - attachments.value.length
  if (files.length > remaining) {
    toast.error(t('chat.attachments.limit'))
  }
  const existingVideo = attachments.value.some((a) => a.kind === 'video')
  let videoUsed = existingVideo
  for (const file of files.slice(0, remaining)) {
    const kind = effectiveKind(file)
    if (kind !== 'image' && kind !== 'video') {
      toast.error(t('upload.invalid.type'))
      continue
    }
    if (file.size > mediaMaxBytes.value) {
      toast.error(t('upload.too.large', { size: formatBytes(mediaMaxBytes.value) }))
      continue
    }
    if (kind === 'video' && videoUsed) {
      toast.error(t('chat.attachments.one.video'))
      continue
    }
    if (kind === 'video') videoUsed = true
    const previewUrl = kind === 'image' ? URL.createObjectURL(file) : undefined
    void uploadOne(file, kind, previewUrl, files.length === 1)
  }
}

async function onRecorded(voice: RecordedVoice) {
  if (text.value || attachments.value.length) {
    toast.error(t('voice.alone'))
    return
  }
  const file = new File([voice.blob], 'voice.wav', { type: 'audio/wav' })
  const previewUrl = URL.createObjectURL(voice.blob)
  await uploadOne(file, 'voice', previewUrl)
}

function activeMentionSpans(): MentionSpan[] {
  return mentionSpans.value.filter(
    (span) =>
      span.start >= 0 &&
      span.length > 0 &&
      span.start + span.length <= text.value.length &&
      text.value.slice(span.start, span.start + span.length).startsWith('@'),
  )
}

function currentRichText(): RichText {
  const mentions = activeMentionSpans()
  if (!richMode.value) {
    return {
      text: text.value,
      entities: mentions.map((span) => ({
        type: 'mention',
        offset: span.start,
        length: span.length,
        url: mentionUrl(span.userId),
      })),
    }
  }
  return parseRichTextSyntax(text.value, mentions)
}

function resizeInput() {
  const el = input.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = `${Math.max(40, Math.min(el.scrollHeight, 176))}px`
}

function closeMention() {
  mentionOpen.value = false
  mentionStart.value = -1
  mentionEnd.value = -1
  mentionQuery.value = ''
  mentionIndex.value = 0
}

function syncMention() {
  const el = input.value
  if (!el || !mentionAllowed.value) {
    closeMention()
    return
  }
  const start = el.selectionStart ?? text.value.length
  const end = el.selectionEnd ?? start
  if (start !== end) {
    closeMention()
    return
  }
  const before = text.value.slice(0, start)
  const at = before.lastIndexOf('@')
  if (at < 0) {
    closeMention()
    return
  }
  const previousChar = at > 0 ? before[at - 1] : ''
  if (previousChar && /[A-Za-z0-9_]/.test(previousChar)) {
    closeMention()
    return
  }
  const query = before.slice(at + 1)
  if (/[\s\n]/.test(query) || query.length > 32) {
    closeMention()
    return
  }
  const queryChanged = mentionQuery.value !== query || mentionStart.value !== at
  mentionOpen.value = true
  mentionStart.value = at
  mentionEnd.value = start
  mentionQuery.value = query
  if (queryChanged) mentionIndex.value = 0
  const count = mentionCandidates.value.length
  if (count === 0) mentionIndex.value = 0
  else if (mentionIndex.value >= count) mentionIndex.value = 0
}

function remapMentionSpans(
  spans: MentionSpan[],
  changeStart: number,
  changeEnd: number,
  delta: number,
  inserted?: MentionSpan,
): MentionSpan[] {
  const next: MentionSpan[] = []
  for (const span of spans) {
    if (span.start >= changeEnd) {
      next.push({ ...span, start: span.start + delta })
    } else if (span.start + span.length <= changeStart) {
      next.push(span)
    }
  }
  if (inserted) next.push(inserted)
  return next.sort((a, b) => a.start - b.start)
}

function remapMentionDiff(spans: MentionSpan[], previous: string, next: string): MentionSpan[] {
  if (previous === next) return spans
  let prefix = 0
  const common = Math.min(previous.length, next.length)
  while (prefix < common && previous[prefix] === next[prefix]) prefix += 1
  let suffix = 0
  while (suffix < common - prefix && previous[previous.length - 1 - suffix] === next[next.length - 1 - suffix]) {
    suffix += 1
  }
  return remapMentionSpans(spans, prefix, previous.length - suffix, next.length - previous.length)
}

function replaceComposerText(nextText: string, nextSpans: MentionSpan[]) {
  const changed = text.value !== nextText
  if (changed) skipMentionSync = true
  text.value = nextText
  mentionSpans.value = nextSpans
  if (!changed) skipMentionSync = false
}

function insertMentionRange(member: MentionTarget, start: number, end: number) {
  const current = text.value
  const from = Math.max(0, Math.min(start, current.length))
  const to = Math.max(from, Math.min(end, current.length))
  const before = current.slice(0, from)
  const after = current.slice(to)
  const leading = before.length > 0 && !/\s/.test(before[before.length - 1]!) ? ' ' : ''
  const token = `@${member.nickname}`
  const trailing = after.length === 0 || !/^\s/.test(after) ? ' ' : ''
  const tokenStart = before.length + leading.length
  const inserted = `${leading}${token}${trailing}`
  const nextText = before + inserted + after
  const nextSpans = remapMentionSpans(mentionSpans.value, from, to, nextText.length - current.length, {
    start: tokenStart,
    length: token.length,
    userId: member.id,
  })
  replaceComposerText(nextText, nextSpans)
  closeMention()
  const caret = tokenStart + token.length + trailing.length
  void nextTick(() => {
    resizeInput()
    const el = input.value
    if (!el) return
    el.focus()
    el.setSelectionRange(caret, caret)
    syncMention()
  })
}

function chooseMention(member: MentionCandidate) {
  if (mentionStart.value < 0) return
  insertMentionRange(member, mentionStart.value, mentionEnd.value)
}

function insertMention(member: MentionTarget) {
  if (!mentionAllowed.value) return
  const el = input.value
  const start = el ? (el.selectionStart ?? text.value.length) : text.value.length
  const end = el ? (el.selectionEnd ?? start) : start
  insertMentionRange(member, start, end)
}

defineExpose({ insertMention })

function scrollMentionIntoView() {
  void nextTick(() => {
    const row = mentionList.value?.querySelector(`[data-mention-index="${mentionIndex.value}"]`)
    if (row instanceof HTMLElement) row.scrollIntoView({ block: 'nearest' })
  })
}

function onKeydown(event: KeyboardEvent) {
  if (mentionOpen.value && mentionCandidates.value.length) {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      const count = mentionCandidates.value.length
      mentionIndex.value = (mentionIndex.value + (event.key === 'ArrowDown' ? 1 : count - 1) + count) % count
      scrollMentionIntoView()
      return
    }
    if ((event.key === 'Enter' || event.key === 'Tab') && !event.isComposing) {
      const candidate = mentionCandidates.value[mentionIndex.value]
      if (candidate) {
        event.preventDefault()
        chooseMention(candidate)
        return
      }
    }
  }
  if (event.key === 'Escape' && mentionOpen.value) {
    event.preventDefault()
    closeMention()
    return
  }
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
    event.preventDefault()
    void send()
  }
}

function onKeyup(event: KeyboardEvent) {
  if (event.key === 'Escape') return
  syncMention()
}

function onSticker(sticker: Sticker) {
  emit('sticker', sticker)
}

function reportRichError(error: string) {
  toast.error(
    error === 'too_long'
      ? t('chat.text.too.long')
      : error === 'too_many_entities'
        ? t('chat.entities.too.many')
        : t('chat.text.invalid'),
  )
}

function loadEditingSpans(msg: Message): MentionSpan[] {
  const spans: MentionSpan[] = []
  for (const entity of msg.entities ?? []) {
    if (entity.type !== 'mention') continue
    const userId = mentionUserId(entity.url)
    if (!userId) continue
    if (entity.offset < 0 || entity.length <= 0 || entity.offset + entity.length > msg.text.length) continue
    spans.push({ start: entity.offset, length: entity.length, userId })
  }
  return spans
}

async function submitEdit(current: RichText) {
  if (!props.editing) return
  const allowEmpty = (props.editing.attachments?.length ?? 0) > 0
  if (!current.text && !allowEmpty) {
    toast.error(t('chat.edit.empty'))
    return
  }
  sending.value = true
  let edited = false
  try {
    await chat.$editMessage(props.conversationId, props.editing.id, {
      text: current.text,
      entities: current.entities.map((e) => ({
        type: e.type,
        offset: e.offset,
        length: e.length,
        url: e.url,
      })),
    })
    emit('cancel-edit')
    replaceComposerText('', [])
    closeMention()
    edited = true
  } catch {
    toast.error(t('chat.edit.failed'))
  } finally {
    sending.value = false
  }
  if (edited && !props.disabled) {
    await nextTick()
    resizeInput()
    input.value?.focus()
  }
}

async function send() {
  if (props.disabled || busy.value || auth.offline) return
  if (uploading.value > 0) {
    toast.error(t('chat.upload.in.progress'))
    return
  }
  const current = currentRichText()
  const error = validateRichText(current)
  if (error) {
    reportRichError(error)
    return
  }
  if (props.editing) {
    await submitEdit(current)
    return
  }
  const ids = attachments.value.map((a) => a.id)
  if (!current.text && !ids.length) return
  if (hasVoice.value && current.text) {
    toast.error(t('voice.alone'))
    return
  }
  if (hasFile.value && current.text) {
    toast.error(t('chat.file.alone'))
    return
  }
  sending.value = true
  let sent = false
  const clientId = (pendingClientId ??= crypto.randomUUID())
  try {
    await chat.$sendMessage(props.conversationId, {
      clientId,
      text: current.text,
      entities: current.entities.map((e) => ({
        type: e.type,
        offset: e.offset,
        length: e.length,
        url: e.url,
      })),
      attachmentIds: ids,
      ...(props.replyTo ? { replyToMessageId: props.replyTo.id } : {}),
    })
    replaceComposerText('', [])
    closeMention()
    clearAttachments()
    pendingClientId = null
    emit('sent')
    if (props.replyTo) emit('cancel-reply')
    sent = true
  } catch {
    toast.error(t('chat.send.failed'))
  } finally {
    sending.value = false
  }
  if (sent && !props.disabled) {
    await nextTick()
    resizeInput()
    input.value?.focus()
  }
}

watch(text, (next, previous) => {
  if (next && next !== previous) emit('typing')
  if (previous !== undefined && next !== previous) {
    if (skipMentionSync) {
      skipMentionSync = false
    } else {
      mentionSpans.value = remapMentionDiff(mentionSpans.value, previous, next)
    }
  }
  void nextTick(() => {
    resizeInput()
    syncMention()
  })
})

watch(
  () => props.editing?.id,
  (id, previous) => {
    if (id && props.editing) {
      replaceComposerText(props.editing.text, loadEditingSpans(props.editing))
      closeMention()
      clearAttachments()
    } else if (previous) {
      replaceComposerText('', [])
      closeMention()
      clearAttachments()
    }
    void nextTick(resizeInput)
  },
)

watch(mentionAllowed, (allowed) => {
  if (!allowed) closeMention()
})

onMounted(() => {
  void nextTick(resizeInput)
})

onBeforeUnmount(() => {
  for (const item of attachments.value) revokePreview(item)
  if (fileTask.value) {
    fileTaskGeneration += 1
    const id = fileTask.value.id
    fileTask.value = null
    void cancelAttachmentUpload(id)
  }
})
</script>

<template>
  <div class="relative shrink-0 border-t bg-card px-2 pb-2 sm:px-3">
    <div
      v-if="mentionOpen"
      class="absolute inset-x-2 bottom-full z-40 mb-1 overflow-hidden rounded-xl border bg-popover p-1 text-popover-foreground shadow-lg"
    >
      <p v-if="!mentionCandidates.length" class="px-2 py-1.5 text-xs text-muted-foreground">
        {{ $t('chat.mention.empty') }}
      </p>
      <div
        v-else
        ref="mentionList"
        role="listbox"
        :aria-label="$t('chat.mention.list')"
        class="max-h-56 overflow-y-auto"
      >
        <button
          v-for="(member, index) in mentionCandidates"
          :key="member.id"
          type="button"
          role="option"
          :data-mention-index="index"
          :aria-selected="index === mentionIndex"
          class="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-sm transition-colors"
          :class="index === mentionIndex ? 'bg-accent text-accent-foreground' : 'hover:bg-muted'"
          @mousedown.prevent
          @mouseenter="mentionIndex = index"
          @click="chooseMention(member)"
        >
          <UiAvatar class="size-7 shrink-0 border">
            <UiAvatarImage v-if="member.avatar" :src="app.mediaUrl(member.avatar)" alt="" />
            <UiAvatarFallback class="text-xs">{{
              (member.nickname || '?').slice(0, 1).toUpperCase()
            }}</UiAvatarFallback>
          </UiAvatar>
          <span class="min-w-0 truncate font-semibold">{{ member.nickname }}</span>
          <span v-if="member.username" class="min-w-0 truncate text-xs text-muted-foreground">
            @{{ member.username }}
          </span>
        </button>
      </div>
    </div>
    <div class="bg-card" :class="props.disabled ? 'opacity-60' : ''">
      <div v-if="props.editing" class="flex items-center gap-2 border-b bg-muted/30 px-3 py-1.5 text-xs">
        <Pencil class="size-3.5 shrink-0 text-primary" />
        <span class="shrink-0 font-medium">{{ $t('chat.edit.title') }}</span>
        <span class="min-w-0 flex-1 truncate text-muted-foreground">{{ props.editing.text }}</span>
        <button
          type="button"
          class="grid size-6 shrink-0 place-items-center rounded text-muted-foreground hover:text-foreground"
          :aria-label="$t('chat.edit.cancel')"
          @click="emit('cancel-edit')"
        >
          <X class="size-3.5" />
        </button>
      </div>
      <div v-else-if="props.replyTo" class="flex items-center gap-2 border-b bg-muted/30 px-3 py-1.5 text-xs">
        <Reply class="size-3.5 shrink-0 text-primary" />
        <span class="shrink-0 font-medium">{{ $t('chat.reply.title') }}</span>
        <span class="min-w-0 flex-1 truncate text-muted-foreground">{{ replySummary }}</span>
        <button
          type="button"
          class="grid size-6 shrink-0 place-items-center rounded text-muted-foreground hover:text-foreground"
          :aria-label="$t('chat.reply.cancel')"
          @click="emit('cancel-reply')"
        >
          <X class="size-3.5" />
        </button>
      </div>

      <div class="no-scrollbar flex items-center gap-1 overflow-x-auto border-b px-1.5 py-1">
        <template v-if="!props.editing">
          <input ref="fileInput" type="file" class="hidden" multiple @change="onPick" />
          <button
            type="button"
            class="grid size-9 shrink-0 place-items-center rounded-lg text-muted-foreground transition-[background-color,color,transform] duration-150 hover:bg-muted hover:text-foreground active:scale-90 disabled:pointer-events-none disabled:opacity-40"
            :disabled="pickDisabled"
            :aria-label="t('chat.attach')"
            :title="t('chat.attach')"
            @click="fileInput?.click()"
          >
            <Paperclip class="size-4" />
          </button>
          <StickerPicker :disabled="stickerDisabled" @send="onSticker" />
        </template>
        <button
          type="button"
          class="grid size-9 shrink-0 place-items-center rounded-lg transition-[background-color,color,transform] duration-150 active:scale-90 disabled:pointer-events-none disabled:opacity-40"
          :class="
            richMode ? 'bg-primary/10 text-primary' : 'text-muted-foreground hover:bg-muted hover:text-foreground'
          "
          :disabled="inputDisabled"
          :aria-label="t('chat.rich.toggle')"
          :aria-pressed="richMode"
          :title="richMode ? t('chat.rich.hint') : t('chat.rich.toggle')"
          @click="richMode = !richMode"
        >
          <Sparkles class="size-4" />
        </button>
        <span
          v-if="uploading > 0 || fileTask"
          class="flex shrink-0 items-center gap-1.5 px-1.5 text-[11px] text-muted-foreground"
        >
          <template v-if="fileTask">
            <UiSpinner v-if="fileTask.status !== 'failed'" class="size-3.5" />
            <span class="max-w-32 truncate" :title="fileTask.filename">{{ fileTask.filename }}</span>
            <span>{{ fileTask.percent }}%</span>
            <span v-if="fileTask.status === 'failed'">{{ t('upload.failed') }}</span>
            <button
              v-if="fileTask.status === 'failed'"
              type="button"
              class="shrink-0 text-primary hover:underline"
              @click="retryFileUpload"
            >
              {{ t('retry') }}
            </button>
            <button
              type="button"
              class="grid size-5 shrink-0 place-items-center rounded hover:text-foreground"
              :aria-label="t('cancel')"
              @click="cancelFileUpload"
            >
              <X class="size-3" />
            </button>
          </template>
          <template v-else> <UiSpinner class="size-3.5" />{{ t('upload') }} </template>
        </span>
      </div>

      <TransitionGroup
        v-if="!props.editing && attachments.length"
        name="attachments"
        tag="div"
        class="no-scrollbar relative flex items-start gap-2 overflow-x-auto px-2 pt-2 pb-1"
      >
        <div
          v-for="(item, index) in attachments"
          :key="item.id"
          class="relative flex w-20 shrink-0 flex-col items-center gap-1 rounded-lg border bg-muted/40 p-1.5 text-[10px]"
        >
          <button
            type="button"
            class="absolute -top-1.5 -right-1.5 z-10 grid size-5 place-items-center rounded-full border bg-card text-muted-foreground transition-transform duration-150 hover:text-foreground active:scale-90"
            :aria-label="t('remove')"
            @click="removeAttachment(index)"
          >
            <X class="size-3" />
          </button>
          <template v-if="item.kind === 'file'">
            <div class="grid size-16 place-items-center rounded bg-muted text-muted-foreground">
              <FileText class="size-6" />
            </div>
            <span class="w-full truncate text-center text-muted-foreground" :title="item.filename">
              {{ item.filename || t('chat.file.send') }}
            </span>
          </template>
          <template v-else>
            <img
              v-if="item.kind === 'image' && item.previewUrl"
              :src="item.previewUrl"
              alt=""
              class="size-16 rounded object-cover"
            />
            <div
              v-else
              class="grid size-16 place-items-center rounded bg-muted text-center text-[10px] leading-tight text-muted-foreground"
            >
              <template v-if="item.kind === 'voice'">
                {{ t('chat.voice.short') }} {{ Math.round((item.durationMs || 0) / 1000) }}s
              </template>
              <template v-else>{{ t('chat.video.short') }}</template>
            </div>
          </template>
          <span class="truncate text-muted-foreground">{{ formatBytes(item.size) }}</span>
        </div>
      </TransitionGroup>

      <div class="flex items-end gap-1.5 px-2 py-1.5">
        <textarea
          ref="input"
          v-model="text"
          rows="1"
          class="min-h-10 max-h-44 flex-1 resize-none self-center bg-transparent px-1 py-2 text-sm leading-relaxed outline-none placeholder:text-muted-foreground disabled:opacity-60"
          :disabled="inputDisabled && !props.editing"
          :placeholder="hasVoice || hasFile || props.editing ? '' : t('chat.placeholder')"
          @keydown="onKeydown"
          @keyup="onKeyup"
          @click="syncMention"
          @focus="syncMention"
          @blur="closeMention"
        />

        <VoiceRecorderBar v-if="!props.editing" :disabled="micDisabled" @recorded="onRecorded" />

        <UiButton
          type="button"
          size="icon"
          class="size-10 shrink-0 rounded-lg transition-transform duration-150 active:scale-90"
          :disabled="props.disabled || busy"
          :aria-label="t('chat.send')"
          @click="send"
        >
          <Send class="size-4" />
        </UiButton>
      </div>
    </div>
  </div>
</template>
