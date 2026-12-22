<script setup lang="ts">
import { ArrowLeft } from '@lucide/vue'
import { computed, onMounted, ref, watch } from 'vue'
import { toast } from 'vue-sonner'

definePageMeta({
  name: 'user',
})

const route = useRoute()
const contact = useContactStore()
const chat = useChatStore()
const auth = useAuthStore()

const userId = computed(() => {
  const raw = Array.isArray(route.params.id) ? route.params.id[0] : route.params.id
  const value = Number(raw)
  return Number.isFinite(value) && value > 0 ? value : 0
})

const loading = ref(false)
const failed = ref(false)
const actionLoading = ref(false)

const profile = computed(() => contact.profiles[userId.value])
const relation = computed(() => (auth.id === userId.value ? 'none' : contact.relationOf(userId.value)))
const self = computed(() => auth.id === userId.value)

const addOpen = ref(false)
const addMessage = ref('')
const removeOpen = ref(false)

async function load(force = false) {
  if (!userId.value) {
    failed.value = true
    return
  }
  loading.value = true
  failed.value = false
  try {
    await Promise.all([contact.$loadProfile(userId.value, force), contact.$loadRequests().catch(() => undefined)])
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

watch(userId, () => void load(true), { immediate: true })
onMounted(() => {
  if (userId.value) void load(true)
})

function askAdd() {
  addMessage.value = ''
  addOpen.value = true
}

async function submitAdd() {
  if (actionLoading.value) return
  actionLoading.value = true
  try {
    await contact.$sendRequest(userId.value, addMessage.value.trim())
    addOpen.value = false
    toast.success(t('contacts.request.sent'))
    await contact.$loadProfile(userId.value, true).catch(() => undefined)
  } catch {
    toast.error(t('contacts.request.failed'))
  } finally {
    actionLoading.value = false
  }
}

async function cancelOutgoing() {
  const req = contact.outgoing.find((r) => r.user.id === userId.value)
  if (!req) {
    toast.error(t('contacts.request.action.failed'))
    return
  }
  actionLoading.value = true
  try {
    await contact.$cancelRequest(req.id)
    await contact.$loadProfile(userId.value, true).catch(() => undefined)
  } catch {
    toast.error(t('contacts.request.action.failed'))
  } finally {
    actionLoading.value = false
  }
}

async function acceptIncoming() {
  const req = contact.incoming.find((r) => r.user.id === userId.value)
  if (!req) {
    toast.error(t('contacts.request.action.failed'))
    return
  }
  actionLoading.value = true
  try {
    await contact.$acceptRequest(req.id)
    toast.success(t('contacts.request.accepted'))
    await contact.$loadProfile(userId.value, true).catch(() => undefined)
  } catch {
    toast.error(t('contacts.request.action.failed'))
  } finally {
    actionLoading.value = false
  }
}

async function startChat() {
  actionLoading.value = true
  try {
    const detail = await chat.$createPrivate(userId.value)
    await navigateTo({ name: 'chat', params: { id: detail.id } })
  } catch {
    toast.error(t('contacts.message.failed'))
  } finally {
    actionLoading.value = false
  }
}

async function removeFriend() {
  removeOpen.value = false
  actionLoading.value = true
  try {
    await contact.$removeFriend(userId.value)
    toast.success(t('contacts.removed'))
    await contact.$loadProfile(userId.value, true).catch(() => undefined)
  } catch {
    toast.error(t('contacts.remove.failed'))
  } finally {
    actionLoading.value = false
  }
}

const { t } = useI18n()
</script>

<template>
  <div class="h-full overflow-y-auto">
    <div class="mx-auto flex w-full max-w-xl flex-col gap-4 px-4 py-5">
      <div class="flex items-center gap-2">
        <UiButton variant="ghost" size="icon" class="size-10" :aria-label="$t('chat.back')" @click="$router.back()">
          <ArrowLeft class="size-5" />
        </UiButton>
        <h2 class="font-heading text-lg font-semibold">{{ $t('urls.profile') }}</h2>
      </div>

      <div v-if="loading && !profile" class="flex justify-center py-12">
        <UiSpinner class="size-6 text-primary" />
      </div>
      <div
        v-else-if="failed || !profile"
        class="flex flex-col items-center gap-3 rounded-2xl border bg-card px-6 py-12 text-center"
      >
        <p class="text-sm text-muted-foreground">{{ $t('contacts.profile.not.found') }}</p>
        <UiButton variant="outline" @click="$router.back()">{{ $t('chat.back') }}</UiButton>
      </div>
      <UserProfileCard
        v-else
        :user="profile"
        :relation="relation"
        :self="self"
        :loading="actionLoading"
        @add="askAdd"
        @cancel="cancelOutgoing"
        @accept="acceptIncoming"
        @message="startChat"
        @remove="removeOpen = true"
        @settings="navigateTo({ name: 'settings' })"
      />
    </div>

    <UiDialog v-model:open="addOpen">
      <UiDialogContent class="sm:max-w-sm">
        <UiDialogHeader>
          <UiDialogTitle class="font-heading text-xl">{{ $t('contacts.add.title') }}</UiDialogTitle>
          <UiDialogDescription>{{ $t('contacts.add.desc', { name: profile?.username || '' }) }}</UiDialogDescription>
        </UiDialogHeader>
        <UiTextarea v-model="addMessage" :placeholder="$t('contacts.add.message')" maxlength="255" rows="3" />
        <UiDialogFooter>
          <UiButton variant="outline" @click="addOpen = false">{{ $t('cancel') }}</UiButton>
          <UiButton :disabled="actionLoading" @click="submitAdd">{{ $t('contacts.add') }}</UiButton>
        </UiDialogFooter>
      </UiDialogContent>
    </UiDialog>

    <UiAlertDialog :open="removeOpen" @update:open="(value: boolean) => (removeOpen = value)">
      <UiAlertDialogContent>
        <UiAlertDialogHeader>
          <UiAlertDialogTitle>{{ $t('contacts.remove.title') }}</UiAlertDialogTitle>
          <UiAlertDialogDescription>{{ $t('contacts.remove.desc') }}</UiAlertDialogDescription>
        </UiAlertDialogHeader>
        <UiAlertDialogFooter>
          <UiAlertDialogCancel>{{ $t('cancel') }}</UiAlertDialogCancel>
          <UiAlertDialogAction @click="removeFriend">{{ $t('contacts.remove') }}</UiAlertDialogAction>
        </UiAlertDialogFooter>
      </UiAlertDialogContent>
    </UiAlertDialog>
  </div>
</template>
