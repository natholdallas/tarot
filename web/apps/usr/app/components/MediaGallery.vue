<script setup lang="ts">
import {
  Check,
  Download,
  ImageOff,
  Loader2,
  Pencil,
  RefreshCw,
  RotateCcw,
  RotateCw,
  X,
  ZoomIn,
  ZoomOut,
} from '@lucide/vue'
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import type { Attachment } from '@sdk/client/usr'
import { mediaCache } from '~/lib/mediaCache'

const Cropper = defineAsyncComponent(() => import('vue-advanced-cropper').then((m) => m.Cropper))

const props = defineProps<{ items: Attachment[] }>()

const { t } = useI18n()
const app = useAppStore()
const auth = useAuthStore()

const urls = ref<Record<number, string>>({})
const retried = ref<Record<number, boolean>>({})
const failed = ref<Record<number, boolean>>({})
const lightbox = ref<Attachment | null>(null)
const objectUrls = new Set<string>()
const playingVideoId = ref<number | null>(null)
const pendingVideoUrls = new Map<number, string>()

function releaseObjectUrls() {
  for (const url of objectUrls) URL.revokeObjectURL(url)
  objectUrls.clear()
  pendingVideoUrls.clear()
  playingVideoId.value = null
}

function rememberHandle(handle: { src: string }): string {
  if (handle.src.startsWith('blob:')) objectUrls.add(handle.src)
  return handle.src
}

async function resolveCached(item: Attachment, download: boolean) {
  if (!item.id || auth.id <= 0) return
  const handle = download
    ? await mediaCache.resolveAttachment(auth.id, item)
    : await mediaCache.readCachedAttachment(auth.id, item)
  if (!handle) return
  const src = rememberHandle(handle)
  urls.value = { ...urls.value, [item.id]: src }
  if (failed.value[item.id]) {
    const nextFailed = { ...failed.value }
    Reflect.deleteProperty(nextFailed, item.id)
    failed.value = nextFailed
  }
  if (lightbox.value?.id === item.id) cropper.value?.refresh?.()
}

function onVideoPlay(vid: Attachment) {
  playingVideoId.value = vid.id
  if (!auth.offline) {
    void resolveCached(vid, true).then(() => {
      const next = urls.value[vid.id]
      if (!next) return
      if (playingVideoId.value === vid.id) pendingVideoUrls.set(vid.id, next)
    })
  }
}

function onVideoPause(vid: Attachment) {
  if (playingVideoId.value !== vid.id) return
  playingVideoId.value = null
  const pending = pendingVideoUrls.get(vid.id)
  if (!pending) return
  pendingVideoUrls.delete(vid.id)
  urls.value = { ...urls.value, [vid.id]: pending }
}

const EDIT_PREVIEW_CANVAS = { maxWidth: 1024, maxHeight: 1024 }
const EDIT_OUTPUT_CANVAS = { maxWidth: 4096, maxHeight: 4096 }
const EDIT_STENCIL_PROPS = {
  handlers: {
    eastNorth: true,
    north: true,
    westNorth: true,
    east: true,
    west: true,
    eastSouth: true,
    south: true,
    westSouth: true,
  },
}
const MIN_ZOOM = 1
const MAX_ZOOM = 3
const ZOOM_STEP = 0.2

type CropperRef = {
  getResult: () => { canvas: HTMLCanvasElement | null }
  zoom: (factor: number) => void
  rotate: (angle: number) => void
  reset: () => void
  refresh: () => void
}

type EditedImage = { id: number; url: string; blob: Blob }

const editing = ref(false)
const editLoading = ref(false)
const savingEdit = ref(false)
const savingImage = ref(false)
const editSrc = ref('')
const editCanvas = ref<{ maxWidth: number; maxHeight: number }>({ ...EDIT_PREVIEW_CANVAS })
const cropper = ref<CropperRef>()
const zoom = ref(1)
let lastZoom = 1
const edited = ref<EditedImage | null>(null)

watch(
  () => props.items.map((item) => `${item.id}:${item.url}`).join(','),
  () => {
    releaseObjectUrls()
    urls.value = {}
    retried.value = {}
    failed.value = {}
    if (lightbox.value && !props.items.some((item) => item.id === lightbox.value?.id)) {
      closeLightbox()
    }
    for (const item of props.items) {
      if (item.kind === 'image') void resolveCached(item, true)
      else if (item.kind === 'video') void resolveCached(item, false)
    }
  },
  { immediate: true },
)

