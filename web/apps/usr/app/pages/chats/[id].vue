<script setup lang="ts">
import { ArrowLeft } from '@lucide/vue'
import { computed, ref, watch } from 'vue'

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
const loading = ref(false)
const failed = ref(false)
let loadSeq = 0

async function load(id: number) {
  if (!id) {
    chat.activeId = null
    loading.value = false
    failed.value = false
    return
  }
  const seq = ++loadSeq
  loading.value = true
  failed.value = false
  try {
    await chat.$loadActiveConversation(id)
    if (seq === loadSeq) failed.value = false
  } catch {
    if (seq === loadSeq) failed.value = true
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

watch(
  convId,
  async (id) => {
    await load(id)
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
        <div v-if="loading" class="flex flex-1 items-center justify-center">
          <UiSpinner class="size-6 text-primary" />
        </div>
        <div v-else-if="failed" class="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
          <p class="text-sm text-muted-foreground">{{ $t('chat.load.failed') }}</p>
          <div class="flex items-center gap-2">
            <UiButton variant="outline" class="leading-none" @click="load(convId)">{{ $t('retry') }}</UiButton>
            <UiButton variant="outline" class="leading-none" @click="navigateTo({ name: 'chats' })">
              <ArrowLeft class="size-4" />{{ $t('chat.back') }}
            </UiButton>
          </div>
        </div>
        <ChatWindow v-else-if="activeDetail" :conversation-id="convId" show-back />
        <div v-else class="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
          <p class="text-sm text-muted-foreground">{{ $t('chat.not.found') }}</p>
          <UiButton variant="outline" class="leading-none" @click="navigateTo({ name: 'chats' })">
            <ArrowLeft class="size-4" />{{ $t('chat.back') }}
          </UiButton>
        </div>
      </template>
    </div>
  </div>
</template>
