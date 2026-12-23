<script setup lang="ts">
import { FileDown } from '@lucide/vue'
import type { Attachment } from '@sdk/client/usr'

const props = defineProps<{ attachment?: Attachment | null }>()

const { t } = useI18n()
const app = useAppStore()

const name = computed(() => props.attachment?.name || t('chat.file.send'))
const href = computed(() => (props.attachment?.url ? app.apiUrl(props.attachment.url) : ''))

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}
</script>

<template>
  <a
    v-if="props.attachment"
    :href="href"
    :download="name"
    target="_blank"
    rel="noopener"
    :aria-label="$t('chat.file.download')"
    class="flex max-w-72 items-center gap-3 rounded-xl border bg-card px-3 py-2.5 text-left transition-[background-color,transform] duration-150 hover:bg-muted/60 active:scale-[0.99]"
  >
    <span class="grid size-10 shrink-0 place-items-center rounded-lg bg-primary/10 text-primary">
      <FileDown class="size-5" />
    </span>
    <span class="min-w-0 flex-1">
      <span class="block truncate text-sm font-medium text-foreground">{{ name }}</span>
      <span class="block text-[11px] text-muted-foreground">{{ formatBytes(props.attachment.size) }}</span>
    </span>
  </a>
</template>
