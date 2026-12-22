<script setup lang="ts">
import { onBeforeUnmount, watch, ref, computed, nextTick } from 'vue'
import { LoaderCircle, Play, Pause, RotateCcw } from '@lucide/vue'
import { api } from '@sdk/client/usr'
import type { Attachment } from '@sdk/client/usr'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ attachment: Attachment }>()

const { t } = useI18n()
const app = useAppStore()
const audio = ref<HTMLAudioElement | null>(null)
const url = ref(app.apiUrl(props.attachment.url))
const playing = ref(false)
const loading = ref(false)
const failed = ref(false)
const retried = ref(false)
const current = ref(0)
const duration = ref(Math.max(0.1, (props.attachment.durationMs || 0) / 1000))

watch(
  () => props.attachment.url,
  (next) => {
    url.value = app.apiUrl(next)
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
    url.value = app.apiUrl(out.url)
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

onBeforeUnmount(() => {
  audio.value?.pause()
})
</script>

<template>
  <div class="flex min-w-52 items-center gap-2.5">
    <button
      type="button"
      class="grid size-10 shrink-0 place-items-center rounded-full bg-primary text-primary-foreground disabled:opacity-50"
      :aria-label="playing ? t('voice.pause') : t('voice.play')"
      :disabled="loading"
      @click="toggle"
    >
      <LoaderCircle v-if="loading" class="size-4 animate-spin" />
      <Pause v-else-if="playing" class="size-4" />
      <Play v-else class="size-4" />
    </button>
    <div class="min-w-0 flex-1">
      <div class="flex items-center gap-2">
        <div class="relative h-2 min-w-16 flex-1 overflow-hidden rounded-full bg-foreground/15">
          <div class="absolute inset-y-0 left-0 rounded-full bg-primary" :style="{ width: `${progress}%` }" />
          <input
            type="range"
            class="absolute inset-0 size-full cursor-pointer opacity-0"
            min="0"
            :max="duration"
            step="0.01"
            :value="current"
            :aria-label="t('voice.seek')"
            @input="seek"
          />
        </div>
        <span class="shrink-0 text-[11px] tabular-nums text-muted-foreground">{{ format(current) }}</span>
        <span class="shrink-0 text-[11px] tabular-nums text-muted-foreground">/ {{ format(duration) }}</span>
      </div>
      <div v-if="failed" class="mt-1 flex items-center gap-1 text-[11px] text-destructive">
        <span>{{ t('voice.failed.play') }}</span>
        <button type="button" class="inline-flex items-center gap-1 underline" @click="retry">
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
