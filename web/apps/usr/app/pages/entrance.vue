<script setup lang="ts">
import { api } from '@sdk/client/usr'
import type { TelegramAuth } from '@sdk/client/usr'
import AuthShell from '~/components/auth/AuthShell.vue'
import { LoginForm } from '~/lib/forms'
import type { LoginPayload } from '~/lib/forms'

definePageMeta({
  name: 'entrance',
  layout: 'minimal',
})

const auth = useAuthStore()
const app = useAppStore()
app.$load()
const isTauri = useIsTauri()
const form = ref(inst(LoginForm))

const { loading: signing, send: signIn } = useRequest(
  (payload: LoginPayload) =>
    payload.kind === 'password'
      ? api.auth.signIn({ account: payload.account, password: payload.password })
      : api.auth.loginByCode({
          channel: payload.channel,
          target: payload.target,
          code: payload.code,
        }),
  { immediate: false },
).onSuccess(auth.$signIn)

const google = computed(() => app.cfg.oauth?.google)
const github = computed(() => app.cfg.oauth?.github)
const telegram = computed(() => app.cfg.oauth?.telegram)

function signInOAuth(provider: 'google' | 'github') {
  const url = app.oauthAuthURL(provider, 'login')
  if (url) window.location.href = url
}

const { send: signInTelegram } = useRequest((d: TelegramAuth) => api.auth.signInTelegram(d), {
  immediate: false,
}).onSuccess(auth.$signIn)

function onTgAuth(d: TelegramAuth | null) {
  if (d) signInTelegram(d)
}
</script>

<template>
  <AuthShell :title="$t('sign.in')" :description="$t('sign.in.desc')">
    <FormLogin v-model="form" :loading="signing" @submit="signIn" />

    <div class="mt-4 text-center text-sm text-muted-foreground">
      {{ $t('sign.in.register.prompt') }}
      <UiButton variant="link" type="button" class="h-auto px-1 py-0" @click="navigateTo({ name: 'register' })">
        {{ $t('sign.in.register.action') }}
      </UiButton>
    </div>

    <template v-if="!isTauri && (google?.enabled || github?.enabled || telegram?.enabled)">
      <div class="my-5 flex items-center gap-3">
        <UiSeparator class="flex-1" />
        <span class="text-xs text-muted-foreground">{{ $t('oauth.divider') }}</span>
        <UiSeparator class="flex-1" />
      </div>

      <div class="flex flex-col gap-2">
        <UiButton v-if="google?.enabled" variant="outline" type="button" class="w-full" @click="signInOAuth('google')">
          <svg viewBox="0 0 24 24" class="size-4" aria-hidden="true">
            <path
              fill="#4285F4"
              d="M23.52 12.27c0-.79-.07-1.54-.2-2.27H12v4.51h6.47a5.53 5.53 0 0 1-2.4 3.63v3h3.88c2.27-2.09 3.57-5.17 3.57-8.87z"
            />
            <path
              fill="#34A853"
              d="M12 24c3.24 0 5.96-1.07 7.95-2.91l-3.88-3c-1.07.72-2.45 1.15-4.07 1.15-3.13 0-5.78-2.11-6.73-4.96H1.27v3.09A12 12 0 0 0 12 24z"
            />
            <path
              fill="#FBBC05"
              d="M5.27 14.28A7.2 7.2 0 0 1 4.9 12c0-.79.14-1.56.37-2.28V6.63H1.27A12 12 0 0 0 0 12c0 1.94.46 3.77 1.27 5.37l4-3.09z"
            />
            <path
              fill="#EA4335"
              d="M12 4.77c1.76 0 3.34.61 4.58 1.8l3.44-3.44C17.95 1.19 15.24 0 12 0A12 12 0 0 0 1.27 6.63l4 3.09C6.22 6.88 8.87 4.77 12 4.77z"
            />
          </svg>
          {{ $t('sign.in.google') }}
        </UiButton>
        <UiButton v-if="github?.enabled" variant="outline" type="button" class="w-full" @click="signInOAuth('github')">
          <svg viewBox="0 0 24 24" class="size-4" fill="currentColor" aria-hidden="true">
            <path
              d="M12 .5C5.73.5.5 5.73.5 12a11.5 11.5 0 0 0 7.86 10.92c.58.1.79-.25.79-.56v-2c-3.2.7-3.88-1.37-3.88-1.37-.53-1.34-1.29-1.7-1.29-1.7-1.05-.72.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.77 2.7 1.26 3.36.96.1-.75.4-1.26.73-1.55-2.55-.29-5.24-1.28-5.24-5.68 0-1.26.45-2.29 1.19-3.1-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.18 1.18a11 11 0 0 1 5.8 0c2.2-1.49 3.17-1.18 3.17-1.18.63 1.59.23 2.76.11 3.05.74.81 1.19 1.84 1.19 3.1 0 4.41-2.69 5.38-5.25 5.67.41.36.78 1.06.78 2.14v3.17c0 .31.21.67.8.56A11.5 11.5 0 0 0 23.5 12C23.5 5.73 18.27.5 12 .5z"
            />
          </svg>
          {{ $t('sign.in.github') }}
        </UiButton>
        <div v-if="telegram?.enabled" class="flex min-h-10 items-center justify-center">
          <OauthTelegramLogin v-if="telegram.botUsername" :bot-username="telegram.botUsername" @auth="onTgAuth" />
        </div>
      </div>
    </template>
  </AuthShell>
</template>
