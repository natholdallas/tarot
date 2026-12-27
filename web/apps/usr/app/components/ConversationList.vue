<script setup lang="ts">
import { Bell, BellOff, CheckCheck, Pin, PinOff, Plus, Search, Trash2 } from '@lucide/vue'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { toast } from 'vue-sonner'
import type { Conversation } from '@sdk/client/usr'

const props = withDefaults(defineProps<{ activeId?: number | null }>(), { activeId: null })

const route = useRoute()
const chat = useChatStore()
const app = useAppStore()
const { t, locale } = useI18n()
const filter = ref('')
const newGroupOpen = ref(false)
const deleteTarget = ref<Conversation | null>(null)
const deleteOpen = ref(false)
const deleting = ref(false)
const loadFailed = ref(false)

let pressTimer: ReturnType<typeof setTimeout> | null = null
let pressEl: HTMLElement | null = null
let pressX = 0
let pressY = 0
let longPressed = false

function clearPress() {
  if (pressTimer) {
    clearTimeout(pressTimer)
    pressTimer = null
  }
}

function onPointerDown(event: PointerEvent) {
  longPressed = false
  if (event.pointerType === 'mouse') return
  pressX = event.clientX
  pressY = event.clientY
  pressEl = event.currentTarget instanceof HTMLElement ? event.currentTarget : null
  clearPress()
  pressTimer = setTimeout(() => {
    pressTimer = null
    longPressed = true
    const el = pressEl
    pressEl = null
    if (!el) return
    el.dispatchEvent(
      new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: pressX, clientY: pressY }),
    )
  }, 450)
}

function onClick(event: MouseEvent) {
  if (!longPressed) return
  longPressed = false
  event.preventDefault()
  event.stopPropagation()
}

function onPointerMove(event: PointerEvent) {
  if (!pressTimer) return
  if (Math.hypot(event.clientX - pressX, event.clientY - pressY) > 10) clearPress()
}

function togglePinned(conv: Conversation) {
  void chat
    .$setPreference(conv.id, { pinned: !conv.pinned, muted: !!conv.muted })
    .catch(() => toast.error(t('chat.preference.failed')))
}

function toggleMuted(conv: Conversation) {
  void chat
    .$setPreference(conv.id, { pinned: !!conv.pinned, muted: !conv.muted })
    .catch(() => toast.error(t('chat.preference.failed')))
}

function markRead(conv: Conversation) {
  if (!conv.lastMessage?.id) return
  void chat.$markRead(conv.id, conv.lastMessage.id)
}

function askDelete(conv: Conversation) {
  deleteTarget.value = conv
  deleteOpen.value = true
}

async function confirmDelete() {
  const target = deleteTarget.value
  if (!target || deleting.value) return
  deleting.value = true
  try {
    await chat.$hideConversation(target.id)
    deleteTarget.value = null
    deleteOpen.value = false
    toast.success(t('chat.conv.deleted'))
  } catch {
    toast.error(t('chat.conv.delete.failed'))
  } finally {
    deleting.value = false
  }
}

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
    case 'invitation':
      return t('chat.invitation.preview')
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

async function loadConversations(reset: boolean) {
  loadFailed.value = false
  try {
    await chat.$loadConversations(reset)
  } catch {
    loadFailed.value = true
  }
}

function retry() {
  void loadConversations(true)
}

function onScroll(event: Event) {
  const el = event.target as HTMLElement
  if (chat.conversationsLoading || !chat.conversationsHasMore) return
  if (el.scrollTop + el.clientHeight >= el.scrollHeight - 80) {
    void chat.$loadConversations().catch(() => {
      loadFailed.value = true
    })
  }
}

onMounted(() => {
  void loadConversations(chat.conversations.length === 0)
})

