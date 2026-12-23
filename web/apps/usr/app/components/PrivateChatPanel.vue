<script setup lang="ts">
import { UserRound } from '@lucide/vue'
import { computed, watch } from 'vue'
import type { ConversationDetail } from '@sdk/client/usr'

const props = defineProps<{ detail: ConversationDetail }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ search: [] }>()

const app = useAppStore()
const contact = useContactStore()

const peer = computed(() => props.detail.peer)

watch(open, (value) => {
  if (!value || !peer.value) return
  void contact.$loadProfile(peer.value.id).catch(() => undefined)
})
</script>

<template>
  <UiSheet v-model:open="open">
    <UiSheetContent
      side="right"
      class="flex w-full flex-col gap-0 p-0 sm:max-w-md"
      style="padding-bottom: env(safe-area-inset-bottom)"
    >
      <UiSheetHeader class="border-b px-4 py-4">
        <UiSheetTitle class="font-heading text-xl">{{ props.detail.title }}</UiSheetTitle>
        <UiSheetDescription>{{ $t('private.panel.desc') }}</UiSheetDescription>
      </UiSheetHeader>

      <div class="min-h-0 flex-1 space-y-5 overflow-y-auto px-4 py-4">
        <section class="flex items-center gap-3">
          <UiAvatar class="size-12 shrink-0 border">
            <UiAvatarImage v-if="peer?.avatar" :src="app.mediaUrl(peer.avatar)" alt="" />
            <UiAvatarFallback><UserRound class="size-5" /></UiAvatarFallback>
          </UiAvatar>
          <div class="min-w-0 flex-1">
            <p class="truncate text-sm font-medium">{{ peer?.username || props.detail.title }}</p>
            <p v-if="peer?.bio" class="truncate text-xs text-muted-foreground">{{ peer.bio }}</p>
          </div>
          <UiButton
            v-if="peer"
            variant="outline"
            size="sm"
            @click="navigateTo({ name: 'user', params: { id: peer.id } })"
          >
            {{ $t('private.panel.profile') }}
          </UiButton>
        </section>

        <ChatPreferences :detail="props.detail" @search="emit('search')" />
      </div>
    </UiSheetContent>
  </UiSheet>
</template>
