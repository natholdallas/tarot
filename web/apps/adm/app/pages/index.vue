<script setup lang="ts">
import { StatGeo, StatSeries, Stats, api } from '@sdk/client/adm'

definePageMeta({
  name: 'index',
})

const { t, locale } = useI18n()

const {
  loading: statsLoading,
  data: stats,
  send: sendStats,
} = useRequest(api.stat.get, {
  initialData: inst(Stats),
})

const {
  loading: seriesLoading,
  data: series,
  send: sendSeries,
} = useRequest(() => api.stat.getStatSeries({ days: 30 }), {
  initialData: inst(StatSeries),
})

const {
  loading: geoLoading,
  data: geo,
  send: sendGeo,
} = useRequest(() => api.stat.getStatGeo({ days: 30, limit: 10 }), {
  initialData: inst(StatGeo),
})

const chartLoading = computed(() => seriesLoading.value || geoLoading.value)

function refresh() {
  sendStats()
  sendSeries()
  sendGeo()
}

useInterval(refresh, 30_000)

const userPoints = computed(() => (series.value.points ?? []).map((p) => ({ date: p.date, value: p.users })))
const messagePoints = computed(() => (series.value.points ?? []).map((p) => ({ date: p.date, value: p.messages })))
const postPoints = computed(() => (series.value.points ?? []).map((p) => ({ date: p.date, value: p.posts })))
const loginPoints = computed(() => (series.value.points ?? []).map((p) => ({ date: p.date, value: p.logins })))

function countryName(code: string): string {
  if (!code) return t('dashboard.chart.unknown')
  try {
    const names = new Intl.DisplayNames([locale.value], { type: 'region' })
    return names.of(code) || code
  } catch {
    return code
  }
}

const countryItems = computed(() =>
  (geo.value.countries ?? []).map((c) => ({ label: countryName(c.country), value: c.count })),
)
const ipItems = computed(() =>
  (geo.value.ips ?? []).map((i) => ({
    label: i.country ? `${i.ip} · ${countryName(i.country)}` : i.ip,
    value: i.count,
  })),
)

const quickLinks = [
  { to: '/user', icon: 'mdi-account-group', title: 'dashboard.quick.users', desc: 'dashboard.quick.users.desc' },
  { to: '/bans', icon: 'mdi-account-cancel', title: 'urls.bans', desc: 'bans.desc' },
  { to: '/audit', icon: 'mdi-clipboard-text-clock', title: 'urls.audit', desc: 'audit.desc' },
  { to: '/media', icon: 'mdi-image-multiple', title: 'dashboard.quick.media', desc: 'dashboard.quick.media.desc' },
]
</script>

<template>
  <ComCtl :loading="statsLoading" class="flex w-full flex-col gap-6 p-2 lg:p-3" scroll>
    <AppPageHeader icon="mdi-view-dashboard" :title="$t('dashboard.title')" :description="$t('dashboard.desc')">
      <template #actions>
        <VChip color="success" variant="tonal" prepend-icon="mdi-circle">{{ $t('dashboard.live') }}</VChip>
        <AppIconBtn icon="mdi-refresh" :tooltip="$t('dashboard.refresh')" @click="refresh" />
      </template>
    </AppPageHeader>

    <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
      <AppStatCard
        icon="mdi-shield-account"
        :value="stats.admins"
        :label="$t('dashboard.total.admins')"
        tone="primary"
      />
      <AppStatCard icon="mdi-account-group" :value="stats.users" :label="$t('dashboard.total.users')" tone="info" />
      <AppStatCard
        icon="mdi-account-cancel"
        :value="stats.bannedUsers"
        :label="$t('dashboard.total.banned')"
        tone="error"
      />
      <AppStatCard
        icon="mdi-account-plus"
        :value="stats.newUsersToday"
        :label="$t('dashboard.today.new.users')"
        tone="success"
      />
      <AppStatCard
        icon="mdi-message-text"
        :value="stats.messagesToday"
        :label="$t('dashboard.today.messages')"
        tone="primary"
      />
      <AppStatCard
        icon="mdi-post-outline"
        :value="stats.postsToday"
        :label="$t('dashboard.today.posts')"
        tone="warning"
      />
    </div>

    <div class="grid gap-4 md:grid-cols-2">
      <AppChartCard
        icon="mdi-account-plus"
        :title="$t('dashboard.chart.users')"
        :subtitle="$t('dashboard.chart.days', { n: 30 })"
        :loading="chartLoading"
        :empty="!userPoints.length"
      >
        <AppTrendChart :points="userPoints" tone="info" />
      </AppChartCard>
      <AppChartCard
        icon="mdi-message-text"
        :title="$t('dashboard.chart.messages')"
        :subtitle="$t('dashboard.chart.days', { n: 30 })"
        :loading="chartLoading"
        :empty="!messagePoints.length"
      >
        <AppTrendChart :points="messagePoints" tone="primary" />
      </AppChartCard>
      <AppChartCard
        icon="mdi-post-outline"
        :title="$t('dashboard.chart.posts')"
        :subtitle="$t('dashboard.chart.days', { n: 30 })"
        :loading="chartLoading"
        :empty="!postPoints.length"
      >
        <AppTrendChart :points="postPoints" tone="warning" />
      </AppChartCard>
      <AppChartCard
        icon="mdi-login"
        :title="$t('dashboard.chart.logins')"
        :subtitle="$t('dashboard.chart.days', { n: 30 })"
        :loading="chartLoading"
        :empty="!loginPoints.length"
      >
        <AppTrendChart :points="loginPoints" tone="success" />
      </AppChartCard>
      <AppChartCard
        icon="mdi-earth"
        :title="$t('dashboard.chart.countries')"
        :subtitle="$t('dashboard.chart.days', { n: 30 })"
        :loading="chartLoading"
        :empty="!countryItems.length"
      >
        <AppDonutChart :items="countryItems" />
      </AppChartCard>
      <AppChartCard
        icon="mdi-ip-network-outline"
        :title="$t('dashboard.chart.ips')"
        :subtitle="$t('dashboard.chart.days', { n: 30 })"
        :loading="chartLoading"
        :empty="!ipItems.length"
      >
        <AppBarList :items="ipItems" />
      </AppChartCard>
    </div>

    <div class="flex flex-col gap-3">
      <h2 class="text-body-large font-weight-bold">{{ $t('dashboard.quick') }}</h2>
      <div class="grid gap-4 sm:grid-cols-2">
        <NuxtLink v-for="link in quickLinks" :key="link.to" :to="link.to" class="block">
          <VCard border rounded="lg" class="h-full transition hover:border-primary/40">
            <VCardText class="flex items-center gap-4 p-5">
              <div class="grid size-10 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary">
                <VIcon :icon="link.icon" size="22" />
              </div>
              <div class="min-w-0 flex-1">
                <p class="text-body-medium font-weight-bold text-truncate">{{ $t(link.title) }}</p>
                <p class="text-body-small text-medium-emphasis">{{ $t(link.desc) }}</p>
              </div>
              <VIcon icon="mdi-chevron-right" size="20" class="text-medium-emphasis" />
            </VCardText>
          </VCard>
        </NuxtLink>
      </div>
    </div>
  </ComCtl>
</template>
