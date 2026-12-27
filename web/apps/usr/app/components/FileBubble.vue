<script setup lang="ts">
import { FileDown } from '@lucide/vue'
import { api } from '@sdk/client/usr'
import type { Attachment } from '@sdk/client/usr'
import { formatBytes } from '~/lib/upload'
import { useCachedAttachment } from '~/composables/useCachedAttachment'

const props = defineProps<{ attachment?: Attachment | null }>()

const { t } = useI18n()
const app = useAppStore()
const opener = useOpener()
const cached = useCachedAttachment(() => props.attachment ?? null)

const name = computed(() => props.attachment?.name || t('chat.file.send'))
const href = computed(() => (props.attachment?.url ? app.apiUrl(props.attachment.url) : ''))
const opening = ref(false)

async function openFile() {
  const attachment = props.attachment
  if (!attachment) return
  if (!attachment.id) {
    if (href.value) await opener.openExternal(href.value)
    return
  }
  if (opening.value) return
  opening.value = true
  try {
    if (await cached.open()) return
    const out = await api.attachment.refreshAttachmentURL(attachment.id)
    const url = app.apiUrl(out.url)
    if (url) await opener.openExternal(url)
  } catch {
    // The SDK reports the failure; keep the click non-fatal.
  } finally {
    opening.value = false
  }
}
</script>

<template>
  <button
    v-if="props.attachment"
    type="button"
    :disabled="opening"
    :aria-label="$t('chat.file.download')"
    class="flex max-w-72 items-center gap-3 rounded-xl border bg-card px-3 py-2.5 text-left transition-[background-color,transform] duration-150 hover:bg-muted/60 active:scale-[0.99]"
    @click="openFile"
  >
    <span class="grid size-10 shrink-0 place-items-center rounded-lg bg-primary/10 text-primary">
      <FileDown class="size-5" />
    </span>
    <span class="min-w-0 flex-1">
      <span class="block truncate text-sm font-medium text-foreground">{{ name }}</span>
      <span class="block text-[11px] text-muted-foreground">{{ formatBytes(props.attachment.size) }}</span>
    </span>
  </button>
</template>
