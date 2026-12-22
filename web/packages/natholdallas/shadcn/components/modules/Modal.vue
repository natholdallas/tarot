<script setup lang="ts">
const props = withDefaults(
  defineProps<{
    title?: string
    description?: string
    loading?: boolean
    noFooter?: boolean
    noCancel?: boolean
    noConfirm?: boolean
    class?: string
    draggable?: boolean
  }>(),
  { draggable: true },
)
defineEmits<{
  (e: 'cancel'): void
  (e: 'confirm'): void
}>()

const open = defineModel<boolean>('open', { default: false })

// Drag offsets layered on top of the centered translate. Plain variables, not
// reactive state: a pointer move must never trigger a Vue re-render.
let offsetX = 0
let offsetY = 0
const dragging = ref(false)
let dragEl: HTMLElement | null = null
let pointerId: number | null = null
let startX = 0
let startY = 0
let startOffsetX = 0
let startOffsetY = 0
let latestX = 0
let latestY = 0
let frame = 0

function commit() {
  if (!dragEl) return
  offsetX = startOffsetX + latestX - startX
  offsetY = startOffsetY + latestY - startY
  dragEl.style.translate = `calc(-50% + ${offsetX}px) calc(-50% + ${offsetY}px)`
}

function schedule() {
  if (!frame) {
    frame = requestAnimationFrame(() => {
      frame = 0
      commit()
    })
  }
}

// Only the header drags; interactive elements keep their own behavior. A
// consumer's scrollable body must not move the dialog either.
function ignorePointer(e: PointerEvent): boolean {
  const t = e.target as Element | null
  if (!t || !t.closest('[data-drag-handle]')) return true
  return !!t.closest(
    'button, a, input, textarea, select, label, [contenteditable], [data-slot="dialog-close"]',
  )
}

function onPointerDown(e: PointerEvent) {
  if (!props.draggable || e.button !== 0) return
  if (ignorePointer(e)) return
  e.preventDefault()
  dragEl = e.currentTarget as HTMLElement
  pointerId = e.pointerId
  startX = e.clientX
  startY = e.clientY
  latestX = e.clientX
  latestY = e.clientY
  startOffsetX = offsetX
  startOffsetY = offsetY
  // The dialog root carries a CSS transition used by the open/close animation;
  // keeping it during a drag makes the element trail the cursor.
  dragEl.style.transition = 'none'
  dragging.value = true
  dragEl.setPointerCapture?.(e.pointerId)
  window.addEventListener('pointerup', finish)
  window.addEventListener('pointercancel', finish)
  window.addEventListener('blur', finish)
  dragEl.addEventListener('lostpointercapture', finish)
}

function onPointerMove(e: PointerEvent) {
  if (!dragging.value) return
  if (e.buttons === 0) {
    finish()
    return
  }
  latestX = e.clientX
  latestY = e.clientY
  schedule()
}

function finish() {
  if (frame) {
    cancelAnimationFrame(frame)
    frame = 0
    commit()
  }
  window.removeEventListener('pointerup', finish)
  window.removeEventListener('pointercancel', finish)
  window.removeEventListener('blur', finish)
  if (dragEl) {
    dragEl.removeEventListener('lostpointercapture', finish)
    if (pointerId !== null && dragEl.hasPointerCapture?.(pointerId))
      dragEl.releasePointerCapture(pointerId)
    dragEl.style.transition = ''
  }
  dragEl = null
  pointerId = null
  dragging.value = false
}

onBeforeUnmount(finish)

// Each opening returns to the center: the dialog content is unmounted on close,
// so a fresh element starts from the default centered translate.
watch(open, (v) => {
  if (v) {
    offsetX = 0
    offsetY = 0
    dragging.value = false
    dragEl = null
  }
})

const contentClass = computed(() => [
  props.class,
  dragging.value && 'cursor-move select-none transition-none will-change-[translate]',
])
</script>

<template>
  <UiDialog v-model:open="open" modal>
    <UiDialogContent
      :class="contentClass"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
    >
      <div data-drag-handle class="touch-none select-none">
        <UiDialogTitle>{{ title ?? '' }}</UiDialogTitle>
        <UiDialogDescription>{{ description ?? '' }}</UiDialogDescription>
      </div>
      <div>
        <slot />
      </div>
      <UiDialogFooter v-if="!noFooter">
        <UiButton v-if="!noCancel" @click="$emit('cancel')" :disabled="loading" variant="secondary">
          {{ $t('cancel') }}
        </UiButton>
        <UiButton v-if="!noConfirm" @click="$emit('confirm')" :disabled="loading" variant="default">
          <UiSpinner v-if="loading" class="animate-spin" />
          {{ $t('confirm') }}
        </UiButton>
      </UiDialogFooter>
    </UiDialogContent>
  </UiDialog>
</template>
