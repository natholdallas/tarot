<script setup lang="ts">
import { MoreHorizontal, Search, UserPlus, UserRound, UserX, Users } from '@lucide/vue'
import { useDebounceFn } from '@vueuse/core'
import { computed, onMounted, ref } from 'vue'
import { toast } from 'vue-sonner'
import type { PublicUser } from '@sdk/client/usr'

definePageMeta({
  name: 'contacts',
})

const { t } = useI18n()
const app = useAppStore()
const contact = useContactStore()
const chat = useChatStore()

const keyword = ref('')
const joinOpen = ref(false)
const newGroupOpen = ref(false)
const removeTarget = ref<PublicUser | null>(null)
const removeOpen = ref(false)
const removing = ref(false)

const addOpen = ref(false)
const addTarget = ref<PublicUser | null>(null)
const addMessage = ref('')
const sendingRequest = ref(false)

const addDialogOpen = computed({
  get: () => addOpen.value,
  set: (value: boolean) => {
    addOpen.value = value
    if (!value) {
      addTarget.value = null
      addMessage.value = ''
    }
  },
})

const debouncedSearch = useDebounceFn(() => {
  void contact.$search(keyword.value).catch(() => toast.error(t('contacts.search.failed')))
}, 300)

function onKeyword() {
  void debouncedSearch()
}

function relationOf(id: number): string {
  return contact.relationOf(id)
}

function findOutgoing(userId: number) {
  return contact.outgoing.find((r) => r.user.id === userId)
}
function findIncoming(userId: number) {
  return contact.incoming.find((r) => r.user.id === userId)
}

function askAdd(user: PublicUser) {
  addTarget.value = user
  addMessage.value = ''
  addOpen.value = true
}

async function submitAdd() {
  const target = addTarget.value
  if (!target || sendingRequest.value) return
  sendingRequest.value = true
  try {
    await contact.$sendRequest(target, addMessage.value.trim())
    toast.success(t('contacts.request.sent'))
    addOpen.value = false
    await contact.$search().catch(() => undefined)
  } catch {
    toast.error(t('contacts.request.failed'))
  } finally {
    sendingRequest.value = false
  }
}

async function acceptRequest(id: number) {
  try {
    await contact.$acceptRequest(id)
    toast.success(t('contacts.request.accepted'))
  } catch {
    toast.error(t('contacts.request.action.failed'))
  }
}

async function rejectRequest(id: number) {
  try {
    await contact.$rejectRequest(id)
  } catch {
    toast.error(t('contacts.request.action.failed'))
  }
}

async function cancelRequest(id: number) {
  try {
    await contact.$cancelRequest(id)
  } catch {
    toast.error(t('contacts.request.action.failed'))
  }
}

async function openChat(userId: number) {
  try {
    const detail = await chat.$createPrivate(userId)
    await navigateTo({ name: 'chat', params: { id: detail.id } })
  } catch {
    toast.error(t('contacts.message.failed'))
  }
}

function initial(name?: string): string {
  return (name || '?').slice(0, 1).toUpperCase()
}

function askRemove(friend: PublicUser) {
  removeTarget.value = friend
  removeOpen.value = true
}

async function removeFriend() {
  const target = removeTarget.value
  if (!target || removing.value) return
  removing.value = true
  try {
    await contact.$removeFriend(target.id)
    removeTarget.value = null
    removeOpen.value = false
    toast.success(t('contacts.removed'))
  } catch {
    toast.error(t('contacts.remove.failed'))
  } finally {
    removing.value = false
  }
}

onMounted(() => {
  void contact.$refresh().catch(() => undefined)
})
</script>

