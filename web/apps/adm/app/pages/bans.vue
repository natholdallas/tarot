<script setup lang="ts">
import { User, UsersPage, api } from '@sdk/client/adm'
import { useDayjs } from '#dayjs'
import { clampPageAfterRemoval } from '~/lib/page'

definePageMeta({
  name: 'bans',
})

const day = useDayjs()
const { t } = useI18n()
const snackbar = useSnackBar()
const { mdAndDown } = useVDisplay()

const queries = ref({ page: 1, size: 20, column: 'banned_at', desc: true })

const { loading, data, send } = useWatcher(
  () => api.user.list({ ...queries.value, banned: true }),
  [() => ({ ...queries.value })],
  {
    immediate: true,
    debounce: 200,
    abortLast: true,
    initialData: inst(UsersPage),
  },
)

const { loading: unbanning, send: unban } = useRequest(() => api.user.unban(target.value.id), {
  immediate: false,
})
  .onSuccess(() => {
    unbanOpen.value = false
    snackbar.success(t('bans.unban.success'))
    const remaining = Math.max(0, (data.value?.total ?? 1) - 1)
    queries.value.page = clampPageAfterRemoval(queries.value.page, remaining, queries.value.size)
    send()
  })
  .onError(() => {
    snackbar.error(t('bans.unban.failed'))
  })

const unbanOpen = ref(false)
const target = ref<User>(inst(User))
const detailOpen = ref(false)

function askUnban(item: User) {
  target.value = item
  unbanOpen.value = true
}

function showDetail(item: User) {
  target.value = item
  detailOpen.value = true
}

function formatTime(v?: string | null): string {
  if (!v) return '-'
  return day(v).format('YYYY-MM-DD HH:mm:ss')
}

const headers = computed(() =>
  [
    { title: t('user.username'), key: 'username', sortable: true },
    { title: t('model.id'), key: 'id', sortable: true },
    { title: t('bans.reason'), key: 'ban_reason', sortable: false },
    { title: t('bans.banned.at'), key: 'banned_at', sortable: true },
    { key: 'actions', sortable: false, align: 'end' as const },
  ].filter((h) => !(mdAndDown.value && h.key === 'id')),
)
</script>

<template>
  <ComCtl :loading="[loading, unbanning]" class="flex w-full flex-col gap-4 p-2 lg:p-3">
    <AppPageHeader
      icon="mdi-account-cancel"
      :title="$t('urls.bans')"
      :description="$t('bans.desc')"
      :count="data.total"
    />

    <VCard border rounded="lg" class="flex-1 min-h-0 overflow-hidden">
      <VDataTableServer
        v-model:items-per-page="queries.size"
        v-model:page="queries.page"
        :headers="headers"
        :items="data.content"
        :items-length="data.total"
        :items-per-page-options="[10, 20, 50, 100]"
        :loading="loading"
        no-data-text="no.data"
        class="adm-table"
        height="100%"
        fixed-header
        density="comfortable"
        hover
        @update:options="({ sortBy }) => vtables.sort(queries, sortBy)"
      >
        <template #[`item.id`]="{ item }"
          ><span class="tabular-nums">{{ item.id }}</span></template
        >
        <template #[`item.username`]="{ item }">
          <button class="text-left hover:underline" @click="showDetail(item)">{{ item.username }}</button>
        </template>
        <template #[`item.ban_reason`]="{ item }">
          <span class="line-clamp-2 max-w-[420px] text-body-medium">{{ item.ban_reason || '-' }}</span>
        </template>
        <template #[`item.banned_at`]="{ item }">
          <span class="tabular-nums">{{ formatTime(item.banned_at) }}</span>
        </template>
        <template #[`item.actions`]="{ item }">
          <div class="flex items-center justify-end gap-1">
            <AppIconBtn icon="mdi-information" :tooltip="$t('bans.view')" @click="showDetail(item)" />
            <AppIconBtn icon="mdi-account-check" tone="success" :tooltip="$t('user.unban')" @click="askUnban(item)" />
          </div>
        </template>
      </VDataTableServer>
    </VCard>

    <AppModal v-model="detailOpen" :title="$t('bans.detail.title')" icon="mdi-account-cancel" no-footer>
      <div class="flex flex-col divide-y divide-on-surface/10">
        <div class="flex items-start justify-between gap-4 py-2.5">
          <span class="text-body-medium text-medium-emphasis">{{ $t('user.username') }}</span>
          <span class="text-body-medium font-weight-medium text-right">{{ target.username }}</span>
        </div>
        <div class="flex items-start justify-between gap-4 py-2.5">
          <span class="text-body-medium text-medium-emphasis">{{ $t('model.id') }}</span>
          <span class="text-body-medium font-weight-medium text-right tabular-nums">{{ target.id }}</span>
        </div>
        <div class="flex items-start justify-between gap-4 py-2.5">
          <span class="text-body-medium text-medium-emphasis">{{ $t('bans.banned.at') }}</span>
          <span class="text-body-medium font-weight-medium text-right">{{ formatTime(target.banned_at) }}</span>
        </div>
        <div class="flex flex-col gap-1 py-2.5">
          <span class="text-body-medium text-medium-emphasis">{{ $t('bans.reason') }}</span>
          <span class="whitespace-pre-wrap text-body-medium font-weight-medium">{{ target.ban_reason || '-' }}</span>
        </div>
      </div>
    </AppModal>

    <AppModal
      v-model="unbanOpen"
      :title="$t('bans.unban.title')"
      :description="$t('bans.unban.confirm')"
      icon="mdi-account-check"
      :confirm-text="$t('user.unban')"
      :loading="unbanning"
      @confirm="unban"
    />
  </ComCtl>
</template>
