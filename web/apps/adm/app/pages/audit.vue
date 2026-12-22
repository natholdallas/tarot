<script setup lang="ts">
import { AuditLog, AuditLogsPage, api } from '@sdk/client/adm'
import { useDebounceFn } from '@vueuse/core'
import { useDayjs } from '#dayjs'

definePageMeta({
  name: 'audit',
})

const day = useDayjs()
const { t } = useI18n()
const { mdAndDown } = useVDisplay()

// Fixed action literals exposed by internal/audit/audit.go.
const ACTIONS = [
  'adm.auth.login',
  'adm.profile.update',
  'adm.profile.password',
  'adm.profile.avatar.upload',
  'adm.profile.avatar.delete',
  'adm.admin.create',
  'adm.admin.update',
  'adm.admin.delete',
  'adm.admin.reset_password',
  'adm.user.create',
  'adm.user.update',
  'adm.user.delete',
  'adm.user.reset_password',
  'adm.user.ban',
  'adm.user.unban',
  'adm.media.upload',
  'adm.media.delete',
  'adm.rate.sync',
]

const queries = ref({ page: 1, size: 20 })
const action = ref('')
const keyword = ref('')
const fromDate = ref('')
const toDate = ref('')

function localStart(value: string): string | undefined {
  if (!value) return undefined
  const d = new Date(`${value}T00:00:00`)
  return Number.isNaN(d.getTime()) ? undefined : d.toISOString()
}
function localEnd(value: string): string | undefined {
  if (!value) return undefined
  const d = new Date(`${value}T23:59:59.999`)
  return Number.isNaN(d.getTime()) ? undefined : d.toISOString()
}

const params = computed(() => ({
  ...queries.value,
  action: action.value || undefined,
  keyword: keyword.value.trim() || undefined,
  from: localStart(fromDate.value),
  to: localEnd(toDate.value),
}))

const { loading, data, send } = useWatcher(() => api.audit.list(params.value), [() => ({ ...params.value })], {
  immediate: true,
  debounce: 250,
  abortLast: true,
  initialData: inst(AuditLogsPage),
})

const actionItems = computed(() => [
  { title: t('audit.all.actions'), value: '' },
  ...ACTIONS.map((a) => ({ title: a, value: a })),
])

const applyDebounced = useDebounceFn(() => {
  queries.value.page = 1
  send()
}, 350)

watch([action, keyword, fromDate, toDate], () => applyDebounced())
watch(action, () => {
  queries.value.page = 1
})

const detailOpen = ref(false)
const detailItem = ref<AuditLog>(inst(AuditLog))
const detailJSON = computed(() => {
  const raw = detailItem.value.detail
  if (!raw) return ''
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
})

function openDetail(item: AuditLog) {
  detailItem.value = item
  detailOpen.value = true
}

function formatTime(v?: string): string {
  if (!v) return '-'
  return day(v).format('YYYY-MM-DD HH:mm:ss')
}

function formatTarget(item: { target_type?: string; target_id?: string }): string {
  const type = item.target_type || '-'
  return item.target_id ? `${type} #${item.target_id}` : type
}

const headers = computed(() => {
  const all = [
    { title: t('audit.time'), key: 'created_at', sortable: false },
    { title: t('audit.actor'), key: 'actor_username', sortable: false },
    { title: t('audit.action'), key: 'action', sortable: false },
    { title: t('audit.target'), key: 'target', sortable: false },
    { title: t('audit.ip'), key: 'ip', sortable: false },
    { title: t('audit.country'), key: 'country', sortable: false },
    { key: 'actions', sortable: false, align: 'end' as const },
  ]
  return mdAndDown.value ? all.filter((h) => !['ip', 'country'].includes(h.key)) : all
})
</script>

