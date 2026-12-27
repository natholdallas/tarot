<script setup lang="ts">
import { UserFriendsPage, api } from '@sdk/client/adm'
import { useDebounceFn } from '@vueuse/core'

const open = defineModel<boolean>('open', { default: false })
const props = defineProps<{ userId: number; username?: string }>()

const app = useAppStore()
const { mdAndUp } = useVDisplay()
const { t } = useI18n()

const page = ref(1)
const size = 10
const keyword = ref('')
const result = ref<UserFriendsPage>(inst(UserFriendsPage))

const { loading, send } = useRequest(
  () =>
    api.user.listUserFriends(props.userId, {
      page: page.value,
      size,
      keyword: keyword.value.trim() || undefined,
    }),
  { immediate: false, abortLast: true },
)
  .onSuccess(({ data }) => {
    result.value = data
  })
  .onError(() => {
    useSnackBar().error(t('user.friends.failed'))
  })

const pages = computed(() => Math.max(1, Math.ceil(result.value.total / size)))

function load() {
  if (!props.userId) return
  send()
}

const debouncedSearch = useDebounceFn(() => {
  page.value = 1
  load()
}, 300)

watch(keyword, () => debouncedSearch())

watch(
  [open, () => props.userId],
  ([isOpen]) => {
    if (!isOpen) return
    page.value = 1
    keyword.value = ''
    result.value = inst(UserFriendsPage)
    load()
  },
  { immediate: true },
)

function goPage(next: number) {
  if (next < 1 || next > pages.value || loading.value) return
  page.value = next
  load()
}
</script>

<template>
  <VDialog v-model="open" :fullscreen="!mdAndUp" :max-width="560" persistent>
    <VCard rounded="lg" class="flex h-full max-h-[86vh] flex-col overflow-hidden">
      <div class="flex items-center gap-3 px-5 pt-5 pb-3">
        <div class="grid size-9 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary">
          <VIcon icon="mdi-account-multiple-outline" size="20" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="text-title-small font-weight-bold truncate">
            {{ t('user.friends.title') }}<template v-if="props.username"> · {{ props.username }}</template>
          </p>
          <p class="text-body-small text-medium-emphasis">{{ t('user.friends.desc') }}</p>
        </div>
        <VBtn icon="mdi-close" variant="text" size="small" :aria-label="t('cancel')" @click="open = false" />
      </div>

      <div class="px-5 pb-3">
        <VTextField
          v-model="keyword"
          :placeholder="t('user.friends.search')"
          prepend-inner-icon="mdi-magnify"
          variant="outlined"
          density="comfortable"
          hide-details
          clearable
        />
      </div>
      <VDivider />

      <div class="min-h-0 flex-1 overflow-y-auto p-2">
        <div v-if="loading && !result.content.length" class="flex justify-center py-12">
          <VProgressCircular indeterminate color="primary" size="32" />
        </div>
        <div
          v-else-if="!loading && !result.content.length"
          class="flex flex-col items-center justify-center gap-1 py-12 text-medium-emphasis"
        >
          <VIcon icon="mdi-account-multiple-outline" size="34" />
          <span class="text-body-small">{{ t('no.data') }}</span>
        </div>
        <VList v-else density="comfortable">
          <VListItem
            v-for="friend in result.content"
            :key="friend.id"
            :title="friend.username"
            :subtitle="friend.bio || `#${friend.id}`"
          >
            <template #prepend>
              <VAvatar size="36" rounded="lg" color="primary" variant="tonal" class="overflow-hidden mr-3">
                <VImg v-if="friend.avatar" :src="app.mediaUrl(friend.avatar)" cover alt="" />
                <span v-else class="text-body-small font-weight-bold">
                  {{ (friend.username || '?').slice(0, 1).toUpperCase() }}
                </span>
              </VAvatar>
            </template>
            <template #append>
              <VChip v-if="friend.is_banned" size="small" color="error" variant="tonal">
                {{ t('user.status.banned') }}
              </VChip>
            </template>
          </VListItem>
        </VList>
      </div>

      <VDivider />
      <div class="flex items-center justify-between gap-2 px-5 py-3">
        <span class="text-body-small text-medium-emphasis">{{ t('total') }}: {{ result.total }}</span>
        <div class="flex items-center gap-1">
          <VBtn
            icon="mdi-chevron-left"
            variant="text"
            size="small"
            :disabled="loading || page <= 1"
            :aria-label="t('user.friends.prev')"
            @click="goPage(page - 1)"
          />
          <span class="text-body-small tabular-nums">{{ page }} / {{ pages }}</span>
          <VBtn
            icon="mdi-chevron-right"
            variant="text"
            size="small"
            :disabled="loading || page >= pages"
            :aria-label="t('user.friends.next')"
            @click="goPage(page + 1)"
          />
        </div>
      </div>
    </VCard>
  </VDialog>
</template>