watch(lightbox, (next) => {
  if (!next) resetLightbox()
})

const images = computed(() => props.items.filter((item) => item.kind === 'image'))
const videos = computed(() => props.items.filter((item) => item.kind === 'video'))

const previewSrc = computed(() => {
  const item = lightbox.value
  if (!item) return ''
  if (edited.value?.id === item.id) return edited.value.url
  return urlOf(item)
})

function urlOf(item: Attachment): string {
  return urls.value[item.id] ?? app.apiUrl(item.url)
}

function clearEditSrc() {
  if (!editSrc.value) return
  URL.revokeObjectURL(editSrc.value)
  editSrc.value = ''
}

function clearEdited() {
  if (!edited.value) return
  URL.revokeObjectURL(edited.value.url)
  edited.value = null
}

function resetLightbox() {
  editing.value = false
  editLoading.value = false
  savingEdit.value = false
  clearEditSrc()
  clearEdited()
  zoom.value = 1
  lastZoom = 1
}

function closeLightbox() {
  lightbox.value = null
}

async function fetchBlob(src: string, item?: Attachment): Promise<Blob> {
  let res = await fetch(src, { credentials: 'include' })
  if (res.status === 403 && item?.id) {
    const out = await api.attachment.refreshAttachmentURL(item.id)
    const fresh = app.apiUrl(out.url)
    if (fresh) {
      urls.value = { ...urls.value, [item.id]: fresh }
      res = await fetch(fresh, { credentials: 'include' })
    }
  }
  if (!res.ok) throw new Error(`image fetch failed: ${res.status}`)
  return res.blob()
}

function extensionFor(item: Attachment, type?: string): string {
  const mime = (type || item.mime || '').toLowerCase()
  if (mime.includes('png')) return 'png'
  if (mime.includes('webp')) return 'webp'
  if (mime.includes('gif')) return 'gif'
  if (mime.includes('jpeg') || mime.includes('jpg')) return 'jpg'
  const match = /\.([a-z0-9]+)(?:\?|$)/i.exec(item.url || '')
  return match?.[1]?.toLowerCase() || 'png'
}

function downloadName(item: Attachment, type?: string): string {
  return `image-${item.id}.${extensionFor(item, type)}`
}

function triggerDownload(url: string, name: string) {
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.rel = 'noopener'
  document.body.appendChild(link)
  link.click()
  link.remove()
}

function setZoom(next: number) {
  const clamped = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, next))
  if (Math.abs(clamped - lastZoom) < 0.001) return
  cropper.value?.zoom(clamped / lastZoom)
  lastZoom = clamped
  zoom.value = clamped
}

function rotateBy(angle: number) {
  cropper.value?.rotate(angle)
}

function resetCropper() {
  cropper.value?.reset()
  zoom.value = 1
  lastZoom = 1
}

async function startEdit() {
  const item = lightbox.value
  if (!item || editLoading.value) return
  editLoading.value = true
  try {
    const blob = await fetchBlob(previewSrc.value, item)
    const url = URL.createObjectURL(blob)
    clearEditSrc()
    editSrc.value = url
    zoom.value = 1
    lastZoom = 1
    editCanvas.value = { ...EDIT_PREVIEW_CANVAS }
    editing.value = true
    await import('vue-advanced-cropper/dist/style.css')
    await nextTick()
    cropper.value?.refresh()
  } catch {
    toast.error(t('media.edit.failed'))
  } finally {
    editLoading.value = false
  }
}

function cancelEdit() {
  if (savingEdit.value) return
  editing.value = false
  clearEditSrc()
  zoom.value = 1
  lastZoom = 1
}

async function saveEdit() {
  const item = lightbox.value
  if (!item || !cropper.value || savingEdit.value) return
  savingEdit.value = true
  try {
    editCanvas.value = { ...EDIT_OUTPUT_CANVAS }
    await nextTick()
    const canvas = cropper.value.getResult().canvas
    editCanvas.value = { ...EDIT_PREVIEW_CANVAS }
    if (!canvas) throw new Error('no crop result')
    const blob = await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob((out) => (out ? resolve(out) : reject(new Error('image encode failed'))), 'image/webp', 0.92)
    })
    clearEdited()
    edited.value = { id: item.id, url: URL.createObjectURL(blob), blob }
    triggerDownload(edited.value.url, downloadName(item, blob.type))
    editing.value = false
    clearEditSrc()
    toast.success(t('media.saved'))
  } catch {
    toast.error(t('media.save.failed'))
  } finally {
    editCanvas.value = { ...EDIT_PREVIEW_CANVAS }
    savingEdit.value = false
  }
}

