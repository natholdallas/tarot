<script setup lang="ts">
import { Pencil } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import type { ConversationDetail } from '@sdk/client/usr'

const props = defineProps<{ detail: ConversationDetail; canManage?: boolean }>()
const open = defineModel<boolean>('open', { default: false })

const { t } = useI18n()
const chat = useChatStore()

const announcement = ref(props.detail.group?.announcement ?? '')
const editing = ref(false)
const saving = ref(false)

const current = computed(() => props.detail.group?.announcement ?? '')

watch(open, (value) => {
  if (!value) {
    editing.value = false
    return
  }
  announcement.value = current.value
})

watch(
  () => current.value,
  (value) => {
    if (!editing.value) announcement.value = value
  },
)

async function save() {
  if (saving.value) return
  saving.value = true
  try {
    await api.group.updateGroupAnnouncement(props.detail.id, { announcement: announcement.value.trim() })
    toast.success(t('group.announcement.saved'))
    await chat.$loadDetail(props.detail.id, true).catch(() => undefined)
    await chat.$loadConversations(true).catch(() => undefined)
    editing.value = false
    open.value = false
  } catch {
    toast.error(t('group.announcement.failed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UiDialog v-model:open="open">
    <UiDialogContent class="sm:max-w-md">
      <UiDialogHeader>
        <UiDialogTitle class="font-heading text-xl">{{ $t('group.announcement.title') }}</UiDialogTitle>
      </UiDialogHeader>

      <template v-if="props.canManage && editing">
        <UiTextarea v-model="announcement" maxlength="1000" rows="6" />
      </template>
      <template v-else>
        <p v-if="current" class="whitespace-pre-wrap break-words rounded-lg bg-muted/50 p-3 text-sm">
          {{ current }}
        </p>
        <p v-else class="text-xs text-muted-foreground">{{ $t('group.announcement.none') }}</p>
      </template>

      <UiDialogFooter>
        <template v-if="props.canManage && editing">
          <UiButton variant="outline" :disabled="saving" @click="editing = false">{{ $t('cancel') }}</UiButton>
          <UiButton :disabled="saving" @click="save">{{ $t('confirm') }}</UiButton>
        </template>
        <template v-else>
          <UiButton v-if="props.canManage" variant="outline" @click="editing = true">
            <Pencil class="size-4" />{{ $t('group.announcement.edit') }}
          </UiButton>
          <UiButton @click="open = false">{{ $t('media.close') }}</UiButton>
        </template>
      </UiDialogFooter>
    </UiDialogContent>
  </UiDialog>
</template>
