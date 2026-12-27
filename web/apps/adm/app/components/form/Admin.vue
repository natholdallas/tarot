<script setup lang="ts">
import type { AdminIn } from '@sdk/client/adm'

withDefaults(
  defineProps<{
    loading: boolean
    submitText?: string
    readonly?: boolean
    showPassword?: boolean
  }>(),
  { submitText: '', readonly: false, showPassword: true },
)
defineEmits<{
  (e: 'submit'): void
}>()

const model = defineModel<AdminIn>({ required: true })

const usernameRules = computed(() => [
  (value: string) => !!value?.trim() || $t('va.required'),
  (value: string) => value?.trim().length >= 4 || $t('va.min', { v: 4 }),
  (value: string) => value?.trim().length <= 50 || $t('va.max', { v: 50 }),
])
const passwordRules = computed(() => [
  (value: string) => !!value || $t('va.required'),
  (value: string) => value.length >= 4 || $t('va.min', { v: 4 }),
  (value: string) => value.length <= 72 || $t('va.max', { v: 72 }),
])
</script>

<template>
  <AppForm :loading="loading" :readonly="readonly" :submit-text="submitText" @submit="$emit('submit')">
    <VTextField
      v-model="model.username"
      autocomplete="off"
      :label="$t('admin.username')"
      :rules="usernameRules"
      maxlength="50"
      variant="outlined"
      density="comfortable"
      hide-details="auto"
    />
    <!-- Updates never change the password; it is reset through its own action. -->
    <AppPasswordField
      v-if="showPassword"
      v-model="model.password"
      autocomplete="new-password"
      :label="$t('admin.password')"
      :rules="passwordRules"
    />
  </AppForm>
</template>
