<script setup lang="ts">
import { onMounted } from 'vue'

type VisibilityState = { visibility: string; audienceIds: number[] }

const model = defineModel<VisibilityState>({
  default: () => ({ visibility: 'friends', audienceIds: [] }),
})

const { t } = useI18n()
const app = useAppStore()
const contact = useContactStore()

const options = computed(() => [
  { value: 'friends', label: t('moments.visibility.friends'), desc: t('moments.visibility.friends.desc') },
  { value: 'selected', label: t('moments.visibility.selected'), desc: t('moments.visibility.selected.desc') },
  { value: 'private', label: t('moments.visibility.private'), desc: t('moments.visibility.private.desc') },
])

function choose(value: string) {
  model.value = { visibility: value, audienceIds: value === 'selected' ? model.value.audienceIds : [] }
  if (value === 'selected') void contact.$loadFriends(true).catch(() => undefined)
}

function toggle(id: number) {
  const current = model.value.audienceIds
  model.value = {
    ...model.value,
    audienceIds: current.includes(id) ? current.filter((v) => v !== id) : [...current, id],
  }
}

function initial(name?: string): string {
  return (name || '?').slice(0, 1).toUpperCase()
}

onMounted(() => {
  if (model.value.visibility === 'selected') void contact.$loadFriends(true).catch(() => undefined)
})
</script>

<template>
  <div class="flex flex-col gap-3">
    <div class="grid gap-2 sm:grid-cols-3" role="radiogroup">
      <button
        v-for="option in options"
        :key="option.value"
        type="button"
        role="radio"
        :aria-checked="model.visibility === option.value"
        class="flex min-h-14 flex-col items-start gap-0.5 rounded-xl border px-3 py-2 text-left transition-colors"
        :class="
          model.visibility === option.value ? 'border-primary bg-primary/[0.07] text-foreground' : 'hover:bg-muted/60'
        "
        @click="choose(option.value)"
      >
        <span class="text-sm font-semibold" :class="model.visibility === option.value ? 'text-primary' : ''">
          {{ option.label }}
        </span>
        <span class="text-[11px] text-muted-foreground">{{ option.desc }}</span>
      </button>
    </div>

    <Transition name="fade">
      <div v-if="model.visibility === 'selected'" class="rounded-xl border">
        <div class="border-b px-3 py-2 text-xs text-muted-foreground">{{ $t('moments.audience.hint') }}</div>
        <div class="max-h-48 space-y-1 overflow-y-auto p-1.5">
          <p v-if="!contact.friends.length" class="px-2 py-3 text-center text-xs text-muted-foreground">
            {{ $t('group.members.no.friends') }}
          </p>
          <label
            v-for="friend in contact.friends"
            :key="friend.id"
            class="flex min-h-10 cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 hover:bg-muted/60"
          >
            <UiCheckbox :model-value="model.audienceIds.includes(friend.id)" @update:model-value="toggle(friend.id)" />
            <UiAvatar class="size-7 shrink-0 border">
              <UiAvatarImage v-if="friend.avatar" :src="app.mediaUrl(friend.avatar)" alt="" />
              <UiAvatarFallback class="text-xs">{{ initial(friend.username) }}</UiAvatarFallback>
            </UiAvatar>
            <span class="truncate text-sm">{{ friend.username }}</span>
          </label>
        </div>
        <div v-if="contact.friendsHasMore" class="border-t p-2 text-center">
          <UiButton variant="ghost" size="sm" :disabled="contact.friendsLoading" @click="contact.$loadFriends()">
            {{ $t('load.more') }}
          </UiButton>
        </div>
      </div>
    </Transition>
  </div>
</template>
