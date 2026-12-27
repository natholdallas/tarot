<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch, nextTick } from 'vue'
import { LoaderCircle, Play, Pause, RotateCcw } from '@lucide/vue'
import { api } from '@sdk/client/usr'
import type { Attachment } from '@sdk/client/usr'
import { useI18n } from 'vue-i18n'
import { useCachedAttachment } from '~/composables/useCachedAttachment'

const props = defineProps<{ attachment: Attachment }>()

const { t } = useI18n()
const app = useAppStore()
const auth = useAuthStore()
const audio = ref<HTMLAudioElement | null>(null)
const freshUrl = ref('')
const cached = useCachedAttachment(() => props.attachment)
const url = computed(() => cached.src.value || freshUrl.value || app.apiUrl(props.attachment.url))
const playing = ref(false)
const loading = ref(false)
const failed = ref(false)
const retried = ref(false)
const current = ref(0)
const duration = ref(Math.max(0.1, (props.attachment.durationMs || 0) / 1000))

watch(
  () => props.attachment.url,
  () => {
    freshUrl.value = ''
    failed.value = false
    retried.value = false
    current.value = 0
  },
)

function format(seconds: number): string {
  const total = Math.max(0, Math.floor(seconds))
  return `${String(Math.floor(total / 60)).padStart(2, '0')}:${String(total % 60).padStart(2, '0')}`
}

async function refreshURL(): Promise<boolean> {
  try {
    const out = await api.attachment.refreshAttachmentURL(props.attachment.id)
    freshUrl.value = app.apiUrl(out.url)
    return true
  } catch {
    return false
  }
}

async function retry() {
  if (!(await refreshURL())) {
    failed.value = true
    return
  }
  failed.value = false
  retried.value = true
  await nextTick()
  audio.value?.load()
  await play()
}

async function play() {
  const el = audio.value
  if (!el) return
  loading.value = true
  if (!cached.src.value && !auth.offline) void cached.ensure()
  try {
    await el.play()
    playing.value = true
    failed.value = false
  } catch {
    if (!retried.value) {
      await retry()
    } else {
      failed.value = true
    }
  } finally {
    loading.value = false
  }
}

function toggle() {
  const el = audio.value
  if (!el) return
  if (el.paused) void play()
  else {
    el.pause()
    playing.value = false
  }
}

function onTimeUpdate() {
  const el = audio.value
  if (!el) return
  current.value = el.currentTime
  if (Number.isFinite(el.duration) && el.duration > 0) duration.value = el.duration
}

function onEnded() {
  playing.value = false
  current.value = 0
}

function onMetadata() {
  const el = audio.value
  if (el && Number.isFinite(el.duration) && el.duration > 0) duration.value = el.duration
  else if (props.attachment.durationMs) duration.value = props.attachment.durationMs / 1000
}

function onError() {
  if (!retried.value && !failed.value) {
    retried.value = true
    void refreshURL().then(async (ok: boolean) => {
      if (!ok) {
        failed.value = true
        return
      }
      await nextTick()
      audio.value?.load()
    })
  } else {
    failed.value = true
  }
}

function seek(event: Event) {
  const el = audio.value
  const value = Number((event.target as HTMLInputElement).value)
  if (!el || Number.isNaN(value)) return
  el.currentTime = value
  current.value = value
}

const progress = computed(() => (duration.value ? Math.min(100, (current.value / duration.value) * 100) : 0))

const WAVEFORM_BARS = [4, 7, 10, 6, 11, 8, 5, 8, 10, 6, 9, 5, 7, 10, 6, 8, 11, 5, 8, 4]

onMounted(() => {
  void cached.ensure().then((ok) => {
    if (!ok && auth.offline) failed.value = true
  })
})

onBeforeUnmount(() => {
  audio.value?.pause()
})
</script>

<template>
  <div class="flex min-w-40 items-center gap-2 py-0.5">
    <button
      type="button"
      class="group/play grid size-8 shrink-0 place-items-center rounded-full bg-[color-mix(in_srgb,var(--bubble-btn-bg)_16%,transparent)] transition duration-150 hover:bg-[color-mix(in_srgb,var(--bubble-btn-bg)_26%,transparent)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--bubble-btn-bg)] active:scale-95 disabled:pointer-events-none disabled:opacity-50"
      :aria-label="playing ? t('voice.pause') : t('voice.play')"
      :disabled="loading"
      @click="toggle"
    >
      <span
        class="grid size-6 place-items-center rounded-full bg-[var(--bubble-btn-bg)] text-[var(--bubble-btn-fg)] shadow-sm transition-transform duration-150 group-hover/play:scale-105"
      >
        <LoaderCircle v-if="loading" class="size-3.5 animate-spin" />
        <Pause v-else-if="playing" class="size-3.5" />
        <Play v-else class="size-3.5 translate-x-px" />
      </span>
    </button>
    <div class="min-w-0 flex-1">
      <div class="relative h-4 min-w-16">
        <div class="absolute inset-0 flex items-center gap-[2px]" aria-hidden="true">
          <span
            v-for="(bar, index) in WAVEFORM_BARS"
            :key="`track-${index}`"
            class="min-w-0 flex-1 rounded-full bg-[var(--bubble-track)]"
            :style="{ height: `${bar}px` }"
          />
        </div>
        <div
          class="absolute inset-0 flex items-center gap-[2px]"
          aria-hidden="true"
          :style="{ clipPath: `inset(0 ${100 - progress}% 0 0)` }"
        >
          <span
            v-for="(bar, index) in WAVEFORM_BARS"
            :key="`fill-${index}`"
            class="min-w-0 flex-1 rounded-full bg-[var(--bubble-fill)]"
            :style="{ height: `${bar}px` }"
          />
        </div>
        <input
          type="range"
          class="absolute inset-0 size-full cursor-pointer opacity-0"
          min="0"
          :max="duration"
          step="0.01"
          :value="current"
          :aria-label="t('voice.seek')"
          :aria-valuetext="`${format(current)} / ${format(duration)}`"
          @input="seek"
        />
      </div>
      <div
        class="mt-1 flex items-center justify-between text-[10px] leading-none font-medium tabular-nums text-[color:var(--bubble-muted)]"
      >
        <span>{{ format(current) }}</span>
        <span>{{ format(duration) }}</span>
      </div>
      <div
        v-if="failed"
        class="mt-1.5 flex items-center gap-2 text-[11px] leading-tight text-[color:var(--bubble-danger)]"
      >
        <span>{{ t('voice.failed.play') }}</span>
        <button
          type="button"
          class="inline-flex shrink-0 items-center gap-1 rounded-full border border-current px-1.5 py-0.5 text-[10px] font-medium transition hover:opacity-80 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--bubble-danger)]"
          @click="retry"
        >
          <RotateCcw class="size-3" />{{ t('retry') }}
        </button>
      </div>
    </div>
    <audio
      ref="audio"
      :src="url"
      preload="metadata"
      class="hidden"
      @timeupdate="onTimeUpdate"
      @loadedmetadata="onMetadata"
      @ended="onEnded"
      @error="onError"
    />
  </div>
</template>
