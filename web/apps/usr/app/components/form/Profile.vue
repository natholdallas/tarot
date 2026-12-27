<script setup lang="ts">
import { toTypedSchema } from '@vee-validate/zod'
import z from 'zod'
import type { ProfileIn } from '@sdk/client/usr'

defineProps<{
  text?: string
  loading: boolean
}>()
defineEmits<{
  (e: 'submit'): void
}>()

const model = defineModel<ProfileIn>({ required: true })
const schema = computed(() =>
  toTypedSchema(
    z.object({
      username: z
        .string({ message: $t('va.required') })
        .trim()
        .min(4, { message: $t('va.min', { v: 4 }) })
        .max(50, { message: $t('va.max', { v: 50 }) })
        .refine((value) => !value.includes('@') && !/^\+?\d{6,15}$/.test(value.replace(/[\s\-()]/g, '')), {
          message: $t('va.username'),
        }),
      nickname: z
        .string()
        .max(50, { message: $t('va.max', { v: 50 }) })
        .optional(),
      birthday: z.string().max(10).optional(),
      bio: z
        .string()
        .max(512, { message: $t('va.max', { v: 512 }) })
        .optional(),
    }),
  ),
)
</script>

<template>
  <UixForm :loading="loading" :text="text" :schema="schema" :model="model" @submit="$emit('submit')">
    <UixFieldText v-model="model.username" name="username" :label="$t('user.username')" maxlength="50" />
    <UixFieldText v-model="model.nickname" name="nickname" :label="$t('user.nickname')" maxlength="50" />
    <UixFieldText v-model="model.birthday" name="birthday" :label="$t('user.birthday')" type="date" />
    <UixFieldTextarea v-model="model.bio" name="bio" :label="$t('user.bio')" />
  </UixForm>
</template>
