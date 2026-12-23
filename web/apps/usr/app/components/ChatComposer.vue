<script setup lang="ts">
import { File, FileText, Paperclip, Pencil, Reply, Send, Sparkles, X } from '@lucide/vue'
import { useLocalStorage } from '@vueuse/core'
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import type { AttachmentUploadOut, Message, Sticker } from '@sdk/client/usr'
import { parseRichTextSyntax, validateRichText } from '~/lib/richtext'
import type { RichText } from '~/lib/richtext'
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

const FILE_ACCEPT = '.pdf,.zip,.gz,.7z,.rar,.doc,.docx,.xls,.xlsx,.ppt,.pptx,.txt,.md,.csv'
const FILE_EXTENSIONS = new Set(FILE_ACCEPT.split(','))

const input = ref<HTMLTextAreaElement | null>(null)
const text = ref('')
const richMode = useLocalStorage('chat.rich-syntax', true)
const sending = ref(false)
const uploading = ref(0)
const fileInput = ref<HTMLInputElement | null>(null)
const docInput = ref<HTMLInputElement | null>(null)

type PendingAttachment = AttachmentUploadOut & { previewUrl?: string; filename?: string }
const attachments = ref<PendingAttachment[]>([])

const hasVoice = computed(() => attachments.value.some((a) => a.kind === 'voice'))
const hasMedia = computed(() => attachments.value.some((a) => a.kind === 'image' || a.kind === 'video'))
const hasFile = computed(() => attachments.value.some((a) => a.kind === 'file'))
const busy = computed(() => sending.value || uploading.value > 0)
const inputDisabled = computed(() => props.disabled || busy.value || hasVoice.value || hasFile.value || !!props.editing)
const pickDisabled = computed(
  () => props.disabled || busy.value || hasVoice.value || hasFile.value || attachments.value.length >= 9,
)
const micDisabled = computed(
  () => props.disabled || busy.value || hasMedia.value || hasFile.value || attachments.value.length > 0,
)
const fileDisabled = computed(() => props.disabled || busy.value || attachments.value.length > 0)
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
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

async function uploadOne(file: File, kind: 'image' | 'video' | 'voice', previewUrl?: string) {
  uploading.value += 1
  try {
    const out = await api.attachment.upload({ file, kind })
    attachments.value = [...attachments.value, { ...out, previewUrl }]
  } catch {
    if (previewUrl) URL.revokeObjectURL(previewUrl)
    toast.error(t('chat.upload.failed'))
  } finally {
    uploading.value -= 1
  }
}

function onPick(event: Event) {
  const target = event.target as HTMLInputElement
  const files = Array.from(target.files ?? [])
  target.value = ''
  if (!files.length) return
  const remaining = 9 - attachments.value.length
  if (files.length > remaining) {
    toast.error(t('chat.attachments.limit'))
  }
  const existingVideo = attachments.value.some((a) => a.kind === 'video')
  let videoUsed = existingVideo
  for (const file of files.slice(0, remaining)) {
    const isVideo = file.type.startsWith('video/')
    const isImage = file.type.startsWith('image/')
    if (!isVideo && !isImage) {
      toast.error(t('chat.attachments.unsupported'))
      continue
    }
    if (isVideo && videoUsed) {
      toast.error(t('chat.attachments.one.video'))
      continue
    }
    if (isVideo) videoUsed = true
    const previewUrl = isImage ? URL.createObjectURL(file) : undefined
    void uploadOne(file, isVideo ? 'video' : 'image', previewUrl)
  }
}

async function onPickFile(event: Event) {
  const target = event.target as HTMLInputElement
  const file = target.files?.[0]
  target.value = ''
  if (!file || fileDisabled.value) return
  const dot = file.name.lastIndexOf('.')
  const ext = dot >= 0 ? file.name.slice(dot).toLowerCase() : ''
  if (!FILE_EXTENSIONS.has(ext)) {
    toast.error(t('chat.file.invalid'))
    return
  }
  uploading.value += 1
  try {
    const out = await api.attachment.upload({ file, kind: 'file' })
    text.value = ''
    attachments.value = [{ ...out, filename: file.name }]
  } catch {
    toast.error(t('chat.upload.failed'))
  } finally {
    uploading.value -= 1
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

function currentRichText(): RichText {
  if (!richMode.value) return { text: text.value, entities: [] }
  return parseRichTextSyntax(text.value)
}

function resizeInput() {
  const el = input.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = `${Math.max(40, Math.min(el.scrollHeight, 176))}px`
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
    event.preventDefault()
    void send()
  }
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

async function submitEdit(current: RichText) {
  if (!props.editing) return
  const allowEmpty = (props.editing.attachments?.length ?? 0) > 0
  if (!current.text && !allowEmpty) {
    toast.error(t('chat.edit.empty'))
    return
  }
  sending.value = true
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
    text.value = ''
    await nextTick()
    resizeInput()
    input.value?.focus()
  } catch {
    toast.error(t('chat.edit.failed'))
  } finally {
    sending.value = false
  }
}

async function send() {
  if (props.disabled || busy.value) return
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
  try {
    await chat.$sendMessage(props.conversationId, {
      clientId: crypto.randomUUID(),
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
    text.value = ''
    clearAttachments()
    emit('sent')
    if (props.replyTo) emit('cancel-reply')
    await nextTick()
    resizeInput()
    input.value?.focus()
  } catch {
    toast.error(t('chat.send.failed'))
  } finally {
    sending.value = false
  }
}

watch(text, (next, previous) => {
  if (next && next !== previous) emit('typing')
  void nextTick(resizeInput)
})

watch(
  () => props.editing?.id,
  (id, previous) => {
    if (id && props.editing) {
      text.value = props.editing.text
      clearAttachments()
    } else if (previous) {
      text.value = ''
      clearAttachments()
    }
    void nextTick(resizeInput)
  },
)

onMounted(() => {
  void nextTick(resizeInput)
})
</script>

<template>
  <div class="shrink-0 border-t bg-card px-2 py-2 sm:px-3">
    <div
      class="overflow-hidden rounded-xl border bg-card transition-[border-color,box-shadow] duration-200 focus-within:border-primary/50 focus-within:shadow-[0_0_0_3px_color-mix(in_oklch,var(--primary)_12%,transparent)]"
      :class="props.disabled ? 'opacity-60' : ''"
    >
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
          <input
            ref="fileInput"
            type="file"
            class="hidden"
            accept="image/jpeg,image/png,image/webp,image/gif,video/mp4,video/webm,video/quicktime"
            multiple
            @change="onPick"
          />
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
          <input ref="docInput" type="file" class="hidden" :accept="FILE_ACCEPT" @change="onPickFile" />
          <button
            type="button"
            class="grid size-9 shrink-0 place-items-center rounded-lg text-muted-foreground transition-[background-color,color,transform] duration-150 hover:bg-muted hover:text-foreground active:scale-90 disabled:pointer-events-none disabled:opacity-40"
            :disabled="fileDisabled"
            :aria-label="t('chat.file.send')"
            :title="t('chat.file.send')"
            @click="docInput?.click()"
          >
            <File class="size-4" />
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
        <span v-if="uploading > 0" class="flex shrink-0 items-center gap-1.5 px-1.5 text-[11px] text-muted-foreground">
          <UiSpinner class="size-3.5" />{{ t('upload') }}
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
        />

        <VoiceRecorderBar v-if="!props.editing" :disabled="micDisabled" @recorded="onRecorded" />

        <UiButton
          type="button"
          size="icon"
          class="size-10 shrink-0 rounded-full transition-transform duration-150 active:scale-90"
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
