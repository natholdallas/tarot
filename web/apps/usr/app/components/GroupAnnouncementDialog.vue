<script setup lang="ts">
import { computed } from 'vue'
import type { ConversationDetail } from '@sdk/client/usr'

const props = defineProps<{ detail: ConversationDetail }>()
const open = defineModel<boolean>('open', { default: false })

const current = computed(() => props.detail.group?.announcement ?? '')
</script>

<template>
  <UiDialog v-model:open="open">
    <UiDialogContent class="sm:max-w-md">
      <UiDialogHeader>
        <UiDialogTitle class="font-heading text-xl">{{ $t('group.announcement.title') }}</UiDialogTitle>
      </UiDialogHeader>

      <p v-if="current" class="whitespace-pre-wrap break-words rounded-lg bg-muted/50 p-3 text-sm">
        {{ current }}
      </p>
      <p v-else class="text-xs text-muted-foreground">{{ $t('group.announcement.none') }}</p>

      <UiDialogFooter>
        <UiButton @click="open = false">{{ $t('media.close') }}</UiButton>
      </UiDialogFooter>
    </UiDialogContent>
  </UiDialog>
</template>