<template>
  <div class="h-full overflow-y-auto">
    <div class="mx-auto flex w-full max-w-2xl flex-col gap-5 px-4 py-5">
      <div class="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 class="font-heading text-2xl font-semibold tracking-tight">{{ $t('urls.contacts') }}</h1>
          <p class="mt-0.5 text-sm text-muted-foreground">{{ $t('contacts.desc') }}</p>
        </div>
        <div class="flex items-center gap-2">
          <UiButton variant="outline" size="sm" @click="joinOpen = true">
            {{ $t('group.join') }}
          </UiButton>
          <UiButton size="sm" @click="newGroupOpen = true"> <Users class="size-4" />{{ $t('group.create') }} </UiButton>
        </div>
      </div>

      <section class="space-y-2">
        <div class="flex items-center gap-2 px-1">
          <h2 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
            {{ $t('contacts.new.friends') }}
          </h2>
          <UiBadge
            v-if="contact.incomingTotal > 0"
            class="h-5 min-w-5 justify-center rounded-full bg-primary px-1.5 text-[10px] text-primary-foreground"
          >
            {{ contact.incomingTotal > 99 ? '99+' : contact.incomingTotal }}
          </UiBadge>
        </div>
        <div class="divide-y overflow-hidden rounded-xl border bg-card">
          <div
            v-if="!contact.incoming.length && !contact.outgoing.length"
            class="px-4 py-4 text-center text-xs text-muted-foreground"
          >
            {{ $t('contacts.requests.empty') }}
          </div>
          <div
            v-for="(req, index) in contact.incoming"
            :key="`in-${req.id}`"
            class="anim-list-in flex items-center gap-3 px-4 py-3"
            :style="{ '--i': Math.min(index, 8) }"
          >
            <UiAvatar class="size-10 shrink-0 border">
              <UiAvatarImage v-if="req.user.avatar" :src="app.mediaUrl(req.user.avatar)" alt="" />
              <UiAvatarFallback class="font-heading">{{ initial(req.user.nickname) }}</UiAvatarFallback>
            </UiAvatar>
            <div class="min-w-0 flex-1">
              <NuxtLink
                :to="{ name: 'user', params: { id: req.user.id } }"
                class="truncate text-sm font-medium hover:underline"
              >
                {{ req.user.nickname }}
              </NuxtLink>
              <p class="truncate text-xs text-muted-foreground">
                {{ req.message || $t('contacts.requests.no.message') }}
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-1.5">
              <UiButton size="sm" @click="acceptRequest(req.id)">{{ $t('contacts.accept') }}</UiButton>
              <UiButton variant="outline" size="sm" @click="rejectRequest(req.id)">
                {{ $t('contacts.reject') }}
              </UiButton>
            </div>
          </div>
          <div
            v-for="(req, index) in contact.outgoing"
            :key="`out-${req.id}`"
            class="anim-list-in flex items-center gap-3 px-4 py-3"
            :style="{ '--i': Math.min(index, 8) }"
          >
            <UiAvatar class="size-10 shrink-0 border">
              <UiAvatarImage v-if="req.user.avatar" :src="app.mediaUrl(req.user.avatar)" alt="" />
              <UiAvatarFallback class="font-heading">{{ initial(req.user.nickname) }}</UiAvatarFallback>
            </UiAvatar>
            <div class="min-w-0 flex-1">
              <p class="truncate text-sm font-medium">{{ req.user.nickname }}</p>
              <p class="truncate text-xs text-muted-foreground">{{ $t('contacts.request.outgoing') }}</p>
            </div>
            <UiButton variant="outline" size="sm" class="shrink-0" @click="cancelRequest(req.id)">
              {{ $t('contacts.cancel') }}
            </UiButton>
          </div>
        </div>
      </section>

      <section class="space-y-2">
        <h2 class="px-1 text-xs font-medium uppercase tracking-wider text-muted-foreground">
          {{ $t('contacts.find') }}
        </h2>
        <div class="relative">
          <Search class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
          <UiInput
            v-model="keyword"
            :placeholder="$t('contacts.search.placeholder')"
            class="bg-card pl-9"
            @update:model-value="onKeyword"
          />
        </div>
        <div v-if="contact.searching" class="flex justify-center py-4">
          <UiSpinner class="size-5 text-primary" />
        </div>
        <div
          v-else-if="contact.searchKeyword.trim() && !contact.searchResults.length"
          class="rounded-xl border bg-card px-4 py-4 text-center text-xs text-muted-foreground"
        >
          {{ $t('contacts.search.empty') }}
        </div>
        <div v-else-if="contact.searchResults.length" class="divide-y overflow-hidden rounded-xl border bg-card">
          <div
            v-for="(item, index) in contact.searchResults"
            :key="item.id"
            class="anim-list-in flex items-center gap-3 px-4 py-3"
            :style="{ '--i': Math.min(index, 8) }"
          >
            <UiAvatar class="size-10 shrink-0 border">
              <UiAvatarImage v-if="item.avatar" :src="app.mediaUrl(item.avatar)" alt="" />
              <UiAvatarFallback class="font-heading">{{ initial(item.nickname) }}</UiAvatarFallback>
            </UiAvatar>
            <div class="min-w-0 flex-1">
              <NuxtLink
                :to="{ name: 'user', params: { id: item.id } }"
                class="truncate text-sm font-medium hover:underline"
              >
                {{ item.nickname }}
              </NuxtLink>
              <p class="truncate font-mono text-xs text-muted-foreground">
                {{ $t('user.tarotNo') }}: {{ item.tarotNo }}
              </p>
            </div>
            <div class="shrink-0">
              <UiButton v-if="relationOf(item.id) === 'none'" size="sm" @click="askAdd(item)">
                <UserPlus class="size-4" />{{ $t('contacts.add') }}
              </UiButton>
              <UiButton
                v-else-if="relationOf(item.id) === 'outgoing'"
                variant="outline"
                size="sm"
                @click="findOutgoing(item.id) && cancelRequest(findOutgoing(item.id)!.id)"
              >
                {{ $t('contacts.cancel') }}
              </UiButton>
              <UiButton
                v-else-if="relationOf(item.id) === 'incoming'"
                size="sm"
                @click="findIncoming(item.id) && acceptRequest(findIncoming(item.id)!.id)"
              >
                {{ $t('contacts.accept') }}
              </UiButton>
              <UiButton v-else variant="outline" size="sm" @click="openChat(item.id)">
                {{ $t('contacts.message') }}
              </UiButton>
            </div>
          </div>
        </div>
      </section>

      <section class="space-y-2">
        <div class="flex items-center justify-between px-1">
          <h2 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
            {{ $t('contacts.friends') }}
          </h2>
          <span class="text-xs text-muted-foreground">{{ $t('total') }}: {{ contact.friendsTotal }}</span>
        </div>
        <div v-if="contact.friendsLoading && !contact.friends.length" class="flex justify-center py-8">
          <UiSpinner class="size-5 text-primary" />
        </div>
        <div
          v-else-if="!contact.friends.length"
          class="rounded-xl border bg-card px-4 py-8 text-center text-xs text-muted-foreground"
        >
          {{ $t('contacts.friends.empty') }}
        </div>
        <div v-else class="divide-y overflow-hidden rounded-xl border bg-card">
          <div
            v-for="(friend, index) in contact.friends"
            :key="friend.id"
            class="anim-list-in flex items-center gap-3 px-4 py-3"
            :style="{ '--i': Math.min(index, 8) }"
          >
            <NuxtLink :to="{ name: 'user', params: { id: friend.id } }" class="shrink-0">
              <UiAvatar class="size-10 border">
                <UiAvatarImage v-if="friend.avatar" :src="app.mediaUrl(friend.avatar)" alt="" />
                <UiAvatarFallback class="font-heading">{{ initial(friend.nickname) }}</UiAvatarFallback>
              </UiAvatar>
            </NuxtLink>
            <div class="min-w-0 flex-1">
              <NuxtLink
                :to="{ name: 'user', params: { id: friend.id } }"
                class="truncate text-sm font-medium hover:underline"
              >
                {{ friend.nickname }}
              </NuxtLink>
              <p class="truncate text-xs text-muted-foreground">
                {{ $t('user.tarotNo') }}: <span class="font-mono">{{ friend.tarotNo }}</span> ·
                {{ friend.bio || $t('contacts.no.bio') }}
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-1.5">
              <UiButton variant="outline" size="sm" class="shrink-0" @click="openChat(friend.id)">
                {{ $t('contacts.message') }}
              </UiButton>
              <UiDropdownMenu>
                <UiDropdownMenuTrigger as-child>
                  <UiButton variant="ghost" size="icon" class="shrink-0" :aria-label="$t('contacts.menu.more')">
                    <MoreHorizontal class="size-4" />
                  </UiButton>
                </UiDropdownMenuTrigger>
                <UiDropdownMenuContent align="end">
                  <UiDropdownMenuItem @click="navigateTo({ name: 'user', params: { id: friend.id } })">
                    <UserRound class="size-4" />{{ $t('private.panel.profile') }}
                  </UiDropdownMenuItem>
                  <UiDropdownMenuItem variant="destructive" @click="askRemove(friend)">
                    <UserX class="size-4" />{{ $t('contacts.remove') }}
                  </UiDropdownMenuItem>
                </UiDropdownMenuContent>
              </UiDropdownMenu>
            </div>
          </div>
          <div v-if="contact.friendsHasMore" class="flex justify-center py-3">
            <UiButton variant="ghost" size="sm" :disabled="contact.friendsLoading" @click="contact.$loadFriends()">
              {{ $t('load.more') }}
            </UiButton>
          </div>
        </div>
      </section>
    </div>

    <UiDialog v-model:open="addDialogOpen">
      <UiDialogContent class="sm:max-w-sm">
        <UiDialogHeader>
          <UiDialogTitle class="font-heading text-xl">{{ $t('contacts.add.title') }}</UiDialogTitle>
          <UiDialogDescription>
            {{ $t('contacts.add.desc', { name: addTarget?.nickname || '' }) }}
          </UiDialogDescription>
        </UiDialogHeader>
        <UiTextarea v-model="addMessage" :placeholder="$t('contacts.add.message')" maxlength="255" rows="3" />
        <UiDialogFooter>
          <UiButton variant="outline" @click="addDialogOpen = false">{{ $t('cancel') }}</UiButton>
          <UiButton :disabled="sendingRequest" @click="submitAdd">{{ $t('contacts.add') }}</UiButton>
        </UiDialogFooter>
      </UiDialogContent>
    </UiDialog>

    <NewGroupDialog v-model:open="newGroupOpen" />
    <JoinGroupDialog v-model:open="joinOpen" />
    <UiAlertDialog :open="removeOpen" @update:open="(value: boolean) => (removeOpen = value)">
      <UiAlertDialogContent>
        <UiAlertDialogHeader>
          <UiAlertDialogTitle>{{ $t('contacts.remove.title') }}</UiAlertDialogTitle>
          <UiAlertDialogDescription>{{ $t('contacts.remove.desc') }}</UiAlertDialogDescription>
        </UiAlertDialogHeader>
        <UiAlertDialogFooter>
          <UiAlertDialogCancel>{{ $t('cancel') }}</UiAlertDialogCancel>
          <UiAlertDialogAction :disabled="removing" @click="removeFriend">
            {{ $t('contacts.remove') }}
          </UiAlertDialogAction>
        </UiAlertDialogFooter>
      </UiAlertDialogContent>
    </UiAlertDialog>
  </div>
</template>