<template>
  <ComCtl :loading="loading" class="flex w-full flex-col gap-4 p-2 lg:p-3">
    <AppPageHeader
      icon="mdi-clipboard-text-clock"
      :title="$t('urls.audit')"
      :description="$t('audit.desc')"
      :count="data.total"
    >
      <template #actions>
        <AppIconBtn icon="mdi-refresh" :tooltip="$t('dashboard.refresh')" @click="send" />
      </template>
    </AppPageHeader>

    <VCard border rounded="lg" class="flex-none">
      <VCardText class="grid gap-3 p-4 sm:grid-cols-2 lg:grid-cols-5">
        <VSelect
          v-model="action"
          :items="actionItems"
          :label="$t('audit.action')"
          variant="outlined"
          density="compact"
          hide-details
        />
        <VTextField
          v-model="keyword"
          :label="$t('audit.keyword')"
          :placeholder="$t('audit.keyword.placeholder')"
          prepend-inner-icon="mdi-magnify"
          variant="outlined"
          density="compact"
          hide-details
          clearable
        />
        <VTextField
          v-model="fromDate"
          type="date"
          :label="$t('audit.from')"
          variant="outlined"
          density="compact"
          hide-details
        />
        <VTextField
          v-model="toDate"
          type="date"
          :label="$t('audit.to')"
          variant="outlined"
          density="compact"
          hide-details
        />
      </VCardText>
    </VCard>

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
        @click:row="(_event: unknown, row: { item: AuditLog }) => openDetail(row.item)"
      >
        <template #[`item.created_at`]="{ item }">
          <span class="tabular-nums">{{ formatTime(item.created_at) }}</span>
        </template>
        <template #[`item.actor_username`]="{ item }">{{ item.actor_username || '-' }}</template>
        <template #[`item.action`]="{ item }">
          <VChip size="small" variant="tonal" color="primary">{{ item.action }}</VChip>
        </template>
        <template #[`item.target`]="{ item }">
          <span class="text-body-medium">{{ formatTarget(item) }}</span>
        </template>
        <template #[`item.ip`]="{ item }">
          <span class="tabular-nums">{{ item.ip || '-' }}</span>
        </template>
        <template #[`item.country`]="{ item }">
          <span>{{ item.country || $t('dashboard.chart.unknown') }}</span>
        </template>
        <template #[`item.actions`]="{ item }">
          <div class="flex items-center justify-end gap-1">
            <AppIconBtn icon="mdi-code-json" :tooltip="$t('audit.detail')" @click.stop="openDetail(item)" />
          </div>
        </template>
      </VDataTableServer>
    </VCard>

    <AppModal v-model="detailOpen" :title="$t('audit.detail.title')" icon="mdi-code-json" no-footer>
      <div class="flex flex-col gap-3">
        <div class="flex flex-col divide-y divide-on-surface/10">
          <div class="flex items-start justify-between gap-4 py-2">
            <span class="text-body-medium text-medium-emphasis">{{ $t('audit.time') }}</span>
            <span class="text-body-medium font-weight-medium text-right">{{ formatTime(detailItem.created_at) }}</span>
          </div>
          <div class="flex items-start justify-between gap-4 py-2">
            <span class="text-body-medium text-medium-emphasis">{{ $t('audit.actor') }}</span>
            <span class="text-body-medium font-weight-medium text-right">{{ detailItem.actor_username || '-' }}</span>
          </div>
          <div class="flex items-start justify-between gap-4 py-2">
            <span class="text-body-medium text-medium-emphasis">{{ $t('audit.action') }}</span>
            <span class="text-body-medium font-weight-medium text-right">{{ detailItem.action }}</span>
          </div>
          <div class="flex items-start justify-between gap-4 py-2">
            <span class="text-body-medium text-medium-emphasis">{{ $t('audit.target') }}</span>
            <span class="text-body-medium font-weight-medium text-right">{{ formatTarget(detailItem) }}</span>
          </div>
          <div class="flex items-start justify-between gap-4 py-2">
            <span class="text-body-medium text-medium-emphasis">{{ $t('audit.ip') }}</span>
            <span class="text-body-medium font-weight-medium text-right">
              {{ detailItem.ip || '-' }}<template v-if="detailItem.country"> · {{ detailItem.country }}</template>
            </span>
          </div>
        </div>
        <div v-if="detailJSON" class="flex flex-col gap-1">
          <span class="text-body-medium text-medium-emphasis">{{ $t('audit.detail') }}</span>
          <pre class="max-h-[40vh] overflow-auto rounded-lg bg-surface-variant/50 p-3 text-body-small">{{
            detailJSON
          }}</pre>
        </div>
      </div>
    </AppModal>
  </ComCtl>
</template>
