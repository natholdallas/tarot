<script setup lang="ts">
import { RefreshCw, RotateCcw, RotateCw, UserRound, ZoomIn, ZoomOut } from '@lucide/vue'
import { canvasToFile } from '~/lib/image'

// Loaded on demand: the cropper plus its stylesheet is ~110 KB that the
// settings page should not pay for until the user actually opens the dialog.
const Cropper = defineAsyncComponent(() => import('vue-advanced-cropper').then((m) => m.Cropper))

const props = withDefaults(
  defineProps<{
    src: string
    sourceSize: { width: number; height: number }
    filenamePrefix?: string
  }>(),
  { filenamePrefix: 'image' },
)

const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ cropped: [file: File] }>()

const PREVIEW_CANVAS = { width: 160, height: 160 }
const MAX_PANEL_WIDTH = 320
const MAX_PANEL_HEIGHT = 420

// Corner handles only: the stencil is locked to 1:1, so edge handles add nothing.
const STENCIL_PROPS = {
  aspectRatio: 1,
  handlers: { eastNorth: true, westNorth: true, eastSouth: true, westSouth: true },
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

const cropping = ref(false)
const cropper = ref<CropperRef>()
const canvasSize = ref<{ width: number; height: number } | true>({ ...PREVIEW_CANVAS })
const zoom = ref(1)
const previewUrl = ref('')
let lastZoom = 1

const panelStyle = computed(() => {
  const { width, height } = props.sourceSize
  if (!width || !height) return { width: `${MAX_PANEL_WIDTH}px`, height: `${MAX_PANEL_HEIGHT}px` }
  const scale = Math.min(MAX_PANEL_WIDTH / width, MAX_PANEL_HEIGHT / height)
  return { width: `${Math.round(width * scale)}px`, height: `${Math.round(height * scale)}px` }
})

watch(
  () => open.value,
  async (value) => {
    cropping.value = value
    if (!value) {
      previewUrl.value = ''
      return
    }
    zoom.value = 1
    lastZoom = 1
    previewUrl.value = ''
    // The lazy component needs its stylesheet before it measures itself.
    await import('vue-advanced-cropper/dist/style.css')
    await nextTick()
    cropper.value?.refresh()
  },
)

watch(
  () => props.src,
  async () => {
    if (!open.value) return
    zoom.value = 1
    lastZoom = 1
    previewUrl.value = ''
    await nextTick()
    cropper.value?.refresh()
  },
)

function setZoom(next: number) {
  const clamped = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, next))
  if (Math.abs(clamped - lastZoom) < 0.001) return
  cropper.value?.zoom(clamped / lastZoom)
  lastZoom = clamped
  zoom.value = clamped
}

function onZoomInput(event: Event) {
  setZoom(Number((event.target as HTMLInputElement).value))
}

function rotateBy(angle: number) {
  cropper.value?.rotate(angle)
}

function resetCropper() {
  cropper.value?.reset()
  zoom.value = 1
  lastZoom = 1
  previewUrl.value = ''
}

function onChange({ canvas }: { canvas?: HTMLCanvasElement | null }) {
  previewUrl.value = canvas?.toDataURL('image/png') ?? ''
}

function cancel() {
  open.value = false
}

async function confirm() {
  // Swap to the native canvas only for the final render, so the live preview
  // stays cheap while the uploaded file keeps the crop's full resolution.
  canvasSize.value = true
  await nextTick()
  const canvas = cropper.value?.getResult().canvas
  canvasSize.value = { ...PREVIEW_CANVAS }
  if (!canvas) return
  try {
    const file = await canvasToFile(canvas, props.filenamePrefix)
    emit('cropped', file)
    open.value = false
  } catch {
    // Keeping the dialog open lets the user retry without losing the crop.
  }
}
</script>

