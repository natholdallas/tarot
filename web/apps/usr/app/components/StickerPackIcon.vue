<script setup lang="ts">
import { Smile } from '@lucide/vue'
import { computed } from 'vue'
import type { StickerPack } from '@sdk/client/usr'
import { stickerIcon } from '~/lib/stickerIcons'

const props = defineProps<{
  pack: Pick<StickerPack, 'name' | 'icon' | 'emoji'>
  class?: string
}>()

const icon = computed(() => stickerIcon(props.pack.icon ?? ''))
const initial = computed(() => [...(props.pack.name ?? '')][0] ?? '')
</script>

<template>
  <span v-if="props.pack.emoji" :class="props.class" class="text-base leading-none">{{ props.pack.emoji }}</span>
  <component :is="icon" v-else-if="icon" :class="props.class" />
  <span v-else-if="initial" :class="props.class" class="text-xs font-medium leading-none">{{ initial }}</span>
  <Smile v-else :class="props.class" />
</template>
