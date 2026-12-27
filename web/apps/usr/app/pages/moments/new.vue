<script setup lang="ts">
import { ImagePlus, X } from '@lucide/vue'
import { computed, onBeforeUnmount, ref } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import type { AttachmentUploadOut } from '@sdk/client/usr'
import { UPLOAD_MAX_ATTACHMENTS, formatBytes, mediaMaxMB, uploadErrorHint, uploadKindOf } from '~/lib/upload'

definePageMeta({
  name: 'moments-new',
})

const { t } = useI18n()
const app = useAppStore()
const mediaLimit = computed(() => mediaMaxMB(app.cfg))
const content = ref('')
const visibilityState = ref<{ visibility: string; audienceIds: number[] }>({
  visibility: 'friends',
  audienceIds: [],
})
const attachments = ref<(AttachmentUploadOut & { previewUrl?: string })[]>([])
const uploading = ref(0)
const submitting = ref(false)
const submitted = ref(false)
const fileInput = ref<HTMLInputElement | null>(null)

const maxLength = 5000
const remaining = computed(() => maxLength - content.value.length)
const dirty = computed(
  () =>
    !!content.value.trim() ||
    attachments.value.length > 0 ||
    visibilityState.value.visibility !== 'friends' ||
    visibilityState.value.audienceIds.length > 0,
)

function revoke(item: AttachmentUploadOut & { previewUrl?: string }) {
  if (item.previewUrl) URL.revokeObjectURL(item.previewUrl)
}

function removeAt(index: number) {
  const item = attachments.value[index]
  if (!item) return
  revoke(item)
  attachments.value = attachments.value.filter((_, i) => i !== index)
}

function onPick(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files ?? [])
  input.value = ''
  if (!files.length) return
  const remainingSlots = UPLOAD_MAX_ATTACHMENTS - attachments.value.length
  if (files.length > remainingSlots) toast.error(t('chat.attachments.limit'))
  let hasVideo = attachments.value.some((a) => a.kind === 'video')
  const maxBytes = mediaLimit.value * 1024 * 1024
  for (const file of files.slice(0, remainingSlots)) {
    const kind = uploadKindOf(file)
    if (kind !== 'image' && kind !== 'video') {
      toast.error(t('upload.invalid.type'))
      continue
    }
    if (file.size > maxBytes) {
      toast.error(t('upload.too.large', { size: formatBytes(maxBytes) }))
      continue
    }
    if (kind === 'video' && hasVideo) {
      toast.error(t('chat.attachments.one.video'))
      continue
    }
    if (kind === 'video') hasVideo = true
    const previewUrl = URL.createObjectURL(file)
    uploading.value += 1
    void api.attachment
      .upload({ file, kind }, { meta: { silent: true } })
      .then((out: AttachmentUploadOut) => {
        attachments.value = [...attachments.value, { ...out, previewUrl }]
      })
      .catch((err) => {
        URL.revokeObjectURL(previewUrl)
        const hint = uploadErrorHint(err, maxBytes)
        toast.error(hint ? t(hint.key, hint.params ?? {}) : t('upload.failed'))
      })
      .finally(() => {
        uploading.value -= 1
      })
  }
}

async function publish() {
  if (submitting.value) return
  if (uploading.value > 0) {
    toast.error(t('chat.upload.in.progress'))
    return
  }
  if (content.value.length > maxLength) {
    toast.error(t('moments.content.too.long'))
    return
  }
  if (!content.value.trim() && !attachments.value.length) {
    toast.error(t('moments.content.required'))
    return
  }
  if (visibilityState.value.visibility === 'selected' && !visibilityState.value.audienceIds.length) {
    toast.error(t('moments.audience.required'))
    return
  }
  submitting.value = true
  try {
    await api.post.create({
      content: content.value,
      visibility: visibilityState.value.visibility,
      audienceIds: visibilityState.value.visibility === 'selected' ? visibilityState.value.audienceIds : [],
      attachmentIds: attachments.value.map((a) => a.id),
    })
    submitted.value = true
    for (const item of attachments.value) revoke(item)
    attachments.value = []
    toast.success(t('moments.published'))
    await navigateTo({ name: 'moments' })
  } catch {
    toast.error(t('moments.publish.failed'))
  } finally {
    submitting.value = false
  }
}

