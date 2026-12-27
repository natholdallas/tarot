<script setup lang="ts">
import {
  ArrowLeftRight,
  Cake,
  CalendarDays,
  GitBranch,
  Hash,
  KeyRound,
  Languages,
  Lock,
  LogOut,
  Mail,
  Palette,
  Pencil,
  Phone,
  Send,
  ShieldCheck,
  SunMoon,
  Type,
  UserRound,
} from '@lucide/vue'
import { toast } from 'vue-sonner'
import { locales } from '~/lib/locale'
import { ResetPasswordForm } from '~/lib/forms'
import { api, ProfileIn } from '@sdk/client/usr'
import type { TelegramAuth } from '@sdk/client/usr'

definePageMeta({
  name: 'settings',
})

const app = useAppStore()
const auth = useAuthStore()
const user = useUserStore()
app.$load()
user.$load()
const isTauri = useIsTauri()
const fontSupported = typeof CSS === 'undefined' || CSS.supports('font-family', 'serif')
const { profile, loading: finding } = storeToRefs(user)
const { locale, t } = useI18n()

type Section = 'profile' | 'privacy' | 'appearance'
const section = ref<Section>('profile')
const tabs = [
  { value: 'profile' as const, label: 'settings.tab.profile', icon: UserRound },
  { value: 'privacy' as const, label: 'settings.tab.privacy', icon: ShieldCheck },
  { value: 'appearance' as const, label: 'settings.tab.appearance', icon: Palette },
]

// Username dialog. Seed on open, never on store change, so a background
// profile refresh cannot overwrite typing.
const editOpen = ref(false)
const usrForm = ref(inst(ProfileIn, { username: '' }))

function openEdit() {
  usrForm.value = inst(ProfileIn, {
    username: profile.value.username || '',
    nickname: profile.value.nickname || '',
    birthday: profile.value.birthday || '',
    bio: profile.value.bio || '',
  })
  editOpen.value = true
}

const { loading: savingUsr, send: saveUsr } = useRequest(
  () =>
    api.profile.update({
      username: usrForm.value.username,
      nickname: usrForm.value.nickname || '',
      birthday: usrForm.value.birthday || '',
      bio: usrForm.value.bio || '',
    }),
  {
    immediate: false,
  },
).onSuccess(() => {
  editOpen.value = false
  user.$load(true)
  toast.success(t('settings.saved'))
})

const pwdOpen = ref(false)
const pwdForm = ref(inst(ResetPasswordForm))

function openPwd() {
  pwdForm.value = inst(ResetPasswordForm)
  pwdOpen.value = true
}

// `confirm` is a client-only form field: send only the two server-known keys.
const { loading: savingPwd, send: savePwd } = useRequest(
  () => api.profile.resetPassword({ old: pwdForm.value.old, new: pwdForm.value.new }),
  { immediate: false },
).onSuccess(async () => {
  pwdOpen.value = false
  rst(pwdForm.value, ResetPasswordForm)
  // The backend revoked every refresh token, so this session is already dead:
  // sign out now instead of failing on the next API call.
  await auth.$signOut()
})

const joined = computed(() => {
  const d = new Date(profile.value.created_at)
  return Number.isNaN(d.getTime())
    ? '—'
    : d.toLocaleDateString(locale.value, { year: 'numeric', month: 'long', day: 'numeric' })
})

const birthdayText = computed(() => {
  if (!profile.value.birthday) return ''
  const d = new Date(`${profile.value.birthday}T00:00:00`)
  return Number.isNaN(d.getTime())
    ? profile.value.birthday
    : d.toLocaleDateString(locale.value, { year: 'numeric', month: 'long', day: 'numeric' })
})

// ---- email / phone binding ----
const bindEmailOpen = ref(false)
const bindEmailForm = reactive({ email: '', code: '' })

function openBindEmail() {
  bindEmailForm.email = ''
  bindEmailForm.code = ''
  bindEmailOpen.value = true
}

const { loading: bindingEmail, send: submitBindEmail } = useRequest(
  () => api.profile.bindEmail({ email: bindEmailForm.email.trim(), code: bindEmailForm.code.trim() }),
  { immediate: false },
).onSuccess(() => {
  bindEmailOpen.value = false
  user.$load(true)
  toast.success(t('settings.bound'))
})

