<script setup lang="ts">
import { Search } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { api } from '@sdk/client/usr'
import type { Message } from '@sdk/client/usr'

const props = defineProps<{ conversationId: number }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ jump: [messageId: number] }>()

const { t, locale } = useI18n()
const app = useAppStore()
const contact = useContactStore()

const CATEGORIES = ['all', 'media', 'sticker', 'file', 'link'] as const
type Category = (typeof CATEGORIES)[number]

const q = ref('')
const category = ref<Category>('all')
const items = ref<Message[]>([])
const total = ref(0)
const page = ref(0)
const loading = ref(false)
const failed = ref(false)
const seq = ref(0)
let debounceTimer: ReturnType<typeof setTimeout> | null = null

const hasMore = computed(() => items.value.length < total.value)

async function search(reset: boolean) {
  const current = ++seq.value
  if (reset) {
    page.value = 0
    items.value = []
    total.value = 0
    failed.value = false
  }
  loading.value = true
  const next = reset ? 1 : page.value + 1
  try {
    const data = await api.chat.searchMessages(props.conversationId, {
      q: q.value.trim(),
      category: category.value,
      page: next,
      size: 20,
    })
    if (current !== seq.value) return
    const content = data.content ?? []
    if (reset) {
      items.value = content
    } else {
      const seen = new Set(items.value.map((m) => m.id))
      items.value = [...items.value, ...content.filter((m) => !seen.has(m.id))]
    }
    total.value = data.total
    page.value = next
  } catch {
    if (current !== seq.value) return
    failed.value = true
  } finally {
    if (current === seq.value) loading.value = false
  }
}

function scheduleSearch() {
  if (debounceTimer) clearTimeout(debounceTimer)
  debounceTimer = setTimeout(() => {
    debounceTimer = null
    if (open.value) void search(true)
  }, 180)
}

watch(open, (value) => {
  if (!value) {
    if (debounceTimer) {
      clearTimeout(debounceTimer)
      debounceTimer = null
    }
    return
  }
  q.value = ''
  category.value = 'all'
  void search(true)
})

watch([q, category], () => {
  if (open.value) scheduleSearch()
})

watch(
  () => contact.profileRevision,
  () => {
    if (open.value) void search(true)
  },
)

function setCategory(next: Category) {
  category.value = next
}

function loadMore() {
  if (loading.value || !hasMore.value) return
  void search(false)
}

function onScroll(event: Event) {
  const el = event.target as HTMLElement
  if (el.scrollTop + el.clientHeight >= el.scrollHeight - 80) loadMore()
}

function jump(msg: Message) {
  emit('jump', msg.id)
  open.value = false
}

function formatTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return d.toLocaleString(locale.value, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
}

function summaryOf(msg: Message): string {
  switch (msg.kind) {
    case 'voice':
      return `[${t('chat.voice.preview')}]`
    case 'image':
      return msg.text || `[${t('chat.image.preview')}]`
    case 'video':
      return msg.text || `[${t('chat.video.preview')}]`
    case 'album':
      return msg.text || `[${t('chat.album.preview')}]`
    case 'file':
      return msg.attachments?.[0]?.name || `[${t('chat.file.preview')}]`
    case 'sticker':
      return msg.sticker?.name || `[${t('chat.sticker.title')}]`
    case 'invitation':
      return t('chat.invitation.preview')
    default:
      return msg.text
  }
}

function linkURL(msg: Message): string {
  return msg.entities?.find((e) => e.type === 'link')?.url ?? ''
}

onBeforeUnmount(() => {
  if (debounceTimer) clearTimeout(debounceTimer)
})
</script>

<template>
  <UiSheet v-model:open="open">
    <UiSheetContent
      side="right"
      class="flex h-[100dvh] max-h-[100dvh] w-full flex-col gap-0 p-0 sm:max-w-md"
      style="padding-bottom: env(safe-area-inset-bottom)"
    >
      <UiSheetHeader class="shrink-0 border-b px-4 py-4">
        <UiSheetTitle class="font-heading text-xl">{{ $t('chat.search.history') }}</UiSheetTitle>
      </UiSheetHeader>

      <div class="shrink-0 space-y-2 border-b px-4 py-3">
        <div class="relative">
          <Search class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
          <UiInput v-model="q" :placeholder="$t('chat.search.placeholder')" maxlength="100" class="h-10 pl-9" />
        </div>
        <div class="no-scrollbar flex items-center gap-1 overflow-x-auto">
          <button
            v-for="item in CATEGORIES"
            :key="item"
            type="button"
            class="shrink-0 rounded-full px-3 py-1 text-xs font-medium transition-colors"
            :class="
              category === item
                ? 'bg-primary text-primary-foreground'
                : 'bg-muted text-muted-foreground hover:text-foreground'
            "
            @click="setCategory(item)"
          >
            {{ $t(`chat.search.tabs.${item}`) }}
          </button>
        </div>
      </div>

      <div class="min-h-0 flex-1 overflow-y-auto" @scroll="onScroll">
        <div v-if="loading && !items.length" class="flex justify-center py-10">
          <UiSpinner class="size-5 text-primary" />
        </div>
        <div v-else-if="failed && !items.length" class="flex flex-col items-center gap-3 px-6 py-10 text-center">
          <p class="text-sm text-muted-foreground">{{ $t('chat.search.failed') }}</p>
          <UiButton variant="outline" size="sm" @click="search(true)">{{ $t('retry') }}</UiButton>
        </div>
        <p v-else-if="!items.length" class="px-6 py-10 text-center text-sm text-muted-foreground">
          {{ $t('chat.search.empty') }}
        </p>
        <ul v-else class="divide-y">
          <li v-for="msg in items" :key="msg.id">
            <button
              type="button"
              class="flex w-full items-start gap-3 px-4 py-3 text-left transition-colors hover:bg-muted/60"
              @click="jump(msg)"
            >
              <UiAvatar class="size-9 shrink-0 border">
                <UiAvatarImage v-if="msg.sender?.avatar" :src="app.mediaUrl(msg.sender.avatar)" alt="" />
                <UiAvatarFallback>{{ (msg.sender?.nickname || '?').slice(0, 1).toUpperCase() }}</UiAvatarFallback>
              </UiAvatar>
              <span class="min-w-0 flex-1">
                <span class="flex items-center gap-2">
                  <span class="min-w-0 flex-1 truncate text-sm font-medium">
                    {{ msg.sender?.nickname || $t('chat.someone') }}
                  </span>
                  <span class="shrink-0 text-[11px] text-muted-foreground">{{ formatTime(msg.createdAt) }}</span>
                </span>
                <span class="mt-0.5 flex items-center gap-2">
                  <img
                    v-if="msg.kind === 'sticker' && msg.sticker?.url"
                    :src="app.mediaUrl(msg.sticker.url)"
                    :alt="msg.sticker.name"
                    class="size-8 shrink-0 object-contain"
                  />
                  <span class="min-w-0 flex-1 truncate text-xs text-muted-foreground">{{ summaryOf(msg) }}</span>
                </span>
                <span v-if="linkURL(msg)" class="mt-0.5 block truncate text-[11px] text-primary/80">
                  {{ linkURL(msg) }}
                </span>
              </span>
            </button>
          </li>
          <li v-if="hasMore" class="flex justify-center py-3">
            <UiButton variant="ghost" size="sm" :disabled="loading" @click="loadMore">
              {{ $t('chat.search.load.more') }}
            </UiButton>
          </li>
        </ul>
      </div>
    </UiSheetContent>
  </UiSheet>
</template>
