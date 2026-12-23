<script setup lang="ts">
import { ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import { parseInviteCode } from '~/lib/invite'

const open = defineModel<boolean>('open', { default: false })

const { t } = useI18n()
const code = ref('')
const joining = ref(false)

function statusOf(err: unknown): number | undefined {
  if (err && typeof err === 'object' && 'status' in err) {
    const status = err.status
    return typeof status === 'number' ? status : undefined
  }
  return undefined
}

watch(open, (value) => {
  if (value) code.value = ''
})

async function submit() {
  const parsed = parseInviteCode(code.value)
  if (!parsed) {
    toast.error(t('group.code.required'))
    return
  }
  if (joining.value) return
  joining.value = true
  try {
    const detail = await api.group.join({ code: parsed })
    open.value = false
    toast.success(t('group.joined'))
    await navigateTo({ name: 'chat', params: { id: detail.id } })
  } catch (err) {
    if (statusOf(err) === 409) toast.error(t('join.full'))
    else toast.error(t('group.join.failed'))
  } finally {
    joining.value = false
  }
}
</script>

<template>
  <UiDialog v-model:open="open">
    <UiDialogContent class="sm:max-w-sm">
      <UiDialogHeader>
        <UiDialogTitle class="font-heading text-xl">{{ $t('group.join') }}</UiDialogTitle>
        <UiDialogDescription>{{ $t('group.join.desc') }}</UiDialogDescription>
      </UiDialogHeader>
      <UiInput
        v-model="code"
        :placeholder="$t('group.invite.placeholder')"
        maxlength="128"
        class="my-2"
        @keyup.enter="submit"
      />
      <UiDialogFooter>
        <UiButton variant="outline" @click="open = false">{{ $t('cancel') }}</UiButton>
        <UiButton :disabled="joining || !code.trim()" @click="submit">{{ $t('group.join') }}</UiButton>
      </UiDialogFooter>
    </UiDialogContent>
  </UiDialog>
</template>