const bindPhoneOpen = ref(false)
const bindPhoneForm = reactive({ phone: '', code: '' })

function openBindPhone() {
  bindPhoneForm.phone = ''
  bindPhoneForm.code = ''
  bindPhoneOpen.value = true
}

const { loading: bindingPhone, send: submitBindPhone } = useRequest(
  () => api.profile.bindPhone({ phone: bindPhoneForm.phone.trim(), code: bindPhoneForm.code.trim() }),
  { immediate: false },
).onSuccess(() => {
  bindPhoneOpen.value = false
  user.$load(true)
  toast.success(t('settings.bound'))
})

// ---- third-party login binding ----
const google = computed(() => app.cfg.oauth?.google)
const github = computed(() => app.cfg.oauth?.github)
const telegram = computed(() => app.cfg.oauth?.telegram)
const boundGoogle = computed(() => !!profile.value.googleEmail)
// GitHub always returns an avatar, so it is the reliable bound-state signal.
const boundGitHub = computed(
  () => !!profile.value.githubAvatar || !!profile.value.githubName || !!profile.value.githubEmail,
)
const boundTelegram = computed(() => !!profile.value.telegramName)

function bindOAuth(provider: 'google' | 'github') {
  const url = app.oauthAuthURL(provider, 'bind')
  if (url) window.location.href = url
}

const { loading: bindingTg, send: bindTelegram } = useRequest((d: TelegramAuth) => api.profile.bindTelegram(d), {
  immediate: false,
}).onSuccess(() => {
  user.$load(true)
})

function onTgAuth(d: TelegramAuth | null) {
  if (d) bindTelegram(d)
}

const { loading: unbinding, send: unbind } = useRequest((platform: string) => api.profile.unbindPlatform(platform), {
  immediate: false,
}).onSuccess(() => {
  user.$load(true)
})

const signOutOpen = ref(false)
const signingOut = ref(false)

async function signOut() {
  signingOut.value = true
  try {
    await auth.$signOut()
  } finally {
    signingOut.value = false
    signOutOpen.value = false
  }
}
</script>

