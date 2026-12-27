<script lang="ts" setup>
import type { ToasterProps } from 'vue-sonner'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { CircleCheckIcon, InfoIcon, Loader2Icon, OctagonXIcon, TriangleAlertIcon, XIcon } from '@lucide/vue'
import { Toaster as Sonner } from 'vue-sonner'
import { cn } from '@/lib/utils'

const props = defineProps<ToasterProps>()

// Keep toasts phone-friendly: a single, content-width pill tucked under the
// mobile top bar, instead of vue-sonner's full-width stack above the bottom
// navigation (which covers the composer and nav on every action).
const mobile = ref(false)
let media: MediaQueryList | null = null

function sync() {
  mobile.value = media?.matches ?? false
}

onMounted(() => {
  media = window.matchMedia('(max-width: 767px)')
  sync()
  media.addEventListener('change', sync)
})

onBeforeUnmount(() => {
  media?.removeEventListener('change', sync)
  media = null
})

const toasterProps = computed<ToasterProps>(() => {
  const { class: cls, style, ...rest } = props
  return {
    ...rest,
    duration: props.duration ?? (mobile.value ? 2200 : 3000),
    visibleToasts: props.visibleToasts ?? (mobile.value ? 1 : 3),
    gap: props.gap ?? (mobile.value ? 8 : 14),
    position: props.position ?? (mobile.value ? 'top-right' : 'bottom-right'),
    class: cn('toaster group', cls),
    style: {
      '--normal-bg': 'var(--popover)',
      '--normal-text': 'var(--popover-foreground)',
      '--normal-border': 'var(--border)',
      '--border-radius': 'var(--radius)',
      ...style,
    },
  }
})
</script>

<template>
  <Sonner v-bind="toasterProps">
    <template #success-icon>
      <CircleCheckIcon class="size-4" />
    </template>
    <template #info-icon>
      <InfoIcon class="size-4" />
    </template>
    <template #warning-icon>
      <TriangleAlertIcon class="size-4" />
    </template>
    <template #error-icon>
      <OctagonXIcon class="size-4" />
    </template>
    <template #loading-icon>
      <div>
        <Loader2Icon class="size-4 animate-spin" />
      </div>
    </template>
    <template #close-icon>
      <XIcon class="size-4" />
    </template>
  </Sonner>
</template>
