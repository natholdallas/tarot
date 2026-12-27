<script setup lang="ts">
import { Trash2, UserRound, UserX } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import type { ConversationDetail } from '@sdk/client/usr'

const props = defineProps<{ detail: ConversationDetail }>()
const open = defineModel<boolean>('open', { default: false })

const app = useAppStore()
const contact = useContactStore()
const chat = useChatStore()
const { t } = useI18n()

const peer = computed(() => props.detail.peer)
const canRemove = computed(() => !!peer.value && contact.relationOf(peer.value.id) === 'friend')
const deleteOpen = ref(false)
const removeOpen = ref(false)
const busy = ref(false)

async function deleteConversation() {
  deleteOpen.value = false
  if (busy.value) return
  busy.value = true
  try {
    await chat.$hideConversation(props.detail.id)
    open.value = false
    toast.success(t('chat.conv.deleted'))
  } catch {
    toast.error(t('chat.conv.delete.failed'))
  } finally {
    busy.value = false
  }
}

async function removeFriend() {
  removeOpen.value = false
  if (!peer.value || busy.value) return
  busy.value = true
  try {
    await contact.$removeFriend(peer.value.id)
    open.value = false
    toast.success(t('contacts.removed'))
  } catch {
    toast.error(t('contacts.remove.failed'))
  } finally {
    busy.value = false
  }
}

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
            <p class="truncate text-sm font-medium">{{ peer?.nickname }}</p>
            <p v-if="peer?.bio" class="truncate text-xs text-muted-foreground">{{ peer.bio }}</p>
          </div>
        </section>

        <ChatPreferences :detail="props.detail" />

        <section class="space-y-2">
          <h3 class="px-1 text-xs font-medium uppercase tracking-wider text-muted-foreground">
            {{ $t('private.panel.actions') }}
          </h3>
          <div class="flex flex-col gap-2">
            <UiButton
              v-if="peer"
              variant="outline"
              class="w-full justify-start"
              @click="navigateTo({ name: 'user', params: { id: peer.id } })"
            >
              <UserRound class="size-4" />{{ $t('private.panel.profile') }}
            </UiButton>
            <UiButton variant="outline" class="w-full justify-start" :disabled="busy" @click="deleteOpen = true">
              <Trash2 class="size-4" />{{ $t('chat.conv.delete') }}
            </UiButton>
            <UiButton
              v-if="canRemove"
              variant="destructive"
              class="w-full justify-start"
              :disabled="busy"
              @click="removeOpen = true"
            >
              <UserX class="size-4" />{{ $t('contacts.remove') }}
            </UiButton>
          </div>
        </section>
      </div>
    </UiSheetContent>
  </UiSheet>

  <UiAlertDialog :open="deleteOpen" @update:open="(value: boolean) => (deleteOpen = value)">
    <UiAlertDialogContent>
      <UiAlertDialogHeader>
        <UiAlertDialogTitle>{{ $t('chat.conv.delete.title') }}</UiAlertDialogTitle>
        <UiAlertDialogDescription>{{ $t('chat.conv.delete.desc') }}</UiAlertDialogDescription>
      </UiAlertDialogHeader>
      <UiAlertDialogFooter>
        <UiAlertDialogCancel>{{ $t('cancel') }}</UiAlertDialogCancel>
        <UiAlertDialogAction :disabled="busy" @click="deleteConversation">
          {{ $t('chat.conv.delete') }}
        </UiAlertDialogAction>
      </UiAlertDialogFooter>
    </UiAlertDialogContent>
  </UiAlertDialog>

  <UiAlertDialog :open="removeOpen" @update:open="(value: boolean) => (removeOpen = value)">
    <UiAlertDialogContent>
      <UiAlertDialogHeader>
        <UiAlertDialogTitle>{{ $t('contacts.remove.title') }}</UiAlertDialogTitle>
        <UiAlertDialogDescription>{{ $t('contacts.remove.desc') }}</UiAlertDialogDescription>
      </UiAlertDialogHeader>
      <UiAlertDialogFooter>
        <UiAlertDialogCancel>{{ $t('cancel') }}</UiAlertDialogCancel>
        <UiAlertDialogAction :disabled="busy" @click="removeFriend">
          {{ $t('contacts.remove') }}
        </UiAlertDialogAction>
      </UiAlertDialogFooter>
    </UiAlertDialogContent>
  </UiAlertDialog>
</template>
