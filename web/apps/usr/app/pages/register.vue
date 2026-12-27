<script setup lang="ts">
import { api } from '@sdk/client/usr'
import AuthShell from '~/components/auth/AuthShell.vue'
import { RegisterDraft } from '~/lib/forms'

definePageMeta({
  name: 'register',
  layout: 'minimal',
})

const auth = useAuthStore()
const form = ref(inst(RegisterDraft))

const { loading, send } = useRequest(
  () =>
    api.auth.signUp({
      username: form.value.username.trim(),
      password: form.value.password,
      nickname: '',
      email: form.value.email.trim(),
      emailCode: form.value.email.trim() ? form.value.emailCode.trim() : '',
      phone: form.value.phone.trim(),
      phoneCode: form.value.phone.trim() ? form.value.phoneCode.trim() : '',
    }),
  { immediate: false },
).onSuccess(auth.$signIn)
</script>

<template>
  <AuthShell :title="$t('sign.up')" :description="$t('sign.up.hint')">
    <FormRegister v-model="form" :loading="loading" @submit="send" />

    <div class="mt-4 text-center text-sm text-muted-foreground">
      {{ $t('sign.up.login.prompt') }}
      <UiButton variant="link" type="button" class="h-auto px-1 py-0" @click="navigateTo({ name: 'entrance' })">
        {{ $t('sign.up.login.action') }}
      </UiButton>
    </div>
  </AuthShell>
</template>