async function saveImage() {
  const item = lightbox.value
  if (!item || savingImage.value) return
  savingImage.value = true
  try {
    if (edited.value?.id === item.id) {
      triggerDownload(edited.value.url, downloadName(item, edited.value.blob.type))
    } else {
      const blob = await fetchBlob(previewSrc.value, item)
      const url = URL.createObjectURL(blob)
      triggerDownload(url, downloadName(item, blob.type))
      setTimeout(() => URL.revokeObjectURL(url), 1000)
    }
    toast.success(t('media.saved'))
  } catch {
    toast.error(t('media.save.failed'))
  } finally {
    savingImage.value = false
  }
}

async function onError(item: Attachment) {
  if (failed.value[item.id]) return
  if (retried.value[item.id]) {
    failed.value = { ...failed.value, [item.id]: true }
    return
  }
  retried.value = { ...retried.value, [item.id]: true }
  try {
    const out = await api.attachment.refreshAttachmentURL(item.id)
    urls.value = { ...urls.value, [item.id]: app.apiUrl(out.url) }
    if (lightbox.value?.id === item.id) {
      cropper.value?.refresh()
    }
  } catch {
    failed.value = { ...failed.value, [item.id]: true }
  }
}

onBeforeUnmount(() => {
  clearEditSrc()
  clearEdited()
  releaseObjectUrls()
})
</script>