<template>
  <ComCtl :loading="finding" scroll class="p-4 md:p-6">
    <div class="mx-auto flex w-full max-w-2xl flex-col gap-6">
      <div class="space-y-1">
        <h1 class="text-2xl font-semibold tracking-tight">{{ $t('settings') }}</h1>
        <p class="text-sm text-muted-foreground">{{ $t('settings.desc') }}</p>
      </div>

      <UiTabs v-model="section" class="gap-4">
        <UiTabsList class="flex h-auto w-full justify-start gap-1 rounded-lg bg-muted/60 p-1">
          <UiTabsTrigger
            v-for="tab in tabs"
            :key="tab.value"
            :value="tab.value"
            class="h-auto flex-1 justify-center gap-2 rounded-md px-3 py-1.5 text-sm font-medium"
          >
            <component :is="tab.icon" class="size-4 shrink-0" />{{ $t(tab.label) }}
          </UiTabsTrigger>
        </UiTabsList>

        <UiTabsContent value="profile" class="flex flex-col gap-6">
          <section class="rounded-xl border bg-card p-4">
            <div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:gap-5">
              <ProfileAvatarUpload v-model="profile.avatar" class="shrink-0" />
              <div class="min-w-0 flex-1">
                <p class="truncate text-lg font-semibold tracking-tight">
                  {{ profile.nickname || $t('settings.no.nickname') }}
                </p>
                <p class="mt-0.5 font-mono text-xs text-muted-foreground">
                  @{{ profile.username || '—' }} · {{ $t('user.tarotNo') }} {{ profile.tarotNo || '—' }}
                </p>
                <p class="mt-2 line-clamp-3 break-words text-sm text-muted-foreground">
                  {{ profile.bio || $t('settings.no.bio') }}
                </p>
              </div>
              <UiButton variant="outline" size="sm" class="self-start sm:self-center" @click="openEdit">
                <Pencil class="size-3.5" />{{ $t('settings.edit.profile') }}
              </UiButton>
            </div>
          </section>

          <section class="space-y-2">
            <div class="space-y-0.5 px-1">
              <h2 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
                {{ $t('settings.account') }}
              </h2>
              <p class="text-xs text-muted-foreground">{{ $t('settings.account.desc') }}</p>
            </div>
            <div class="divide-y overflow-hidden rounded-xl border bg-card">
              <div class="flex items-center gap-3 px-4 py-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <UserRound class="size-4" />
                </span>
                <div class="min-w-0 flex-1">
                  <p class="text-xs text-muted-foreground">{{ $t('user.username') }}</p>
                  <p class="truncate text-sm font-medium">{{ profile.username || $t('settings.no.username') }}</p>
                </div>
                <UiButton variant="ghost" size="sm" @click="openEdit">
                  <Pencil class="size-3.5" />{{ $t('update') }}
                </UiButton>
              </div>
              <div class="flex items-center gap-3 px-4 py-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <UserRound class="size-4" />
                </span>
                <div class="min-w-0 flex-1">
                  <p class="text-xs text-muted-foreground">{{ $t('user.nickname') }}</p>
                  <p class="truncate text-sm font-medium">{{ profile.nickname || $t('settings.no.nickname') }}</p>
                </div>
              </div>
              <div class="flex items-center gap-3 px-4 py-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <UserRound class="size-4" />
                </span>
                <div class="min-w-0 flex-1">
                  <p class="text-xs text-muted-foreground">{{ $t('user.bio') }}</p>
                  <p class="break-words text-sm">{{ profile.bio || $t('settings.no.bio') }}</p>
                </div>
              </div>
              <div class="flex items-center gap-3 px-4 py-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <Cake class="size-4" />
                </span>
                <div class="min-w-0 flex-1">
                  <p class="text-xs text-muted-foreground">{{ $t('user.birthday') }}</p>
                  <p class="truncate text-sm font-medium">{{ birthdayText || $t('settings.not.set') }}</p>
                </div>
              </div>
              <div class="flex items-center gap-3 px-4 py-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <Hash class="size-4" />
                </span>
                <div class="min-w-0 flex-1">
                  <p class="text-xs text-muted-foreground">{{ $t('user.tarotNo') }}</p>
                  <p class="truncate font-mono text-sm">{{ profile.tarotNo || '—' }}</p>
                </div>
              </div>
              <div class="flex items-center gap-3 px-4 py-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <CalendarDays class="size-4" />
                </span>
                <div class="min-w-0 flex-1">
                  <p class="text-xs text-muted-foreground">{{ $t('settings.joined') }}</p>
                  <p class="truncate text-sm font-medium">{{ joined }}</p>
                </div>
              </div>
            </div>
          </section>

          <section class="rounded-xl border bg-card">
            <div class="flex flex-wrap items-center gap-3 p-4">
              <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-destructive/10 text-destructive">
                <LogOut class="size-4" />
              </span>
              <div class="min-w-0 flex-1 space-y-0.5">
                <p class="text-sm font-medium">{{ $t('sign.out') }}</p>
                <p class="text-xs text-muted-foreground">{{ $t('sign.out.desc') }}</p>
              </div>
              <UiButton variant="destructive" size="sm" @click="signOutOpen = true">
                <LogOut class="size-3.5" />{{ $t('sign.out') }}
              </UiButton>
            </div>
          </section>
        </UiTabsContent>

        <UiTabsContent value="privacy" class="flex flex-col gap-6">
          <section class="space-y-2">
            <div class="space-y-0.5 px-1">
              <h2 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
                {{ $t('settings.binding') }}
              </h2>
              <p class="text-xs text-muted-foreground">{{ $t('settings.binding.desc') }}</p>
            </div>
            <div class="divide-y overflow-hidden rounded-xl border bg-card">
              <div class="flex flex-wrap items-center gap-3 px-4 py-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <Mail class="size-4" />
                </span>
                <div class="min-w-0 flex-1 space-y-0.5">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="text-sm font-medium">{{ $t('user.email') }}</span>
                    <UiBadge :variant="profile.email ? 'secondary' : 'outline'">
                      {{ profile.email ? $t('oauth.bound') : $t('settings.not.bound') }}
                    </UiBadge>
                  </div>
                  <p class="truncate text-xs text-muted-foreground">
                    {{ profile.email || $t('settings.email.hint') }}
                  </p>
                </div>
                <UiButton variant="outline" size="sm" @click="openBindEmail">
                  {{ profile.email ? $t('settings.change.email') : $t('settings.bind.email') }}
                </UiButton>
              </div>
              <div class="flex flex-wrap items-center gap-3 px-4 py-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <Phone class="size-4" />
                </span>
                <div class="min-w-0 flex-1 space-y-0.5">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="text-sm font-medium">{{ $t('user.phone') }}</span>
                    <UiBadge :variant="profile.phone ? 'secondary' : 'outline'">
                      {{ profile.phone ? $t('oauth.bound') : $t('settings.not.bound') }}
                    </UiBadge>
                  </div>
                  <p class="truncate text-xs text-muted-foreground">
                    {{ profile.phone || $t('settings.phone.hint') }}
                  </p>
                </div>
                <UiButton variant="outline" size="sm" @click="openBindPhone">
                  {{ profile.phone ? $t('settings.change.phone') : $t('settings.bind.phone') }}
                </UiButton>
              </div>
            </div>
          </section>

          <section class="rounded-xl border bg-card">
            <div class="flex flex-wrap items-center gap-3 p-4">
              <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                <KeyRound class="size-4" />
              </span>
              <div class="min-w-0 flex-1">
                <p class="text-sm font-medium">{{ $t('settings.password') }}</p>
                <p class="text-xs text-muted-foreground">{{ $t('settings.change.password.desc') }}</p>
              </div>
              <UiButton variant="outline" size="sm" @click="openPwd">
                <Lock class="size-3.5" />{{ $t('settings.change.password') }}
              </UiButton>
            </div>
          </section>

          <section v-if="!isTauri" class="space-y-2">
            <div class="space-y-0.5 px-1">
              <h2 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
                {{ $t('settings.oauth') }}
              </h2>
              <p class="text-xs text-muted-foreground">{{ $t('settings.oauth.desc') }}</p>
            </div>
            <div class="divide-y overflow-hidden rounded-xl border bg-card">
              <div v-if="google?.enabled" class="flex flex-wrap items-center gap-3 px-4 py-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <Mail class="size-4" />
                </span>
                <div class="min-w-0 flex-1 space-y-0.5">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="text-sm font-medium">{{ $t('oauth.google') }}</span>
                    <UiBadge :variant="boundGoogle ? 'secondary' : 'outline'">
                      {{ boundGoogle ? $t('oauth.bound') : $t('oauth.bind.desc') }}
                    </UiBadge>
                  </div>
                  <p class="truncate text-xs text-muted-foreground">
                    {{ boundGoogle ? profile.googleEmail || $t('settings.oauth.hint') : $t('settings.oauth.hint') }}
                  </p>
                </div>
                <UiButton
                  v-if="!boundGoogle"
                  variant="outline"
                  size="sm"
                  :disabled="bindingTg || unbinding"
                  @click="bindOAuth('google')"
                >
                  {{ $t('oauth.bind') }}
                </UiButton>
                <UiButton v-else variant="ghost" size="sm" :disabled="bindingTg || unbinding" @click="unbind('google')">
                  {{ $t('oauth.unbind') }}
                </UiButton>
              </div>

              <div v-if="github?.enabled" class="flex flex-wrap items-center gap-3 px-4 py-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <GitBranch class="size-4" />
                </span>
                <div class="min-w-0 flex-1 space-y-0.5">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="text-sm font-medium">{{ $t('oauth.github') }}</span>
                    <UiBadge :variant="boundGitHub ? 'secondary' : 'outline'">
                      {{ boundGitHub ? $t('oauth.bound') : $t('oauth.bind.desc') }}
                    </UiBadge>
                  </div>
                  <p class="truncate text-xs text-muted-foreground">
                    {{
                      boundGitHub
                        ? profile.githubName || profile.githubEmail || $t('settings.oauth.hint')
                        : $t('settings.oauth.hint')
                    }}
                  </p>
                </div>
                <UiButton
                  v-if="!boundGitHub"
                  variant="outline"
                  size="sm"
                  :disabled="bindingTg || unbinding"
                  @click="bindOAuth('github')"
                >
                  {{ $t('oauth.bind') }}
                </UiButton>
                <UiButton v-else variant="ghost" size="sm" :disabled="bindingTg || unbinding" @click="unbind('github')">
                  {{ $t('oauth.unbind') }}
                </UiButton>
              </div>

              <div v-if="telegram?.enabled" class="flex flex-wrap items-center gap-3 px-4 py-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <Send class="size-4" />
                </span>
                <div class="min-w-0 flex-1 space-y-0.5">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="text-sm font-medium">{{ $t('oauth.telegram') }}</span>
                    <UiBadge :variant="boundTelegram ? 'secondary' : 'outline'">
                      {{ boundTelegram ? $t('oauth.bound') : $t('oauth.bind.desc') }}
                    </UiBadge>
                  </div>
                  <p class="truncate text-xs text-muted-foreground">
                    {{ boundTelegram ? profile.telegramName || $t('settings.oauth.hint') : $t('settings.oauth.hint') }}
                  </p>
                </div>
                <OauthTelegramLogin
                  v-if="!boundTelegram && telegram.botUsername"
                  :bot-username="telegram.botUsername"
                  @auth="onTgAuth"
                />
                <UiButton
                  v-else-if="boundTelegram"
                  variant="ghost"
                  size="sm"
                  :disabled="bindingTg || unbinding"
                  @click="unbind('telegram')"
                >
                  {{ $t('oauth.unbind') }}
                </UiButton>
              </div>

              <p
                v-if="!google?.enabled && !github?.enabled && !telegram?.enabled"
                class="px-4 py-3 text-sm text-muted-foreground"
              >
                {{ $t('oauth.disabled') }}
              </p>
            </div>
          </section>
        </UiTabsContent>

        <UiTabsContent value="appearance" class="flex flex-col gap-6">
          <div class="space-y-0.5 px-1">
            <h2 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
              {{ $t('settings.appearance') }}
            </h2>
            <p class="text-xs text-muted-foreground">{{ $t('settings.appearance.desc') }}</p>
          </div>
          <section class="overflow-hidden rounded-xl border bg-card">
            <div class="space-y-3 p-4">
              <div class="flex items-center gap-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <SunMoon class="size-4" />
                </span>
                <div class="space-y-0.5">
                  <p class="text-sm font-medium">{{ $t('settings.theme') }}</p>
                  <p class="text-xs text-muted-foreground">{{ $t('settings.theme.desc') }}</p>
                </div>
              </div>
              <ThemeSelect />
            </div>
            <UiSeparator />
            <ThemePalette />
            <UiSeparator />
            <div v-if="fontSupported" class="space-y-3 p-4">
              <div class="flex items-center gap-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <Type class="size-4" />
                </span>
                <div class="space-y-0.5">
                  <p class="text-sm font-medium">{{ $t('settings.font') }}</p>
                  <p class="text-xs text-muted-foreground">{{ $t('settings.font.desc') }}</p>
                </div>
              </div>
              <ChatFontSelect />
            </div>
            <UiSeparator />
            <div class="space-y-3 p-4">
              <div class="flex items-center gap-3">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <ArrowLeftRight class="size-4" />
                </span>
                <div class="space-y-0.5">
                  <p class="text-sm font-medium">{{ $t('settings.chat.align') }}</p>
                  <p class="text-xs text-muted-foreground">{{ $t('settings.chat.align.desc') }}</p>
                </div>
              </div>
              <ChatAlignSelect />
            </div>
            <UiSeparator />
            <div class="flex flex-wrap items-center gap-3 px-4 py-3">
              <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                <Languages class="size-4" />
              </span>
              <div class="min-w-0 flex-1 space-y-0.5">
                <p class="text-sm font-medium">{{ $t('locale') }}</p>
                <p class="text-xs text-muted-foreground">{{ $t('locale.desc') }}</p>
              </div>
              <SwitchLang
                :options="Object.values(locales).map(({ k, v }) => ({ label: $t(k), key: k, value: v }))"
                :value="$t(locales[$i18n.locale].k)"
                @update="$i18n.setLocale"
              />
            </div>
            <UiSeparator />
            <NotificationToggle />
          </section>
        </UiTabsContent>
      </UiTabs>

      <UixModal
        v-model:open="editOpen"
        :title="$t('settings.edit.profile')"
        :description="$t('settings.edit.profile.desc')"
        no-footer
      >
        <FormProfile v-model="usrForm" :loading="savingUsr" :text="$t('update')" @submit="saveUsr" />
      </UixModal>

      <UixModal
        v-model:open="pwdOpen"
        :title="$t('settings.change.password')"
        :description="$t('settings.change.password.desc')"
        no-footer
      >
        <FormRstPwd v-model="pwdForm" :loading="savingPwd" :text="$t('update')" @submit="savePwd" />
      </UixModal>

      <UixModal
        v-model:open="bindEmailOpen"
        :title="$t('settings.bind.email')"
        :description="$t('settings.bind.email.desc')"
        no-footer
      >
        <form class="flex flex-col gap-4" @submit.prevent="submitBindEmail">
          <div class="grid gap-2">
            <UiLabel>{{ $t('user.email') }}</UiLabel>
            <UiInput
              v-model="bindEmailForm.email"
              type="email"
              :placeholder="$t('user.email.placeholder')"
              maxlength="256"
            />
          </div>
          <FormCodeField
            v-model="bindEmailForm.code"
            standalone
            :label="$t('user.email.code')"
            :placeholder="$t('code.placeholder')"
            channel="email"
            mode="bind"
            :target="bindEmailForm.email"
          />
          <UiButton
            type="submit"
            :disabled="bindingEmail || !bindEmailForm.email.trim() || bindEmailForm.code.trim().length !== 6"
          >
            {{ $t('settings.bind.email') }}
          </UiButton>
        </form>
      </UixModal>

      <UixModal
        v-model:open="bindPhoneOpen"
        :title="$t('settings.bind.phone')"
        :description="$t('settings.bind.phone.desc')"
        no-footer
      >
        <form class="flex flex-col gap-4" @submit.prevent="submitBindPhone">
          <div class="grid gap-2">
            <UiLabel>{{ $t('user.phone') }}</UiLabel>
            <UiInput
              v-model="bindPhoneForm.phone"
              type="tel"
              :placeholder="$t('user.phone.placeholder')"
              maxlength="20"
            />
          </div>
          <FormCodeField
            v-model="bindPhoneForm.code"
            standalone
            :label="$t('user.phone.code')"
            :placeholder="$t('code.placeholder')"
            channel="phone"
            mode="bind"
            :target="bindPhoneForm.phone"
          />
          <UiButton
            type="submit"
            :disabled="bindingPhone || !bindPhoneForm.phone.trim() || bindPhoneForm.code.trim().length !== 6"
          >
            {{ $t('settings.bind.phone') }}
          </UiButton>
        </form>
      </UixModal>

      <UiAlertDialog
        :open="signOutOpen"
        @update:open="
          (value: boolean) => {
            signOutOpen = value
          }
        "
      >
        <UiAlertDialogContent>
          <UiAlertDialogHeader>
            <UiAlertDialogTitle>{{ $t('sign.out') }}</UiAlertDialogTitle>
            <UiAlertDialogDescription>{{ $t('sign.out.desc') }}</UiAlertDialogDescription>
          </UiAlertDialogHeader>
          <UiAlertDialogFooter>
            <UiAlertDialogCancel>{{ $t('cancel') }}</UiAlertDialogCancel>
            <UiAlertDialogAction :disabled="signingOut" @click="signOut">
              {{ $t('sign.out') }}
            </UiAlertDialogAction>
          </UiAlertDialogFooter>
        </UiAlertDialogContent>
      </UiAlertDialog>
    </div>
  </ComCtl>
</template>
