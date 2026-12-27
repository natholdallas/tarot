<script setup lang="ts">
const props = withDefaults(
  defineProps<{
    title: string
    subtitle?: string
    icon?: string
    loading?: boolean
    empty?: boolean
  }>(),
  { subtitle: '', icon: '', loading: false, empty: false },
)
</script>

<template>
  <VCard border rounded="lg" class="flex flex-col overflow-hidden">
    <div class="flex items-center gap-2 px-4 pt-4">
      <div v-if="props.icon" class="grid size-8 shrink-0 place-items-center rounded-lg bg-primary/10 text-primary">
        <VIcon :icon="props.icon" size="18" />
      </div>
      <div class="min-w-0 flex-1">
        <p class="text-body-medium font-weight-bold text-truncate">{{ props.title }}</p>
        <p v-if="props.subtitle" class="text-body-small text-medium-emphasis">{{ props.subtitle }}</p>
      </div>
    </div>
    <div class="min-h-[220px] flex-1 p-3">
      <div v-if="props.loading" class="flex h-full min-h-[200px] items-center justify-center">
        <VProgressCircular indeterminate color="primary" size="32" />
      </div>
      <div
        v-else-if="props.empty"
        class="flex h-full min-h-[200px] flex-col items-center justify-center gap-1 text-medium-emphasis"
      >
        <VIcon icon="mdi-chart-line-variant" size="32" />
        <span class="text-body-small">{{ $t('dashboard.chart.empty') }}</span>
      </div>
      <slot v-else />
    </div>
  </VCard>
</template>
