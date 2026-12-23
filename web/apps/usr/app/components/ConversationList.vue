<script setup lang="ts">
import { BellOff, Pin, Plus, Search } from '@lucide/vue'
import { computed, onMounted, ref } from 'vue'
import type { Conversation } from '@sdk/client/usr'

const props = withDefaults(defineProps<{ activeId?: number | null }>(), { activeId: null })

const route = useRoute()
const chat = useChatStore()
const app = useAppStore()
const { t, locale } = useI18n()
const filter = ref('')
const newGroupOpen = ref(false)

const active = computed(() => {
  if (props.activeId) return props.activeId
  const params = route.params as { id?: string | string[] }
  const raw = Array.isArray(params.id) ? params.id[0] : params.id
  const value = Number(raw)
  return Number.isFinite(value) && value > 0 ? value : null
})

const filtered = computed(() => {
  const keyword = filter.value.trim().toLowerCase()
  if (!keyword) return chat.conversations
  return chat.conversations.filter((c) => c.title.toLowerCase().includes(keyword))
})

function preview(conv: Conversation): string {
  const last = conv.lastMessage
  if (!last) return ''
  if (last.recalledAt) return t('chat.recalled.preview')
  switch (last.kind) {
    case 'voice':
      return `[${t('chat.voice.preview')}]`
    case 'image':
      return `[${t('chat.image.preview')}]`
    case 'video':
      return `[${t('chat.video.preview')}]`
    case 'album':
      return `[${t('chat.album.preview')}]`
    case 'file':
      return `[${t('chat.file.preview')}]`
    case 'sticker':
      return `[${t('chat.sticker.preview')}]`
    default:
      return last.text || ''
  }
}

function formatTime(iso?: string | null): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  const now = new Date()
  if (date.toDateString() === now.toDateString()) {
    return date.toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit' })
  }
  const days = (now.getTime() - date.getTime()) / 86_400_000
  if (days < 7) return date.toLocaleDateString(locale.value, { weekday: 'short' })
  return date.toLocaleDateString(locale.value, { year: '2-digit', month: 'numeric', day: 'numeric' })
}

function initial(title: string): string {
  return (title || '?').slice(0, 1).toUpperCase()
}

function onScroll(event: Event) {
  const el = event.target as HTMLElement
  if (chat.conversationsLoading || !chat.conversationsHasMore) return
  if (el.scrollTop + el.clientHeight >= el.scrollHeight - 80) {
    void chat.$loadConversations()
  }
}

onMounted(() => {
  void chat.$loadConversations(chat.conversations.length === 0).catch(() => undefined)
})
</script>

<template>
  <div class="flex h-full min-h-0 flex-col">
    <div class="flex shrink-0 flex-col gap-2 border-b px-4 pt-4 pb-3">
      <div class="flex items-center justify-between gap-2">
        <h1 class="font-heading text-2xl font-semibold tracking-tight">{{ $t('urls.chats') }}</h1>
        <UiButton
          variant="ghost"
          size="icon"
          class="size-10 transition-transform duration-150 active:scale-90"
          :aria-label="$t('group.create')"
          @click="newGroupOpen = true"
        >
          <Plus class="size-5" />
        </UiButton>
      </div>
      <div class="relative">
        <Search class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
        <UiInput
          v-model="filter"
          :placeholder="$t('chats.search')"
          class="h-10 bg-card pl-9 transition-shadow duration-150 focus-visible:shadow-[0_0_0_3px_color-mix(in_oklch,var(--primary)_12%,transparent)]"
        />
      </div>
    </div>

    <div class="min-h-0 flex-1 overflow-y-auto" @scroll="onScroll">
      <div v-if="chat.conversationsLoading && !chat.conversations.length" class="flex justify-center py-10">
        <UiSpinner class="size-6 text-primary" />
      </div>
      <div v-else-if="!filtered.length" class="flex flex-col items-center justify-center gap-3 px-6 py-12 text-center">
        <div class="grid size-12 place-items-center rounded-2xl bg-primary/10 font-heading text-xl text-primary">
          {{ ($t('app.name') || '织音').slice(0, 1).toUpperCase() }}
        </div>
        <div class="space-y-1">
          <p class="font-heading text-lg font-semibold">{{ $t('chats.empty.title') }}</p>
          <p class="text-sm text-muted-foreground">{{ $t('chats.empty.desc') }}</p>
        </div>
        <div class="flex flex-wrap justify-center gap-2">
          <UiButton variant="outline" @click="navigateTo({ name: 'contacts' })">
            {{ $t('chats.empty.action') }}
          </UiButton>
          <UiButton variant="ghost" @click="newGroupOpen = true">{{ $t('group.create') }}</UiButton>
        </div>
      </div>
      <ul v-else class="divide-y">
        <li
          v-for="(conv, index) in filtered"
          :key="conv.id"
          class="anim-list-in"
          :style="{ '--i': Math.min(index, 10) }"
        >
          <NuxtLink
            :to="{ name: 'chat', params: { id: conv.id } }"
            class="flex items-center gap-3 px-4 py-3 transition-[background-color,transform] duration-150 active:scale-[0.99]"
            :class="active === conv.id ? 'bg-primary/[0.07]' : 'hover:bg-muted/60'"
          >
            <UiAvatar class="size-11 shrink-0 border">
              <UiAvatarImage v-if="conv.avatar" :src="app.mediaUrl(conv.avatar)" alt="" />
              <UiAvatarFallback
                class="font-heading text-base"
                :class="conv.type === 'group' ? 'bg-secondary text-secondary-foreground' : ''"
              >
                {{ initial(conv.title) }}
              </UiAvatarFallback>
            </UiAvatar>
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-2">
                <Pin v-if="conv.pinned" class="size-3 shrink-0 text-muted-foreground" />
                <p class="min-w-0 flex-1 truncate text-sm font-semibold">{{ conv.title }}</p>
                <span class="shrink-0 text-[11px] text-muted-foreground">{{ formatTime(conv.lastMessageAt) }}</span>
              </div>
              <div class="mt-0.5 flex items-center gap-2">
                <p class="min-w-0 flex-1 truncate text-xs text-muted-foreground">{{ preview(conv) }}</p>
                <BellOff v-if="conv.muted" class="size-3.5 shrink-0 text-muted-foreground" />
                <UiBadge
                  v-else-if="conv.unreadCount > 0"
                  class="h-5 min-w-5 justify-center rounded-full bg-primary px-1.5 text-[10px] text-primary-foreground"
                >
                  {{ conv.unreadCount > 99 ? '99+' : conv.unreadCount }}
                </UiBadge>
              </div>
            </div>
          </NuxtLink>
        </li>
        <li v-if="chat.conversationsHasMore" class="flex justify-center py-3">
          <UiButton variant="ghost" size="sm" :disabled="chat.conversationsLoading" @click="chat.$loadConversations()">
            {{ $t('load.more') }}
          </UiButton>
        </li>
      </ul>
    </div>

    <NewGroupDialog v-model:open="newGroupOpen" />
  </div>
</template>
