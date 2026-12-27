<script setup lang="ts">
import { Check } from '@lucide/vue'

const conf = useConfStore()

const options: { label: string; value: 'right' | 'left' }[] = [
  { label: 'chat.align.right', value: 'right' },
  { label: 'chat.align.left', value: 'left' },
]
</script>

<template>
  <div class="grid grid-cols-2 gap-2" role="radiogroup" :aria-label="$t('settings.chat.align')">
    <button
      v-for="opt in options"
      :key="opt.value"
      type="button"
      role="radio"
      :aria-checked="conf.chatSelfAlign === opt.value"
      class="flex items-center justify-between gap-2 rounded-lg border bg-card px-3 py-2 text-sm font-medium transition-colors hover:border-primary/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      :class="conf.chatSelfAlign === opt.value ? 'border-primary ring-1 ring-primary' : 'border-border'"
      @click="conf.chatSelfAlign = opt.value"
    >
      <span>{{ $t(opt.label) }}</span>
      <Check v-if="conf.chatSelfAlign === opt.value" class="size-4 text-primary" />
    </button>
  </div>
</template>
