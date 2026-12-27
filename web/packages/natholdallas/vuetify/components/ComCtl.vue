<script setup lang="ts">
import isArray from 'lodash/isArray'
import { computed } from 'vue'

defineOptions({
  inheritAttrs: false,
})
const props = defineProps<{
  scroll?: boolean
  loading?: boolean | boolean[]
}>()

const isLoading = computed(() =>
  isArray(props.loading) ? props.loading.some((x) => x) : props.loading,
)
</script>

<template>
  <div :class="[scroll ? 'overflow-auto' : undefined, 'size-full min-h-0 flex flex-col relative']">
    <VProgressLinear
      :active="isLoading"
      :indeterminate="isLoading"
      class="absolute inset-x-0 top-0 z-10"
    />
    <div :class="[$attrs.class, scroll ? undefined : 'min-h-0 flex-1']">
      <slot></slot>
    </div>
    <slot name="modals"></slot>
    <slot name="drawers"></slot>
  </div>
</template>
