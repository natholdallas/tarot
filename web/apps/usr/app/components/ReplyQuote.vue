<script setup lang="ts">
import type { MessageReply } from '@sdk/client/usr'

const props = defineProps<{ reply: MessageReply; conversationId: number }>()
const emit = defineEmits<{ jump: [id: number] }>()

const { t } = useI18n()
const app = useAppStore()
const chat = useChatStore()

const canJump = computed(() => (chat.messagesByConv[props.conversationId] ?? []).some((m) => m.id === props.reply.id))

const attachmentLabels = computed(() => {
  const reply = props.reply
  if (reply.recalledAt) return []
  if (reply.sticker) return []
  return (reply.attachments ?? []).map((a) => (a.kind === 'file' && a.name ? a.name : `[${t(`chat.reply.${a.kind}`)}]`))
})

function jump() {
  if (canJump.value) emit('jump', props.reply.id)
}
</script>

<template>
  <button
    type="button"
    class="flex max-w-full min-w-0 flex-col gap-0.5 rounded-md border-l-2 border-primary/60 bg-muted/50 px-2 py-1 text-left text-[11px] text-muted-foreground"
    :class="canJump ? 'cursor-pointer hover:bg-muted' : 'cursor-default'"
    @click.stop="jump"
  >
    <span class="truncate font-medium text-primary">{{ reply.sender?.nickname || $t('chat.someone') }}</span>
    <span v-if="reply.recalledAt" class="italic">{{ $t('chat.reply.recalled') }}</span>
    <template v-else>
      <img
        v-if="reply.sticker"
        :src="app.mediaUrl(reply.sticker.url)"
        :alt="reply.sticker.name"
        class="max-h-12 max-w-12 object-contain"
      />
      <span v-if="reply.kind === 'invitation' && !reply.text" class="truncate">
        {{ $t('chat.invitation.preview') }}
      </span>
      <span v-if="reply.text" class="line-clamp-2 break-words">{{ reply.text }}</span>
      <span v-for="(label, index) in attachmentLabels" :key="index" class="truncate">{{ label }}</span>
    </template>
  </button>
</template>
