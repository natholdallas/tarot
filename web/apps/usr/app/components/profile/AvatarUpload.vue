<script setup lang="ts">
import { Camera, Loader2, UserRound } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import { IMAGE_ACCEPT, prepareImageFile } from '~/lib/image'

// The dialog is a sibling root, so the parent's class must land on the row.
defineOptions({ inheritAttrs: false })

// Avatar picker: the user selects a local image, crops it in a modal, and the
// cropped result is uploaded at the source resolution. The backend stores the
// bytes verbatim, so the aspect ratio and output size are decided here.
const model = defineModel<string>({ default: '' })

const { t } = useI18n()
const app = useAppStore()
app.$load()

const MAX_INPUT_SIZE = 10 * 1024 * 1024
const MAX_INPUT_DIMENSION = 4096

const src = ref('')
const cropping = ref(false)
const sourceSize = ref({ width: 0, height: 0 })
const fileInput = ref<HTMLInputElement>()

const { loading: uploading, send: upload } = useRequest((file: File) => api.profile.uploadAvatar({ file }), {
  immediate: false,
}).onSuccess(({ data }) => {
  model.value = data.avatar
  cropping.value = false
})

const { loading: removing, send: remove } = useRequest(() => api.profile.deleteAvatar(), {
  immediate: false,
}).onSuccess(({ data }) => {
  model.value = data.avatar
})

function clearSrc() {
  if (src.value) {
    URL.revokeObjectURL(src.value)
    src.value = ''
  }
}

watch(cropping, (open) => {
  if (!open) clearSrc()
})

onUnmounted(clearSrc)

async function onPick(e: Event) {
  const el = e.target as HTMLInputElement
  const file = el.files?.[0]
  // Reset immediately so picking the same file twice fires change again.
  el.value = ''
  if (!file) return
  const prepared = await prepareImageFile(file, { maxSize: MAX_INPUT_SIZE, maxDimension: MAX_INPUT_DIMENSION })
  if ('error' in prepared) {
    toast.error(
      prepared.error === 'type'
        ? t('avatar.invalid.type')
        : prepared.error === 'size'
          ? t('avatar.invalid.size')
          : t('avatar.invalid.dimensions'),
    )
    return
  }
  clearSrc()
  sourceSize.value = { width: prepared.width, height: prepared.height }
  src.value = prepared.url
  cropping.value = true
}

function onCropped(file: File) {
  upload(file)
}
</script>

<template>
  <div v-bind="$attrs" class="flex items-center gap-4">
    <button
      type="button"
      class="relative grid size-16 shrink-0 cursor-pointer place-items-center overflow-hidden rounded-full bg-muted text-muted-foreground transition hover:opacity-80 disabled:pointer-events-none disabled:opacity-50"
      :disabled="uploading || removing"
      @click="fileInput?.click()"
    >
      <UiAvatar class="size-full rounded-full">
        <UiAvatarImage v-if="model" :src="app.mediaUrl(model)" alt="" class="size-full object-cover" />
        <UiAvatarFallback v-else class="bg-transparent">
          <UserRound class="size-6" />
        </UiAvatarFallback>
      </UiAvatar>
      <span class="absolute bottom-1 right-1 grid size-5 place-items-center rounded-full bg-background shadow-sm">
        <Camera class="size-3" />
      </span>
      <Loader2 v-if="uploading" class="absolute size-5 animate-spin" />
    </button>
    <input
      ref="fileInput"
      type="file"
      class="sr-only"
      :accept="IMAGE_ACCEPT.join(',')"
      :disabled="uploading || removing"
      @change="onPick"
    />
    <div class="min-w-0 space-y-1">
      <p class="text-sm font-medium">{{ $t('avatar') }}</p>
      <UiButton
        v-if="model"
        variant="link"
        size="xs"
        class="h-auto p-0 text-muted-foreground"
        :disabled="uploading || removing"
        @click="remove()"
      >
        {{ $t('avatar.remove') }}
      </UiButton>
    </div>
  </div>

  <ImageCropDialog
    v-model:open="cropping"
    :src="src"
    :source-size="sourceSize"
    filename-prefix="avatar"
    @cropped="onCropped"
  />
</template>
