<script setup lang="ts">
import { Check, CheckCheck } from '@lucide/vue'
import type { ConversationDetail, Message } from '@sdk/client/usr'
import { receiptSummary } from '~/lib/readReceipt'

const props = withDefaults(defineProps<{ detail: ConversationDetail; msg: Message; insideBubble?: boolean }>(), {
  insideBubble: false,
})
const emit = defineEmits<{ open: [] }>()

const { t } = useI18n()
const summary = computed(() => receiptSummary(props.detail, props.msg))
const hasReaders = computed(() => summary.value.readers.length > 0)
const label = computed(() => {
  if (props.detail.type === 'private') return hasReaders.value ? t('chat.read.read') : t('chat.read.unread')
  return `${summary.value.readers.length}/${summary.value.recipients.length}`
})
</script>

<template>
  <button
    v-if="summary.recipients.length > 0"
    type="button"
    :title="$t('chat.read.title')"
    class="inline-flex shrink-0 items-center gap-1 text-[10px] leading-none transition-colors"
    :class="
      insideBubble
        ? 'text-[color:var(--bubble-muted)] hover:text-[color:var(--bubble-fg)]'
        : 'text-muted-foreground hover:text-foreground'
    "
    @click="emit('open')"
  >
    <CheckCheck v-if="hasReaders" class="size-3" /><Check v-else class="size-3" />
    <span>{{ label }}</span>
  </button>
</template>
