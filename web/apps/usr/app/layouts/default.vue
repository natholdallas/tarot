<script setup lang="ts">
import { Compass, MessageCircle, Settings2, Users } from '@lucide/vue'
import { onBeforeUnmount, onMounted, computed } from 'vue'
import type { Component } from 'vue'
import { useRoute } from 'vue-router'
import type { RouteLocationRaw } from 'vue-router'

const route = useRoute()
const app = useAppStore()
const user = useUserStore()
const contact = useContactStore()
const realtime = useRealtimeStore()
const { t } = useI18n()
const chatsLink: RouteLocationRaw = { name: 'chats' }

app.$load()
user.$load()
void contact.$loadRequests().catch(() => undefined)

const brand = computed(() => ($t('app.name') || 'Tarot').slice(0, 1).toUpperCase())

const navItems = computed<{ to: RouteLocationRaw; icon: Component; label: string; match: string }[]>(() => [
  { to: { name: 'chats' }, icon: MessageCircle, label: t('urls.chats'), match: '/chats' },
  { to: { name: 'contacts' }, icon: Users, label: t('urls.contacts'), match: '/contacts' },
  { to: { name: 'moments' }, icon: Compass, label: t('urls.moments'), match: '/moments' },
  { to: { name: 'settings' }, icon: Settings2, label: t('urls.settings'), match: '/settings' },
])

function isActive(match: string): boolean {
  return route.path === match || route.path.startsWith(`${match}/`)
}

const title = computed(() => {
  if (route.name === 'chat') return t('urls.chats')
  if (route.name === 'user') return t('urls.profile')
  if (route.name === 'moments-new') return t('urls.moments.new')
  return t(`urls.${String(route.name ?? 'chats')}`)
})

const avatarInitial = computed(() => (user.profile.nickname || '?').slice(0, 1).toUpperCase())

onMounted(() => {
  realtime.connect()
})

onBeforeUnmount(() => {
  realtime.disconnect()
})
</script>

<template>
  <div class="flex h-[100dvh] w-full overflow-hidden bg-background text-foreground">
    <aside class="hidden w-[72px] shrink-0 flex-col items-center border-r bg-card py-3 md:flex">
      <NuxtLink
        :to="chatsLink"
        class="grid size-10 shrink-0 place-items-center rounded-xl bg-primary font-heading text-lg font-bold text-primary-foreground transition-transform duration-150 active:scale-95"
        :aria-label="$t('urls.chats')"
      >
        {{ brand }}
      </NuxtLink>

      <nav class="mt-6 flex min-h-0 flex-1 flex-col items-center gap-2">
        <NuxtLink
          v-for="item in navItems"
          :key="item.label"
          :to="item.to"
          :title="item.label"
          :aria-label="item.label"
          class="relative grid size-11 place-items-center rounded-xl transition-[background-color,color,transform] duration-200 active:scale-95"
          :class="
            isActive(item.match)
              ? 'bg-primary/10 text-primary'
              : 'text-muted-foreground hover:bg-muted hover:text-foreground'
          "
        >
          <component :is="item.icon" class="size-5" />
          <UiBadge
            v-if="item.match === '/contacts' && contact.incomingTotal > 0"
            class="pointer-events-none absolute top-0.5 right-0.5 h-4 min-w-4 justify-center rounded-full border-0 bg-primary px-1 text-[9px] leading-none text-primary-foreground"
          >
            {{ contact.incomingTotal > 99 ? '99+' : contact.incomingTotal }}
          </UiBadge>
        </NuxtLink>
      </nav>

      <NuxtLink
        to="/settings"
        class="mt-2 shrink-0 transition-transform duration-150 active:scale-95"
        :aria-label="$t('urls.settings')"
      >
        <UiAvatar class="size-10 border">
          <UiAvatarImage v-if="user.profile.avatar" :src="app.mediaUrl(user.profile.avatar)" alt="" />
          <UiAvatarFallback class="font-heading">{{ avatarInitial }}</UiAvatarFallback>
        </UiAvatar>
      </NuxtLink>
    </aside>

    <div class="flex min-w-0 flex-1 flex-col overflow-hidden">
      <header
        class="flex h-14 shrink-0 items-center justify-between gap-3 border-b bg-card px-4 md:hidden"
        style="padding-top: env(safe-area-inset-top)"
      >
        <div class="flex min-w-0 items-center gap-2">
          <NuxtLink
            v-if="route.name !== 'chats'"
            :to="chatsLink"
            class="grid size-10 place-items-center rounded-lg text-muted-foreground transition-[background-color,color,transform] duration-150 active:scale-90"
            :aria-label="$t('nav.back')"
            @click.prevent="$router.back()"
          >
            <svg viewBox="0 0 24 24" class="size-5" fill="none" stroke="currentColor" stroke-width="2">
              <path d="M15 18l-6-6 6-6" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </NuxtLink>
          <span class="truncate font-heading text-[17px] font-semibold leading-none">{{ title }}</span>
        </div>
        <NuxtLink to="/settings" :aria-label="$t('urls.settings')">
          <UiAvatar class="size-9 border">
            <UiAvatarImage v-if="user.profile.avatar" :src="app.mediaUrl(user.profile.avatar)" alt="" />
            <UiAvatarFallback class="font-heading">{{ avatarInitial }}</UiAvatarFallback>
          </UiAvatar>
        </NuxtLink>
      </header>

      <main class="min-h-0 flex-1 overflow-hidden">
        <slot />
      </main>

      <nav class="flex shrink-0 border-t bg-card md:hidden" style="padding-bottom: env(safe-area-inset-bottom)">
        <NuxtLink
          v-for="item in navItems"
          :key="item.label"
          :to="item.to"
          class="flex h-16 flex-1 flex-col items-center justify-center gap-1 text-[11px] font-medium transition-[background-color,color,transform] duration-200 active:scale-95"
          :class="isActive(item.match) ? 'text-primary' : 'text-muted-foreground'"
        >
          <span class="relative">
            <component :is="item.icon" class="size-5" />
            <UiBadge
              v-if="item.match === '/contacts' && contact.incomingTotal > 0"
              class="pointer-events-none absolute -top-1.5 -right-2.5 h-4 min-w-4 justify-center rounded-full border-0 bg-primary px-1 text-[9px] leading-none text-primary-foreground"
            >
              {{ contact.incomingTotal > 99 ? '99+' : contact.incomingTotal }}
            </UiBadge>
          </span>
          <span>{{ item.label }}</span>
        </NuxtLink>
      </nav>
    </div>
  </div>
</template>