<template>
  <UiDialog v-model:open="open">
    <UiDialogContent :style="{ maxWidth: 'min(42rem, calc(100vw - 2rem))' }">
      <UiDialogHeader>
        <UiDialogTitle>{{ $t('avatar.crop.title') }}</UiDialogTitle>
        <UiDialogDescription>{{ $t('avatar.crop.desc') }}</UiDialogDescription>
      </UiDialogHeader>

      <div class="flex min-w-0 flex-col gap-5 sm:flex-row">
        <div class="avatar-cropper mx-auto min-w-0 shrink-0 bg-muted sm:mx-0" :style="panelStyle">
          <Cropper
            ref="cropper"
            :src="props.src"
            :stencil-props="STENCIL_PROPS"
            image-restriction="fit-area"
            :canvas="canvasSize"
            :debounce="false"
            :resize-image="{ wheel: false, touch: true }"
            class="block size-full"
            @change="onChange"
          />
        </div>

        <div class="flex min-w-0 flex-1 flex-col gap-4">
          <div class="flex items-center gap-3">
            <img
              v-if="previewUrl"
              :src="previewUrl"
              alt=""
              class="size-16 rounded-full bg-muted object-cover ring-1 ring-border"
            />
            <div v-else class="grid size-16 place-items-center rounded-full bg-muted text-muted-foreground">
              <UserRound class="size-6" />
            </div>
            <div class="min-w-0">
              <p class="text-sm font-medium">{{ $t('avatar.crop.preview') }}</p>
              <p class="text-xs text-muted-foreground">{{ $t('avatar.crop.hint') }}</p>
            </div>
          </div>

          <div class="space-y-2">
            <div class="flex items-center justify-between">
              <span class="text-sm font-medium">{{ $t('avatar.crop.zoom') }}</span>
              <span class="text-xs tabular-nums text-muted-foreground">{{ Math.round(zoom * 100) }}%</span>
            </div>
            <input
              type="range"
              min="1"
              max="3"
              step="0.01"
              :value="zoom"
              class="w-full accent-primary"
              :aria-label="$t('avatar.crop.zoom')"
              @input="onZoomInput"
            />
          </div>

          <div class="grid grid-cols-4 gap-2">
            <UiButton
              variant="outline"
              size="icon-sm"
              :title="$t('avatar.crop.zoom.out')"
              :aria-label="$t('avatar.crop.zoom.out')"
              @click="setZoom(zoom - ZOOM_STEP)"
            >
              <ZoomOut class="size-4" />
            </UiButton>
            <UiButton
              variant="outline"
              size="icon-sm"
              :title="$t('avatar.crop.zoom.in')"
              :aria-label="$t('avatar.crop.zoom.in')"
              @click="setZoom(zoom + ZOOM_STEP)"
            >
              <ZoomIn class="size-4" />
            </UiButton>
            <UiButton
              variant="outline"
              size="icon-sm"
              :title="$t('avatar.crop.rotate.left')"
              :aria-label="$t('avatar.crop.rotate.left')"
              @click="rotateBy(-90)"
            >
              <RotateCcw class="size-4" />
            </UiButton>
            <UiButton
              variant="outline"
              size="icon-sm"
              :title="$t('avatar.crop.rotate.right')"
              :aria-label="$t('avatar.crop.rotate.right')"
              @click="rotateBy(90)"
            >
              <RotateCw class="size-4" />
            </UiButton>
          </div>

          <UiButton variant="ghost" size="sm" class="self-start" @click="resetCropper">
            <RefreshCw class="size-4" />{{ $t('avatar.crop.reset') }}
          </UiButton>
        </div>
      </div>

      <UiDialogFooter>
        <UiButton variant="outline" @click="cancel">{{ $t('cancel') }}</UiButton>
        <UiButton @click="confirm">
          {{ $t('confirm') }}
        </UiButton>
      </UiDialogFooter>
    </UiDialogContent>
  </UiDialog>
</template>

<style scoped>
.avatar-cropper :deep(.vue-advanced-cropper__background) {
  background: var(--muted);
}
/* The library's own scrim outside the stencil (black @ 0.5) reads as a neutral
   dim; a theme colour there tints the whole ring. */
.avatar-cropper :deep(.vue-line-wrapper) {
  display: none;
}
/* White dot with a theme ring so the corner stays visible on any image. */
.avatar-cropper :deep(.vue-simple-handler) {
  width: 12px;
  height: 12px;
  border: 2px solid var(--primary);
  border-radius: 9999px;
  background: var(--background);
}
.avatar-cropper :deep(.vue-advanced-cropper__stencil-wrapper) {
  outline: 1px solid var(--border);
}
</style>
