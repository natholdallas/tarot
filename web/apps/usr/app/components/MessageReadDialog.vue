<script setup lang="ts">
import type { ConversationDetail, Message } from '@sdk/client/usr'
import { receiptSummary } from '~/lib/readReceipt'

const props = defineProps<{
  open: boolean
  detail?: ConversationDetail | null
  message?: Message | null
}>()
const emit = defineEmits<{ 'update:open': [value: boolean] }>()

const app = useAppStore()
const summary = computed(() => (props.detail && props.message ? receiptSummary(props.detail, props.message) : null))
</script>

<template>
  <UiDialog :open="open" @update:open="emit('update:open', $event)">
    <UiDialogContent class="sm:max-w-sm">
      <UiDialogHeader>
        <UiDialogTitle class="font-heading text-xl">{{ $t('chat.read.title') }}</UiDialogTitle>
      </UiDialogHeader>
      <template v-if="summary">
        <div class="max-h-72 space-y-1 overflow-y-auto">
          <p class="text-xs font-medium text-muted-foreground">
            {{ $t('chat.read.read') }} {{ summary.readers.length }}
          </p>
          <ul v-if="summary.readers.length" class="space-y-1">
            <li v-for="user in summary.readers" :key="user.id" class="flex items-center gap-2 text-sm">
              <UiAvatar class="size-6 shrink-0 border">
                <UiAvatarImage v-if="user.avatar" :src="app.mediaUrl(user.avatar)" alt="" />
                <UiAvatarFallback class="text-[10px]">{{
                  (user.nickname || '?').slice(0, 1).toUpperCase()
                }}</UiAvatarFallback>
              </UiAvatar>
              <span class="truncate">{{ user.nickname }}</span>
            </li>
          </ul>
          <p v-else class="text-sm text-muted-foreground">-</p>
        </div>
        <div class="max-h-72 space-y-1 overflow-y-auto">
          <p class="text-xs font-medium text-muted-foreground">
            {{ $t('chat.read.unread') }} {{ summary.unread.length }}
          </p>
          <ul v-if="summary.unread.length" class="space-y-1">
            <li v-for="user in summary.unread" :key="user.id" class="flex items-center gap-2 text-sm">
              <UiAvatar class="size-6 shrink-0 border">
                <UiAvatarImage v-if="user.avatar" :src="app.mediaUrl(user.avatar)" alt="" />
                <UiAvatarFallback class="text-[10px]">{{
                  (user.nickname || '?').slice(0, 1).toUpperCase()
                }}</UiAvatarFallback>
              </UiAvatar>
              <span class="truncate">{{ user.nickname }}</span>
            </li>
          </ul>
          <p v-else class="text-sm text-muted-foreground">-</p>
        </div>
      </template>
      <UiDialogFooter>
        <UiButton variant="outline" @click="emit('update:open', false)">{{ $t('cancel') }}</UiButton>
      </UiDialogFooter>
    </UiDialogContent>
  </UiDialog>
</template>