<template>
  <div class="flex flex-col gap-2">
    <div
      v-if="images.length"
      class="grid max-w-md gap-1.5"
      :class="images.length === 1 ? 'grid-cols-1' : 'grid-cols-2'"
    >
      <button
        v-for="img in images"
        :key="img.id"
        type="button"
        class="overflow-hidden rounded-lg border text-left transition-[transform,border-color,box-shadow] duration-200 hover:scale-[1.01] hover:border-primary/30 hover:shadow-md active:scale-[0.99]"
        :class="
          images.length === 1
            ? img.width && img.height && !failed[img.id]
              ? 'w-fit max-w-md bg-transparent'
              : 'aspect-video w-full max-w-md bg-muted'
            : 'aspect-square w-full max-w-md bg-muted'
        "
        :aria-label="t('media.preview')"
        @click="lightbox = img"
      >
        <img
          v-if="!failed[img.id]"
          :src="urlOf(img)"
          :width="img.width || undefined"
          :height="img.height || undefined"
          alt=""
          loading="lazy"
          decoding="async"
          class="block transition-transform duration-300"
          :class="images.length === 1 ? 'h-auto w-auto max-h-80 max-w-full object-contain' : 'size-full object-cover'"
          @error="onError(img)"
        />
        <span
          v-else
          class="flex items-center justify-center gap-1.5 text-xs text-muted-foreground"
          :class="images.length === 1 ? 'aspect-video w-full' : 'size-full'"
        >
          <ImageOff class="size-4" />{{ t('media.unavailable') }}
        </span>
      </button>
    </div>

    <div v-if="videos.length" class="grid max-w-md gap-2" :class="videos.length > 1 ? 'grid-cols-2' : 'grid-cols-1'">
      <div
        v-for="vid in videos"
        :key="vid.id"
        class="overflow-hidden rounded-lg border bg-black transition-shadow duration-200 hover:shadow-md"
      >
        <video
          v-if="!failed[vid.id]"
          :src="urlOf(vid)"
          controls
          playsinline
          preload="metadata"
          class="block max-h-80 w-full"
          @play="onVideoPlay(vid)"
          @pause="onVideoPause(vid)"
          @ended="onVideoPause(vid)"
          @error="onError(vid)"
        />
        <span v-else class="flex aspect-video w-full items-center justify-center gap-1.5 text-xs text-muted-foreground">
          <ImageOff class="size-4" />{{ t('media.unavailable') }}
        </span>
      </div>
    </div>

    <UiDialog
      :open="!!lightbox"
      @update:open="
        (value: boolean) => {
          if (!value) closeLightbox()
        }
      "
    >
      <UiDialogContent
        :show-close-button="false"
        class="fixed inset-0 flex h-dvh w-full max-w-none translate-x-0 translate-y-0 flex-col items-center justify-center gap-2 border-0 bg-transparent p-0 shadow-none focus:outline-none sm:max-w-none"
        @click.self="closeLightbox"
      >
        <UiDialogTitle class="sr-only">{{ t('media.preview') }}</UiDialogTitle>
        <div v-if="lightbox" class="relative max-h-[92dvh] max-w-[92vw]">
          <template v-if="!editing">
            <div class="absolute right-0 bottom-full mb-2 flex items-center justify-end gap-1.5">
              <UiButton variant="secondary" size="sm" :disabled="editLoading" @click="startEdit">
                <Loader2 v-if="editLoading" class="animate-spin" />
                <Pencil v-else class="size-3.5" />{{ t('media.edit') }}
              </UiButton>
              <UiButton variant="secondary" size="sm" :disabled="savingImage" @click="saveImage">
                <Loader2 v-if="savingImage" class="animate-spin" />
                <Download v-else class="size-3.5" />{{ t('media.save') }}
              </UiButton>
              <UiButton
                variant="secondary"
                size="icon-sm"
                :aria-label="t('media.close')"
                :title="t('media.close')"
                @click="closeLightbox"
              >
                <X class="size-4" />
              </UiButton>
            </div>
            <img
              :src="previewSrc"
              alt=""
              class="block min-h-0 max-h-[calc(90dvh-2.5rem)] max-w-[92vw] rounded-lg object-contain"
            />
          </template>
          <template v-else>
            <div class="absolute right-0 bottom-full left-0 mb-2 flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-1.5">
                <UiButton
                  variant="secondary"
                  size="icon-sm"
                  :title="t('media.zoom.out')"
                  :aria-label="t('media.zoom.out')"
                  @click="setZoom(zoom - ZOOM_STEP)"
                >
                  <ZoomOut class="size-4" />
                </UiButton>
                <UiButton
                  variant="secondary"
                  size="icon-sm"
                  :title="t('media.zoom.in')"
                  :aria-label="t('media.zoom.in')"
                  @click="setZoom(zoom + ZOOM_STEP)"
                >
                  <ZoomIn class="size-4" />
                </UiButton>
                <UiButton
                  variant="secondary"
                  size="icon-sm"
                  :title="t('media.rotate.left')"
                  :aria-label="t('media.rotate.left')"
                  @click="rotateBy(-90)"
                >
                  <RotateCcw class="size-4" />
                </UiButton>
                <UiButton
                  variant="secondary"
                  size="icon-sm"
                  :title="t('media.rotate.right')"
                  :aria-label="t('media.rotate.right')"
                  @click="rotateBy(90)"
                >
                  <RotateCw class="size-4" />
                </UiButton>
                <UiButton
                  variant="secondary"
                  size="icon-sm"
                  :title="t('media.reset')"
                  :aria-label="t('media.reset')"
                  @click="resetCropper"
                >
                  <RefreshCw class="size-4" />
                </UiButton>
              </div>
              <div class="flex items-center gap-1.5">
                <UiButton variant="secondary" size="sm" :disabled="savingEdit" @click="cancelEdit">
                  {{ t('cancel') }}
                </UiButton>
                <UiButton size="sm" :disabled="savingEdit" @click="saveEdit">
                  <Loader2 v-if="savingEdit" class="animate-spin" />
                  <Check v-else class="size-3.5" />{{ t('media.save') }}
                </UiButton>
              </div>
            </div>
            <div
              class="cropper-panel h-[min(65dvh,600px)] w-[min(92vw,820px)] max-w-[92vw] overflow-hidden rounded-lg bg-muted/60"
            >
              <Cropper
                ref="cropper"
                :src="editSrc"
                :stencil-props="EDIT_STENCIL_PROPS"
                :canvas="editCanvas"
                :debounce="false"
                :resize-image="{ wheel: false, touch: true }"
                image-restriction="fit-area"
                class="block size-full"
              />
            </div>
          </template>
        </div>
      </UiDialogContent>
    </UiDialog>
  </div>
</template>

<style scoped>
.cropper-panel :deep(.vue-advanced-cropper__background) {
  background: var(--muted);
}
/* Theme-coloured corner handles stay visible on light and dark images. */
.cropper-panel :deep(.vue-simple-handler) {
  width: 12px;
  height: 12px;
  border: 2px solid var(--primary);
  border-radius: 9999px;
  background: var(--background);
}
.cropper-panel :deep(.vue-advanced-cropper__stencil-wrapper) {
  outline: 1px solid var(--border);
}
</style>
