<script setup lang="ts">
import { ChevronRight, Search } from '@lucide/vue'
import { ref } from 'vue'
import { toast } from 'vue-sonner'
import type { ConversationDetail } from '@sdk/client/usr'

const props = defineProps<{ detail: ConversationDetail }>()
const emit = defineEmits<{ search: [] }>()

const { t } = useI18n()
const chat = useChatStore()
const busy = ref(false)

async function toggle(field: 'pinned' | 'muted', value: boolean) {
  if (busy.value) return
  const id = props.detail.id
  const before = { pinned: !!props.detail.pinned, muted: !!props.detail.muted }
  const next = {
    pinned: field === 'pinned' ? value : before.pinned,
    muted: field === 'muted' ? value : before.muted,
  }
  busy.value = true
  chat.$applyPreference({ conversationId: id, ...next })
  try {
    await chat.$setPreference(id, next)
  } catch {
    chat.$applyPreference({ conversationId: id, ...before })
    toast.error(t('chat.preference.failed'))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="space-y-2">
    <h3 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
      {{ $t('chat.settings.desc') }}
    </h3>
    <p class="text-xs text-muted-foreground">{{ $t('chat.preference.desc') }}</p>
    <label class="flex items-center justify-between gap-3 rounded-lg border px-3 py-2.5">
      <span class="text-sm">{{ $t('chat.preference.pin') }}</span>
      <UiSwitch :model-value="!!props.detail.pinned" @update:model-value="(value) => toggle('pinned', value)" />
    </label>
    <label class="flex items-center justify-between gap-3 rounded-lg border px-3 py-2.5">
      <span class="text-sm">{{ $t('chat.preference.mute') }}</span>
      <UiSwitch :model-value="!!props.detail.muted" @update:model-value="(value) => toggle('muted', value)" />
    </label>
    <button
      type="button"
      class="flex w-full items-center gap-2 rounded-lg border px-3 py-2.5 text-left text-sm transition-colors hover:bg-muted/60"
      @click="emit('search')"
    >
      <Search class="size-4 text-muted-foreground" />
      <span class="flex-1">{{ $t('chat.search.history') }}</span>
      <ChevronRight class="size-4 text-muted-foreground" />
    </button>
  </section>
</template>
