<script setup lang="ts">
import type { Sticker } from '@sdk/client/usr'

const props = defineProps<{ sticker?: Sticker | null }>()

const app = useAppStore()
</script>

<template>
  <img
    v-if="props.sticker?.url"
    :src="app.mediaUrl(props.sticker.url)"
    :alt="props.sticker.name"
    class="max-h-40 max-w-40 object-contain"
  />
  <span v-else class="text-xs text-muted-foreground">[{{ $t('chat.sticker.title') }}]</span>
</template>