onBeforeRouteLeave(() => {
  if (!dirty.value || submitted.value) return true
  return window.confirm(t('moments.discard'))
})

onBeforeUnmount(() => {
  for (const item of attachments.value) revoke(item)
})
</script>

<template>
  <div class="h-full overflow-y-auto">
    <div class="mx-auto flex w-full max-w-[640px] flex-col gap-4 px-4 py-5 md:pr-4 md:pl-14">
      <div class="flex items-center justify-between gap-3">
        <div>
          <h1 class="font-heading text-2xl font-semibold tracking-tight">{{ $t('moments.new.title') }}</h1>
          <p class="mt-0.5 text-sm text-muted-foreground">{{ $t('moments.new.desc') }}</p>
        </div>
        <UiButton variant="ghost" class="h-10" @click="navigateTo({ name: 'moments' })">
          {{ $t('cancel') }}
        </UiButton>
      </div>

      <div class="rounded-2xl border bg-card p-3">
        <UiTextarea
          v-model="content"
          :placeholder="$t('moments.new.placeholder')"
          rows="7"
          class="min-h-40 resize-none border-0 bg-transparent px-1 text-base shadow-none focus-visible:ring-0 md:text-sm"
        />
        <div class="mt-1 flex items-center justify-between px-1 text-xs text-muted-foreground">
          <span>{{ $t('moments.content.hint') }}</span>
          <span :class="remaining < 0 ? 'text-destructive' : ''">{{ content.length }}/{{ maxLength }}</span>
        </div>
      </div>

      <section class="rounded-2xl border bg-card p-3">
        <div class="flex items-center justify-between gap-2">
          <p class="text-sm font-medium">{{ $t('moments.attachments') }}</p>
          <input
            ref="fileInput"
            type="file"
            class="hidden"
            accept="image/jpeg,image/png,image/webp,image/gif,video/mp4,video/webm,video/quicktime"
            multiple
            @change="onPick"
          />
          <UiButton
            variant="outline"
            size="sm"
            class="h-10"
            :disabled="uploading > 0 || attachments.length >= UPLOAD_MAX_ATTACHMENTS"
            @click="fileInput?.click()"
          >
            <ImagePlus class="size-4" />{{ $t('moments.attachments.add') }}
          </UiButton>
        </div>
        <div v-if="attachments.length" class="mt-3 grid grid-cols-3 gap-1.5">
          <div
            v-for="(item, index) in attachments"
            :key="item.id"
            class="relative overflow-hidden rounded-lg border bg-muted"
          >
            <img
              v-if="item.kind === 'image' && item.previewUrl"
              :src="item.previewUrl"
              alt=""
              class="aspect-square w-full object-cover"
            />
            <div v-else class="flex aspect-square items-center justify-center text-xs text-muted-foreground">
              {{ $t('chat.video.short') }}
            </div>
            <button
              type="button"
              class="absolute top-1 right-1 grid size-7 place-items-center rounded-full bg-background/90 text-muted-foreground shadow-sm"
              :aria-label="$t('remove')"
              @click="removeAt(index)"
            >
              <X class="size-3.5" />
            </button>
          </div>
        </div>
        <p v-if="uploading > 0" class="mt-2 flex items-center gap-2 text-xs text-muted-foreground">
          <UiSpinner class="size-3.5" />{{ $t('moments.uploading') }}
        </p>
      </section>

      <section class="rounded-2xl border bg-card p-3">
        <p class="mb-2 text-sm font-medium">{{ $t('moments.visibility.label') }}</p>
        <MomentVisibilityPicker v-model="visibilityState" />
      </section>

      <div class="flex justify-end">
        <UiButton class="h-11 px-8 font-heading text-base" :disabled="submitting || uploading > 0" @click="publish">
          {{ $t('moments.publish') }}
        </UiButton>
      </div>
    </div>
  </div>
</template>
