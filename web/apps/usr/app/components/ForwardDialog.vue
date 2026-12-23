<script setup lang="ts">
import { Search } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { toast } from 'vue-sonner'

const open = defineModel<boolean>('open', { default: false })
const props = withDefaults(defineProps<{ messageIds?: number[] }>(), { messageIds: () => [] })
const emit = defineEmits<{ forwarded: [] }>()

const { t } = useI18n()
const chat = useChatStore()
const app = useAppStore()
const filter = ref('')
const forwarding = ref(false)

const filtered = computed(() => {
  const keyword = filter.value.trim().toLowerCase()
  if (!keyword) return chat.conversations
  return chat.conversations.filter((c) => c.title.toLowerCase().includes(keyword))
})

watch(open, (value) => {
  if (!value) return
  filter.value = ''
  forwarding.value = false
  void chat.$loadConversations(true).catch(() => undefined)
})

async function forwardTo(conversationId: number) {
  if (forwarding.value || !props.messageIds.length) return
  forwarding.value = true
  try {
    await chat.$forward(conversationId, props.messageIds)
    toast.success(t('chat.forward.success'))
    open.value = false
    emit('forwarded')
  } catch {
    toast.error(t('chat.forward.failed'))
  } finally {
    forwarding.value = false
  }
}
</script>

<template>
  <UiDialog v-model:open="open">
    <UiDialogContent class="flex max-h-[80dvh] flex-col sm:max-w-md">
      <UiDialogHeader>
        <UiDialogTitle class="font-heading text-xl">{{ $t('chat.forward.title') }}</UiDialogTitle>
        <UiDialogDescription>{{ $t('chat.forward.desc', { n: props.messageIds.length }) }}</UiDialogDescription>
      </UiDialogHeader>
      <div class="relative">
        <Search class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
        <UiInput v-model="filter" :placeholder="$t('chat.forward.search')" class="h-10 pl-9" />
      </div>
      <div class="min-h-0 flex-1 overflow-y-auto rounded-lg border">
        <div v-if="chat.conversationsLoading && !chat.conversations.length" class="flex justify-center py-8">
          <UiSpinner class="size-5 text-primary" />
        </div>
        <p v-else-if="!filtered.length" class="px-4 py-8 text-center text-sm text-muted-foreground">
          {{ $t('chat.forward.empty') }}
        </p>
        <ul v-else class="divide-y">
          <li v-for="conv in filtered" :key="conv.id">
            <button
              type="button"
              class="flex w-full items-center gap-3 px-3 py-2.5 text-left transition-colors hover:bg-muted/60 disabled:opacity-50"
              :disabled="forwarding"
              @click="forwardTo(conv.id)"
            >
              <UiAvatar class="size-9 shrink-0 border">
                <UiAvatarImage v-if="conv.avatar" :src="app.mediaUrl(conv.avatar)" alt="" />
                <UiAvatarFallback>{{ (conv.title || '?').slice(0, 1).toUpperCase() }}</UiAvatarFallback>
              </UiAvatar>
              <span class="min-w-0 flex-1 truncate text-sm font-medium">{{ conv.title }}</span>
            </button>
          </li>
        </ul>
      </div>
      <UiDialogFooter>
        <UiButton variant="outline" @click="open = false">{{ $t('cancel') }}</UiButton>
      </UiDialogFooter>
    </UiDialogContent>
  </UiDialog>
</template>