onBeforeUnmount(clearPress)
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
      <div
        v-else-if="loadFailed && !chat.conversations.length"
        class="flex flex-col items-center justify-center gap-3 px-6 py-12 text-center"
      >
        <p class="text-sm text-muted-foreground">{{ $t('chats.load.failed') }}</p>
        <UiButton variant="outline" @click="retry">{{ $t('retry') }}</UiButton>
      </div>
      <div
        v-else-if="!filtered.length && filter.trim()"
        class="flex flex-col items-center justify-center gap-3 px-6 py-12 text-center"
      >
        <p class="text-sm text-muted-foreground">{{ $t('chat.search.empty') }}</p>
      </div>
      <div v-else-if="!filtered.length" class="flex flex-col items-center justify-center gap-3 px-6 py-12 text-center">
        <div class="grid size-12 place-items-center rounded-2xl bg-primary/10 font-heading text-xl text-primary">
          {{ ($t('app.name') || 'Tarot').slice(0, 1).toUpperCase() }}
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
          <UiContextMenu>
            <UiContextMenuTrigger as-child>
              <NuxtLink
                :to="{ name: 'chat', params: { id: conv.id } }"
                class="flex items-center gap-3 px-4 py-3 transition-[background-color,transform] duration-150 active:scale-[0.99]"
                :class="active === conv.id ? 'bg-primary/[0.07]' : 'hover:bg-muted/60'"
                @pointerdown="onPointerDown"
                @pointermove="onPointerMove"
                @pointerup="clearPress"
                @pointercancel="clearPress"
                @click.capture="onClick"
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
                      v-if="conv.unreadCount > 0"
                      class="h-5 min-w-5 justify-center rounded-full bg-primary px-1.5 text-[10px] text-primary-foreground"
                    >
                      {{ conv.unreadCount > 99 ? '99+' : conv.unreadCount }}
                    </UiBadge>
                  </div>
                </div>
              </NuxtLink>
            </UiContextMenuTrigger>
            <UiContextMenuContent class="w-44">
              <UiContextMenuItem @click="togglePinned(conv)">
                <PinOff v-if="conv.pinned" class="size-4" /><Pin v-else class="size-4" />
                {{ conv.pinned ? $t('chat.conv.unpin') : $t('chat.conv.pin') }}
              </UiContextMenuItem>
              <UiContextMenuItem @click="toggleMuted(conv)">
                <Bell v-if="conv.muted" class="size-4" /><BellOff v-else class="size-4" />
                {{ conv.muted ? $t('chat.conv.unmute') : $t('chat.conv.mute') }}
              </UiContextMenuItem>
              <UiContextMenuItem v-if="conv.unreadCount > 0 && conv.lastMessage?.id" @click="markRead(conv)">
                <CheckCheck class="size-4" />{{ $t('chat.conv.read') }}
              </UiContextMenuItem>
              <UiContextMenuSeparator />
              <UiContextMenuItem variant="destructive" @click="askDelete(conv)">
                <Trash2 class="size-4" />{{ $t('chat.conv.delete') }}
              </UiContextMenuItem>
            </UiContextMenuContent>
          </UiContextMenu>
        </li>
        <li v-if="chat.conversationsHasMore" class="flex justify-center py-3">
          <UiButton variant="ghost" size="sm" :disabled="chat.conversationsLoading" @click="chat.$loadConversations()">
            {{ $t('load.more') }}
          </UiButton>
        </li>
      </ul>
      <div v-if="loadFailed && chat.conversations.length" class="flex justify-center py-3">
        <UiButton variant="ghost" size="sm" @click="retry">{{ $t('retry') }}</UiButton>
      </div>
    </div>

    <NewGroupDialog v-model:open="newGroupOpen" />
    <UiAlertDialog :open="deleteOpen" @update:open="(value: boolean) => (deleteOpen = value)">
      <UiAlertDialogContent>
        <UiAlertDialogHeader>
          <UiAlertDialogTitle>{{ $t('chat.conv.delete.title') }}</UiAlertDialogTitle>
          <UiAlertDialogDescription>{{ $t('chat.conv.delete.desc') }}</UiAlertDialogDescription>
        </UiAlertDialogHeader>
        <UiAlertDialogFooter>
          <UiAlertDialogCancel>{{ $t('cancel') }}</UiAlertDialogCancel>
          <UiAlertDialogAction :disabled="deleting" @click="confirmDelete">
            {{ $t('chat.conv.delete') }}
          </UiAlertDialogAction>
        </UiAlertDialogFooter>
      </UiAlertDialogContent>
    </UiAlertDialog>
  </div>
</template>
