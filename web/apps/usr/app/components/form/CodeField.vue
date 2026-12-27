<script setup lang="ts">
import { api } from '@sdk/client/usr'
import { computed, nextTick, onBeforeUnmount, ref } from 'vue'
import { toast } from 'vue-sonner'

const props = withDefaults(
  defineProps<{
    name?: string
    label?: string
    placeholder?: string
    target: string
    channel: 'email' | 'phone'
    mode: 'register' | 'login' | 'bind'
    standalone?: boolean
  }>(),
  { name: '', label: '', placeholder: '', standalone: false },
)

const model = defineModel<string>({ default: '' })
const inputEl = ref<{ $el?: unknown } | null>(null)
const { t } = useI18n()

// Programmatic model updates do not fire the DOM input event vee-validate
// listens to, so a dev-code autofill must dispatch one to update field state.
function applyCode(code: string) {
  model.value = code
  void nextTick(() => {
    const raw = inputEl.value as { $el?: unknown } | null
    const el = (raw && '$el' in raw ? raw.$el : raw) as HTMLInputElement | null
    if (el && typeof el.dispatchEvent === 'function') {
      el.value = code
      el.dispatchEvent(new Event('input', { bubbles: true }))
    }
  })
}

const seconds = ref(0)
let timer: ReturnType<typeof setInterval> | undefined

function stopTimer() {
  if (timer) {
    clearInterval(timer)
    timer = undefined
  }
}

function startTimer() {
  stopTimer()
  seconds.value = 60
  timer = setInterval(() => {
    seconds.value -= 1
    if (seconds.value <= 0) stopTimer()
  }, 1000)
}

onBeforeUnmount(stopTimer)

const cleanTarget = computed(() => props.target.trim())

const { loading: sending, send } = useRequest(
  () =>
    props.mode === 'register'
      ? api.auth.sendRegisterCode({ channel: props.channel, target: cleanTarget.value })
      : props.mode === 'login'
        ? api.auth.sendLoginCode({ channel: props.channel, target: cleanTarget.value })
        : api.profile.sendBindCode({ channel: props.channel, target: cleanTarget.value }),
  { immediate: false },
).onSuccess(({ data }) => {
  startTimer()
  if (data?.devCode) {
    applyCode(data.devCode)
    toast.info(t('code.dev', { code: data.devCode }))
  } else {
    toast.success(t('code.sent'))
  }
})

function request() {
  if (!cleanTarget.value) {
    toast.warning(t('code.target.required'))
    return
  }
  if (sending.value || seconds.value > 0) return
  void send()
}

const sendLabel = computed(() => (seconds.value > 0 ? t('code.resend', { s: seconds.value }) : t('code.send')))
</script>

<template>
  <div v-if="standalone" class="grid gap-2">
    <UiLabel v-if="label">{{ label }}</UiLabel>
    <div class="flex gap-2">
      <UiInput
        ref="inputEl"
        v-model="model"
        :placeholder="placeholder"
        maxlength="6"
        inputmode="numeric"
        autocomplete="one-time-code"
        class="min-w-0 flex-1"
      />
      <UiButton
        type="button"
        variant="outline"
        class="shrink-0"
        :disabled="sending || seconds > 0 || !cleanTarget"
        @click="request"
      >
        {{ sendLabel }}
      </UiButton>
    </div>
  </div>
  <UixField v-else v-slot="{ component }" :name="name" :label="label">
    <div class="flex gap-2">
      <UiInput
        ref="inputEl"
        v-bind="component"
        v-model="model"
        :placeholder="placeholder"
        maxlength="6"
        inputmode="numeric"
        autocomplete="one-time-code"
        class="min-w-0 flex-1"
      />
      <UiButton
        type="button"
        variant="outline"
        class="shrink-0"
        :disabled="sending || seconds > 0 || !cleanTarget"
        @click="request"
      >
        {{ sendLabel }}
      </UiButton>
    </div>
  </UixField>
</template>
