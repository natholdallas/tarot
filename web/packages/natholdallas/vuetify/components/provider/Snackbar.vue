<script setup lang="ts">
import { onMounted } from 'vue'
import { advanceSnackbar, snackbar } from '../../composables/snackbar'

// A layout switch can unmount the provider mid-transition, so the `after-leave`
// that would advance the queue never fires. Resume only the stalled case: when
// a toast is still open, VSnackbar starts its own timer on mount.
onMounted(() => {
  if (!snackbar.show) advanceSnackbar()
})
</script>

<template>
  <VSnackbar
    v-model="snackbar.show"
    :timeout="snackbar.timeout"
    location="bottom"
    @after-leave="advanceSnackbar"
  >
    {{ snackbar.message }}
    <template #actions>
      <VBtn variant="flat" @click="snackbar.show = false" :color="snackbar.color" :text="$t('close')" />
    </template>
  </VSnackbar>
</template>
