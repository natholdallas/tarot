<script setup lang="ts">
import { Users } from '@lucide/vue'
import { computed, ref } from 'vue'
import { toast } from 'vue-sonner'
import type { Message } from '@sdk/client/usr'

const props = defineProps<{ msg: Message; align: 'start' | 'end' }>()

const { t } = useI18n()
const app = useAppStore()
const auth = useAuthStore()
const chat = useChatStore()

const busy = ref(false)
const invite = computed(() => props.msg.invitation)
const canRespond = computed(() => invite.value?.status === 'pending' && invite.value.inviteeId === auth.id)
const statusLabel = computed(() => {
  switch (invite.value?.status) {
    case 'accepted':
      return t('group.invitation.accepted')
    case 'declined':
      return t('group.invitation.declined')
    default:
      return t('group.invitation.pending')
  }
})

async function respond(accept: boolean) {
  const inv = invite.value
  if (!inv || busy.value) return
  busy.value = true
  try {
    if (accept) await chat.$acceptGroupInvitation(inv.id)
    else await chat.$declineGroupInvitation(inv.id)
  } catch {
    toast.error(t('group.invitation.action.failed'))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div
    class="min-w-56 max-w-72 rounded-xl border bg-card p-3 text-sm shadow-sm"
    :class="props.align === 'end' ? 'self-end' : 'self-start'"
  >
    <div class="flex items-center gap-2.5">
      <UiAvatar class="size-10 shrink-0 rounded-lg border">
        <UiAvatarImage v-if="invite?.groupAvatar" :src="app.mediaUrl(invite.groupAvatar)" alt="" />
        <UiAvatarFallback><Users class="size-4" /></UiAvatarFallback>
      </UiAvatar>
      <div class="min-w-0 flex-1">
        <p class="truncate font-medium">
          {{ invite?.groupTitle || $t('group.invitation.unavailable') }}
        </p>
        <p v-if="invite?.groupTitle" class="text-xs text-muted-foreground">
          {{ $t('group.members.count', { count: invite.memberCount }) }}
        </p>
      </div>
    </div>
    <p class="mt-2 text-xs text-muted-foreground">{{ $t('group.invitation.desc') }}</p>
    <div class="mt-2.5 flex items-center gap-2">
      <template v-if="canRespond">
        <UiButton size="sm" :disabled="busy" @click.stop="respond(true)">
          {{ $t('group.invitation.accept') }}
        </UiButton>
        <UiButton variant="outline" size="sm" :disabled="busy" @click.stop="respond(false)">
          {{ $t('group.invitation.decline') }}
        </UiButton>
      </template>
      <span v-else class="text-xs text-muted-foreground">{{ statusLabel }}</span>
    </div>
  </div>
</template>
