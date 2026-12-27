<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import type { PublicUser } from '@sdk/client/usr'

const props = defineProps<{ conversationId: number; memberIds: number[] }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ invited: [] }>()

const { t } = useI18n()
const app = useAppStore()

const friends = ref<PublicUser[]>([])
const selected = ref<number[]>([])
const loading = ref(false)
const saving = ref(false)

const existing = computed(() => new Set(props.memberIds))
const addable = computed(() => friends.value.filter((f) => !existing.value.has(f.id)))

watch(open, (value) => {
  if (!value) return
  selected.value = []
  void loadFriends()
})

async function loadFriends() {
  loading.value = true
  try {
    const loaded: PublicUser[] = []
    for (let page = 1; page <= 50; page++) {
      const data = await api.friend.list({ page, size: 100 }, { meta: { silent: true } })
      const chunk = data.content ?? []
      loaded.push(...chunk)
      if (!chunk.length || loaded.length >= (data.total ?? 0)) break
    }
    friends.value = loaded
  } catch {
    toast.error(t('group.members.add.failed'))
  } finally {
    loading.value = false
  }
}

function toggle(id: number, value: boolean) {
  selected.value = value ? [...new Set([...selected.value, id])] : selected.value.filter((v) => v !== id)
}

async function submit() {
  if (!selected.value.length || saving.value) return
  saving.value = true
  try {
    await api.group.inviteGroupMembers(props.conversationId, { userIds: selected.value }, { meta: { silent: true } })
    toast.success(t('group.members.invited'))
    open.value = false
    emit('invited')
  } catch {
    toast.error(t('group.members.add.failed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UiDialog v-model:open="open">
    <UiDialogContent class="sm:max-w-md">
      <UiDialogHeader>
        <UiDialogTitle class="font-heading text-xl">{{ $t('group.members.add') }}</UiDialogTitle>
        <UiDialogDescription>{{ $t('group.members.add.desc') }}</UiDialogDescription>
      </UiDialogHeader>
      <div class="max-h-64 space-y-1 overflow-y-auto rounded-lg border p-1.5">
        <div v-if="loading" class="flex justify-center py-6">
          <UiSpinner class="size-5 text-primary" />
        </div>
        <template v-else>
          <p v-if="!addable.length" class="px-2 py-3 text-center text-xs text-muted-foreground">
            {{ $t('group.members.no.friends') }}
          </p>
          <template v-else>
            <label
              v-for="friend in addable"
              :key="friend.id"
              class="flex min-h-10 cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 hover:bg-muted/60"
            >
              <UiCheckbox
                :model-value="selected.includes(friend.id)"
                @update:model-value="(value) => toggle(friend.id, value === true)"
              />
              <UiAvatar class="size-7 shrink-0 border">
                <UiAvatarImage v-if="friend.avatar" :src="app.mediaUrl(friend.avatar)" alt="" />
                <UiAvatarFallback class="text-xs">{{
                  (friend.nickname || '?').slice(0, 1).toUpperCase()
                }}</UiAvatarFallback>
              </UiAvatar>
              <span class="truncate text-sm">{{ friend.nickname }}</span>
            </label>
          </template>
        </template>
      </div>
      <UiDialogFooter>
        <UiButton variant="outline" @click="open = false">{{ $t('cancel') }}</UiButton>
        <UiButton :disabled="saving || !selected.length" @click="submit">{{ $t('confirm') }}</UiButton>
      </UiDialogFooter>
    </UiDialogContent>
  </UiDialog>
</template>
