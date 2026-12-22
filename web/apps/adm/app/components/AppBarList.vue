<script setup lang="ts">
type Item = { label: string; value: number }

const props = defineProps<{ items: Item[] }>()

const max = computed(() => Math.max(1, ...props.items.map((i) => i.value)))
function width(v: number): string {
  return `${Math.max(2, Math.round((v / max.value) * 100))}%`
}
</script>

<template>
  <ul class="flex flex-col gap-3 py-1">
    <li v-for="item in props.items" :key="item.label" class="flex flex-col gap-1">
      <div class="flex items-center justify-between gap-3 text-body-small">
        <span class="min-w-0 flex-1 truncate">{{ item.label }}</span>
        <span class="shrink-0 tabular-nums text-medium-emphasis">{{ item.value.toLocaleString() }}</span>
      </div>
      <div class="h-2 w-full overflow-hidden rounded-full bg-on-surface/10">
        <div class="h-full rounded-full bg-primary transition-[width]" :style="{ width: width(item.value) }" />
      </div>
    </li>
  </ul>
</template>
