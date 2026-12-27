<script setup lang="ts">
import { useDayjs } from '#dayjs'

type InfoRecord = {
  id?: number | null
  tarot_no?: number | null
  username?: string | null
  nickname?: string | null
  email?: string | null
  phone?: string | null
  bio?: string | null
  birthday?: string | null
  is_banned?: boolean | null
  ban_reason?: string | null
  banned_at?: string | null
  avatar?: string | null
  created_at?: string | null
  updated_at?: string | null
  [key: string]: unknown
}

const props = defineProps<{ info?: InfoRecord }>()

const { t } = useI18n()
const app = useAppStore()
const day = useDayjs()
const SITE_TZ = 'Asia/Shanghai'

function formatTime(value?: string | null): string {
  if (!value) return '—'
  return day(value).tz(SITE_TZ).format('YYYY-MM-DD HH:mm:ss')
}

function text(value: unknown): string {
  if (value === undefined || value === null || value === '') return '—'
  return String(value)
}

const isUser = computed(() => !!props.info && ('tarot_no' in props.info || 'is_banned' in props.info))

const rows = computed(() => {
  const info = props.info ?? {}
  if (isUser.value) {
    return [
      { label: t('model.id'), value: text(info.id) },
      { label: t('record.tarot_no'), value: text(info.tarot_no) },
      { label: t('user.username'), value: text(info.username) },
      { label: t('record.nickname'), value: text(info.nickname) },
      { label: t('record.email'), value: text(info.email) },
      { label: t('record.phone'), value: text(info.phone) },
      { label: t('record.bio'), value: text(info.bio) },
      { label: t('record.birthday'), value: text(info.birthday) },
      {
        label: t('record.is_banned'),
        value: info.is_banned ? t('user.status.banned') : t('user.status.normal'),
      },
      { label: t('ban.reason.label'), value: text(info.ban_reason) },
      { label: t('bans.banned.at'), value: formatTime(info.banned_at) },
      { label: t('model.createdat'), value: formatTime(info.created_at) },
      { label: t('model.updatedat'), value: formatTime(info.updated_at) },
    ]
  }
  return [
    { label: t('model.id'), value: text(info.id) },
    { label: t('user.username'), value: text(info.username) },
    { label: t('avatar'), value: '', image: info.avatar ? app.mediaUrl(info.avatar) : '' },
    { label: t('model.createdat'), value: formatTime(info.created_at) },
    { label: t('model.updatedat'), value: formatTime(info.updated_at) },
  ]
})
</script>

<template>
  <div class="flex flex-col divide-y divide-on-surface/10">
    <div v-for="row in rows" :key="row.label" class="flex items-center justify-between gap-4 py-2.5">
      <span class="text-body-medium text-medium-emphasis">{{ row.label }}</span>
      <template v-if="'image' in row && row.image">
        <VxImg :src="row.image" class="size-10 shrink-0 rounded-lg" cover />
      </template>
      <span v-else class="text-body-medium font-weight-medium text-right">{{ row.value || '—' }}</span>
    </div>
  </div>
</template>
