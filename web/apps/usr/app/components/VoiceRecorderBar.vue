<script setup lang="ts">
import { Mic, Square, X } from '@lucide/vue'
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { MAX_DURATION_MS, useVoiceRecorder } from '~/composables/useVoiceRecorder'
import type { RecordedVoice } from '~/composables/useVoiceRecorder'

const props = withDefaults(defineProps<{ disabled?: boolean }>(), { disabled: false })
const emit = defineEmits<{ recorded: [value: RecordedVoice] }>()

const { t } = useI18n()
const recorder = useVoiceRecorder()
const elapsed = ref(0)
const stopping = ref(false)
let timer: ReturnType<typeof setInterval> | null = null

function stopTimer() {
  if (timer) clearInterval(timer)
  timer = null
}

function formatElapsed(ms: number): string {
  const total = Math.floor(ms / 1000)
  const minutes = String(Math.floor(total / 60)).padStart(2, '0')
  const seconds = String(total % 60).padStart(2, '0')
  return `${minutes}:${seconds}`
}

async function begin() {
  if (props.disabled || recorder.recording.value || recorder.starting.value) return
  try {
    await recorder.start()
    elapsed.value = 0
    stopTimer()
    timerStart = Date.now()
    timer = setInterval(() => {
      elapsed.value = Date.now() - timerStart
    }, 200)
  } catch {
    toast.error(t('voice.failed'))
  }
}

let timerStart = 0

async function finish() {
  if (stopping.value) return
  stopping.value = true
  stopTimer()
  try {
    const result = await recorder.stop()
    elapsed.value = 0
    emit('recorded', result)
  } catch (err) {
    const message =
      err instanceof Error && err.message === 'recording too short'
        ? t('voice.too.short')
        : err instanceof Error && err.message === 'recording too long'
          ? t('voice.too.long')
          : t('voice.failed')
    toast.error(message)
  } finally {
    stopping.value = false
  }
}

async function discard() {
  stopTimer()
  elapsed.value = 0
  await recorder.cancel()
}

function onVisibility() {
  if (document.visibilityState === 'hidden' && recorder.recording.value) void discard()
}

watch(
  () => recorder.recording.value,
  (active) => {
    if (!active) stopTimer()
  },
)

watch(elapsed, (value) => {
  if (recorder.recording.value && value >= MAX_DURATION_MS) void finish()
})

onMounted(() => {
  document.addEventListener('visibilitychange', onVisibility)
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', onVisibility)
  void discard()
})
</script>

<template>
  <div class="flex min-w-0 items-center gap-1.5">
    <button
      v-if="!recorder.recording.value"
      type="button"
      :disabled="props.disabled || recorder.starting.value"
      :title="t('voice.limit.hint')"
      :aria-label="t('voice.record')"
      class="grid size-10 shrink-0 place-items-center rounded-lg border text-muted-foreground transition-[background-color,color,transform] duration-150 hover:bg-muted hover:text-foreground active:scale-90 disabled:opacity-40 disabled:active:scale-100"
      @click="begin"
    >
      <Mic class="size-4" />
    </button>
    <Transition name="fade" mode="out-in">
      <div
        v-if="recorder.recording.value"
        key="recording"
        class="flex min-w-0 items-center gap-1 rounded-xl border bg-muted/60 px-2 py-1"
      >
        <span class="size-2 shrink-0 animate-pulse rounded-full bg-destructive" />
        <span class="min-w-12 text-center text-xs tabular-nums">{{ formatElapsed(elapsed) }}</span>
        <button
          type="button"
          class="grid size-9 place-items-center rounded-full text-primary transition-transform duration-150 hover:bg-background active:scale-90 disabled:opacity-40"
          :aria-label="t('voice.stop')"
          :disabled="stopping"
          @click="finish"
        >
          <Square class="size-4" />
        </button>
        <button
          type="button"
          class="grid size-9 place-items-center rounded-full text-muted-foreground transition-[background-color,color,transform] duration-150 hover:bg-background active:scale-90"
          :aria-label="t('voice.cancel')"
          @click="discard"
        >
          <X class="size-4" />
        </button>
      </div>
    </Transition>
  </div>
</template>
