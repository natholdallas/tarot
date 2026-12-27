<script setup lang="ts">
import { ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'

const open = defineModel<boolean>('open', { default: false })

const { t } = useI18n()
const app = useAppStore()
const contact = useContactStore()

const name = ref('')
const selected = ref<number[]>([])
const creating = ref(false)

watch(open, (value) => {
  if (!value) return
  name.value = ''
  selected.value = []
  void contact.$loadFriends(true).catch(() => undefined)
})

function toggle(id: number) {
  selected.value = selected.value.includes(id) ? selected.value.filter((v) => v !== id) : [...selected.value, id]
}

async function submit() {
  const trimmed = name.value.trim()
  if (trimmed.length < 1 || trimmed.length > 60) {
    toast.error(t('group.name.invalid'))
    return
  }
  if (creating.value) return
  creating.value = true
  try {
    const detail = await api.group.create({ name: trimmed, memberIds: selected.value })
    open.value = false
    toast.success(t('group.created'))
    await navigateTo({ name: 'chat', params: { id: detail.id } })
  } catch {
    toast.error(t('group.create.failed'))
  } finally {
    creating.value = false
  }
}
</script>

<template>
  <UiDialog v-model:open="open">
    <UiDialogContent class="sm:max-w-md">
      <UiDialogHeader>
        <UiDialogTitle class="font-heading text-xl">{{ $t('group.create') }}</UiDialogTitle>
        <UiDialogDescription>{{ $t('group.create.desc') }}</UiDialogDescription>
      </UiDialogHeader>
      <div class="flex flex-col gap-3 py-1">
        <UiInput v-model="name" :placeholder="$t('group.name')" maxlength="60" />
        <div class="max-h-64 space-y-1 overflow-y-auto rounded-lg border p-1.5">
          <p v-if="!contact.friends.length" class="px-2 py-3 text-center text-xs text-muted-foreground">
            {{ $t('group.members.no.friends') }}
          </p>
          <label
            v-for="friend in contact.friends"
            :key="friend.id"
            class="flex min-h-10 cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 hover:bg-muted/60"
          >
            <UiCheckbox :model-value="selected.includes(friend.id)" @update:model-value="toggle(friend.id)" />
            <UiAvatar class="size-7 shrink-0 border">
              <UiAvatarImage v-if="friend.avatar" :src="app.mediaUrl(friend.avatar)" alt="" />
              <UiAvatarFallback class="text-xs">{{
                (friend.nickname || '?').slice(0, 1).toUpperCase()
              }}</UiAvatarFallback>
            </UiAvatar>
            <span class="truncate text-sm">{{ friend.nickname }}</span>
          </label>
          <UiButton
            v-if="contact.friendsHasMore"
            variant="ghost"
            size="sm"
            class="w-full"
            :loading="contact.friendsLoading"
            @click="contact.$loadFriends()"
          >
            {{ $t('load.more') }}
          </UiButton>
        </div>
      </div>
      <UiDialogFooter>
        <UiButton variant="outline" @click="open = false">{{ $t('cancel') }}</UiButton>
        <UiButton :disabled="creating || !name.trim()" @click="submit">{{ $t('create') }}</UiButton>
      </UiDialogFooter>
    </UiDialogContent>
  </UiDialog>
</template>
