<script setup lang="ts">
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import type { GroupInvitePreview } from '@sdk/client/usr'

definePageMeta({
  name: 'join',
  layout: 'minimal',
})

const { t } = useI18n()
const route = useRoute()
const app = useAppStore()
const auth = useAuthStore()

const loading = ref(true)
const invalid = ref(false)
const preview = ref<GroupInvitePreview | null>(null)
const joining = ref(false)

const code = computed(() => {
  const raw = route.params.code
  return Array.isArray(raw) ? (raw[0] ?? '') : (raw ?? '')
})

function statusOf(err: unknown): number | undefined {
  if (err && typeof err === 'object' && 'status' in err) {
    const status = err.status
    return typeof status === 'number' ? status : undefined
  }
  return undefined
}

onMounted(async () => {
  void app.$load()
  await auth.$restore()
  if (!code.value) {
    invalid.value = true
    loading.value = false
    return
  }
  try {
    preview.value = await api.group.findGroupInvite(code.value, { meta: { silent: true } })
  } catch {
    invalid.value = true
  } finally {
    loading.value = false
  }
})

function signIn() {
  sessionStorage.setItem('auth:redirect', `/join/${code.value}`)
  void navigateTo({ name: 'entrance' })
}

async function join() {
  if (joining.value || !preview.value) return
  joining.value = true
  try {
    const detail = await api.group.join({ code: code.value }, { meta: { silent: true } })
    await navigateTo({ name: 'chat', params: { id: detail.id } })
  } catch (err) {
    if (statusOf(err) === 409) toast.error(t('join.full'))
    else toast.error(t('join.failed'))
  } finally {
    joining.value = false
  }
}
</script>

<template>
  <ComCtl class="flex items-center justify-center p-4">
    <UiCard class="w-full max-w-md">
      <UiCardHeader>
        <UiCardTitle class="font-heading">{{ $t('join.title') }}</UiCardTitle>
        <UiCardDescription>{{ $t('join.desc') }}</UiCardDescription>
      </UiCardHeader>
      <UiCardContent class="flex flex-col items-center gap-4">
        <div v-if="loading" class="flex justify-center py-6">
          <UiSpinner class="size-6 text-primary" />
        </div>

        <template v-else-if="invalid || !preview">
          <p class="py-4 text-center text-sm text-muted-foreground">{{ $t('join.invalid') }}</p>
          <UiButton variant="outline" class="w-full" @click="navigateTo({ name: 'index' })">
            {{ $t('urls.index') }}
          </UiButton>
        </template>

        <template v-else>
          <UiAvatar class="size-16 shrink-0 border">
            <UiAvatarImage v-if="preview.avatar" :src="app.mediaUrl(preview.avatar)" alt="" />
            <UiAvatarFallback class="font-heading text-xl">
              {{ (preview.title || '?').slice(0, 1).toUpperCase() }}
            </UiAvatarFallback>
          </UiAvatar>
          <div class="space-y-1 text-center">
            <p class="text-base font-semibold">{{ preview.title }}</p>
            <p class="text-xs text-muted-foreground">
              {{ $t('group.members.count', { n: preview.memberCount, count: preview.memberCount }) }}
            </p>
          </div>
          <UiButton v-if="!auth.accessToken" class="w-full" @click="signIn">
            {{ $t('join.sign.in') }}
          </UiButton>
          <UiButton v-else class="w-full" :disabled="joining" @click="join">
            {{ $t('join.action') }}
          </UiButton>
        </template>
      </UiCardContent>
    </UiCard>
  </ComCtl>
</template>
