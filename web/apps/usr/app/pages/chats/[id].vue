<script setup lang="ts">
import { ArrowLeft } from '@lucide/vue'
import { computed, watch } from 'vue'

definePageMeta({
  name: 'chat',
})

const route = useRoute()
const chat = useChatStore()

const convId = computed(() => {
  const raw = Array.isArray(route.params.id) ? route.params.id[0] : route.params.id
  const value = Number(raw)
  return Number.isFinite(value) && value > 0 ? value : 0
})

const activeDetail = computed(() => (convId.value ? chat.details[convId.value] : undefined))

watch(
  convId,
  async (id) => {
    if (!id) {
      chat.activeId = null
      return
    }
    await chat.$loadActiveConversation(id).catch(() => undefined)
  },
  { immediate: true },
)
</script>

<template>
  <div class="flex h-full min-h-0">
    <div class="hidden h-full w-[360px] shrink-0 flex-col border-r md:flex">
      <ConversationList :active-id="convId || null" />
    </div>
    <div class="flex min-h-0 min-w-0 flex-1 flex-col">
      <div v-if="!convId" class="flex flex-1 items-center justify-center text-sm text-muted-foreground">
        {{ $t('chats.empty.title') }}
      </div>
      <template v-else>
        <div v-if="!activeDetail && chat.activeId === convId" class="flex flex-1 items-center justify-center">
          <UiSpinner class="size-6 text-primary" />
        </div>
        <ChatWindow v-else-if="activeDetail" :conversation-id="convId" show-back />
        <div v-else class="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
          <p class="text-sm text-muted-foreground">{{ $t('chat.not.found') }}</p>
          <UiButton variant="outline" @click="navigateTo({ name: 'chats' })">
            <ArrowLeft class="size-4" />{{ $t('chat.back') }}
          </UiButton>
        </div>
      </template>
    </div>
  </div>
</template>
