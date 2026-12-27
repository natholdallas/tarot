<script setup lang="ts">
import { Cake, MessageCircle, UserCheck, UserPlus, UserX } from '@lucide/vue'
import { computed } from 'vue'
import type { PublicUser } from '@sdk/client/usr'

const props = withDefaults(
  defineProps<{
    user: PublicUser
    relation: string
    self?: boolean
    loading?: boolean
  }>(),
  { self: false, loading: false },
)

const emit = defineEmits<{
  add: []
  cancel: []
  accept: []
  message: []
  remove: []
  settings: []
}>()

const { t, locale } = useI18n()
const app = useAppStore()

const displayName = computed(() => props.user.nickname)
const birthdayText = computed(() => {
  if (!props.user.birthday) return ''
  const d = new Date(`${props.user.birthday}T00:00:00`)
  return Number.isNaN(d.getTime())
    ? props.user.birthday
    : d.toLocaleDateString(locale.value, { year: 'numeric', month: 'long', day: 'numeric' })
})

const relationLabel = computed(() => {
  switch (props.relation) {
    case 'friend':
      return t('contacts.relation.friend')
    case 'outgoing':
      return t('contacts.relation.outgoing')
    case 'incoming':
      return t('contacts.relation.incoming')
    default:
      return t('contacts.relation.none')
  }
})

const initial = computed(() => (displayName.value || '?').slice(0, 1).toUpperCase())
</script>

<template>
  <section class="overflow-hidden rounded-2xl border bg-card">
    <div class="flex flex-col items-center gap-4 px-6 py-8 text-center">
      <UiAvatar class="size-24 border">
        <UiAvatarImage v-if="props.user.avatar" :src="app.mediaUrl(props.user.avatar)" alt="" />
        <UiAvatarFallback class="font-heading text-3xl">{{ initial }}</UiAvatarFallback>
      </UiAvatar>
      <div class="space-y-1">
        <h1 class="font-heading text-2xl font-semibold tracking-tight">{{ displayName }}</h1>
        <p v-if="props.user.username" class="font-mono text-xs text-muted-foreground">@{{ props.user.username }}</p>
        <p class="font-mono text-xs text-muted-foreground">{{ $t('user.tarotNo') }}: {{ props.user.tarotNo }}</p>
        <p v-if="props.self" class="text-xs text-muted-foreground">{{ $t('contacts.self.hint') }}</p>
        <UiBadge v-else variant="secondary">{{ relationLabel }}</UiBadge>
        <p v-if="birthdayText" class="flex items-center justify-center gap-1.5 text-xs text-muted-foreground">
          <Cake class="size-3.5" />{{ birthdayText }}
        </p>
      </div>
      <p v-if="props.user.bio" class="max-w-md whitespace-pre-wrap text-sm text-muted-foreground">
        {{ props.user.bio }}
      </p>
      <p v-else class="text-sm italic text-muted-foreground">{{ $t('contacts.no.bio') }}</p>
    </div>
    <div class="flex flex-wrap items-center justify-center gap-2 border-t px-4 py-3">
      <UiButton v-if="props.self" @click="emit('settings')">{{ $t('settings') }}</UiButton>
      <template v-else>
        <UiButton v-if="props.relation === 'none'" :disabled="props.loading" @click="emit('add')">
          <UserPlus class="size-4" />{{ $t('contacts.add') }}
        </UiButton>
        <UiButton v-else-if="props.relation === 'outgoing'" variant="outline" @click="emit('cancel')">
          <UserX class="size-4" />{{ $t('contacts.cancel') }}
        </UiButton>
        <UiButton v-else-if="props.relation === 'incoming'" @click="emit('accept')">
          <UserCheck class="size-4" />{{ $t('contacts.accept') }}
        </UiButton>
        <template v-else>
          <UiButton @click="emit('message')"> <MessageCircle class="size-4" />{{ $t('contacts.message') }} </UiButton>
          <UiButton variant="outline" @click="emit('remove')">
            <UserX class="size-4" />{{ $t('contacts.remove') }}
          </UiButton>
        </template>
      </template>
    </div>
  </section>
</template>
