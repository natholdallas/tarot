<script setup lang="ts">
import type { ProfileIn } from '@sdk/client/adm'

defineProps<{
  loading: boolean
  submitText?: string
}>()
defineEmits<{
  (e: 'submit'): void
}>()

const model = defineModel<ProfileIn>({ required: true })

const usernameRules = computed(() => [
  (value: string) => !!value?.trim() || $t('va.required'),
  (value: string) => value?.trim().length >= 4 || $t('va.min', { v: 4 }),
  (value: string) => value?.trim().length <= 50 || $t('va.max', { v: 50 }),
])
</script>

<template>
  <AppForm :loading="loading" :submit-text="submitText" @submit="$emit('submit')">
    <VTextField
      v-model="model.username"
      autocomplete="username"
      :label="$t('settings.username')"
      :rules="usernameRules"
      maxlength="50"
      variant="outlined"
      density="comfortable"
      hide-details="auto"
    />
  </AppForm>
</template>
