<script setup lang="ts">
import type { AuthIn } from '@sdk/client/adm'

defineProps<{
  loading: boolean
  submitText?: string
  readonly?: boolean
}>()
defineEmits<{
  (e: 'submit'): void
}>()

const model = defineModel<AuthIn>({ required: true })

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
      autocomplete="username"
      :counter="50"
      maxlength="50"
      persistent-counter
      :clearable="false"
      :label="$t('user.username')"
      :rules="usernameRules"
    />
    <AppPasswordField
      v-model="model.password"
      autocomplete="current-password"
      :label="$t('user.password')"
      :rules="passwordRules"
    />
  </AppForm>
</template>
