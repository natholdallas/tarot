<script setup lang="ts">
import { ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import type { Post, PostAudienceIn } from '@sdk/client/usr'

type VisibilityState = { visibility: string; audienceIds: number[] }

const props = defineProps<{ post: Post }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ updated: [visibility: string, audienceIds: number[]] }>()

const { t } = useI18n()
const state = ref<VisibilityState>({ visibility: 'friends', audienceIds: [] })
const saving = ref(false)

watch(open, (value) => {
  if (!value) return
  state.value = {
    visibility: props.post.visibility || 'friends',
    audienceIds: props.post.audienceIds ?? [],
  }
})

async function submit() {
  const value = state.value
  if (value.visibility === 'selected' && !value.audienceIds.length) {
    toast.error(t('moments.audience.required'))
    return
  }
  if (saving.value) return
  saving.value = true
  try {
    const body: PostAudienceIn = {
      visibility: value.visibility,
      audienceIds: value.visibility === 'selected' ? value.audienceIds : [],
    }
    await api.post.updatePostAudience(props.post.id, body, { meta: { silent: true } })
    toast.success(t('moments.visibility.updated'))
    emit('updated', value.visibility, value.visibility === 'selected' ? [...value.audienceIds] : [])
    open.value = false
  } catch {
    toast.error(t('moments.visibility.update.failed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UiDialog v-model:open="open">
    <UiDialogContent class="sm:max-w-lg">
      <UiDialogHeader>
        <UiDialogTitle class="font-heading text-xl">{{ $t('moments.visibility.title') }}</UiDialogTitle>
        <UiDialogDescription>{{ $t('moments.visibility.desc') }}</UiDialogDescription>
      </UiDialogHeader>
      <MomentVisibilityPicker v-model="state" />
      <UiDialogFooter>
        <UiButton variant="outline" @click="open = false">{{ $t('cancel') }}</UiButton>
        <UiButton :disabled="saving" @click="submit">{{ $t('confirm') }}</UiButton>
      </UiDialogFooter>
    </UiDialogContent>
  </UiDialog>
</template>
