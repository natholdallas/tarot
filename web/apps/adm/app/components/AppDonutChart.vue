<script setup lang="ts">
import { VisDonut, VisSingleContainer } from '@unovis/vue'
import { useTheme } from 'vuetify'

type Item = { label: string; value: number }

const props = defineProps<{ items: Item[] }>()

const theme = useTheme()
const palette = computed<string[]>(() => {
  const c = (theme.current.value?.colors ?? {}) as unknown as Record<string, string>
  const out: string[] = []
  for (const key of ['primary', 'info', 'success', 'warning', 'error', 'secondary']) {
    const value = c[key]
    if (value) out.push(value)
  }
  return out.length ? out : ['#C0562B', '#2E6F95', '#4F7A3A', '#B07A1E', '#B3473F']
})
const value = (d: Item) => d.value
const color = (d: Item, i: number) => palette.value[i % palette.value.length] ?? '#888888'
const total = computed(() => props.items.reduce((sum, item) => sum + item.value, 0))

function pct(v: number): number {
  return total.value ? Math.round((v / total.value) * 100) : 0
}
</script>

<template>
  <div class="flex flex-col items-center gap-3">
    <VisSingleContainer :data="props.items" :height="200">
      <VisDonut :value="value" :color="color" :arc-width="36" :pad-angle="0.02" :corner-radius="4" />
    </VisSingleContainer>
    <ul class="w-full space-y-1.5">
      <li v-for="(item, i) in props.items" :key="item.label" class="flex items-center gap-2 text-body-small">
        <span class="size-2.5 shrink-0 rounded-full" :style="{ background: color(item, i) }" />
        <span class="min-w-0 flex-1 truncate">{{ item.label }}</span>
        <span class="shrink-0 tabular-nums text-medium-emphasis">{{ item.value }} · {{ pct(item.value) }}%</span>
      </li>
    </ul>
  </div>
</template>
