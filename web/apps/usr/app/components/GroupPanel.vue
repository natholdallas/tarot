<script setup lang="ts">
import { Check, Copy, Crown, LogOut, Pencil, RefreshCw, Share2, Shield, Trash2, UserMinus, UserPlus } from '@lucide/vue'
import { computed, onMounted, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import type { ConversationDetail, GroupRoleIn, Media } from '@sdk/client/usr'
import { IMAGE_ACCEPT, prepareImageFile } from '~/lib/image'

const props = defineProps<{ detail: ConversationDetail }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ search: [] }>()

const { t } = useI18n()
const app = useAppStore()
const chat = useChatStore()
const contact = useContactStore()
const selfId = computed(() => useAuthStore().id)

const role = computed(() => props.detail.role || props.detail.group?.role || 'member')
const members = computed(() => props.detail.members ?? [])
const memberIds = computed(() => new Set(members.value.map((m) => m.user.id)))
const isOwner = computed(() => role.value === 'owner')
const canManage = computed(() => role.value === 'owner' || role.value === 'admin')

const name = ref(props.detail.title)
const avatar = ref(props.detail.avatar)
const inviteCode = computed(() => props.detail.group?.inviteCode ?? '')
const inviteLink = computed(() => app.inviteLink(inviteCode.value))
const announcement = computed(() => props.detail.group?.announcement ?? '')

const selectedUserIds = ref<number[]>([])
const addable = computed(() => contact.friends.filter((f) => !memberIds.value.has(f.id)))
const saving = ref(false)
const avatarUploading = ref(false)
const avatarInput = ref<HTMLInputElement | null>(null)
const cropOpen = ref(false)
const cropSrc = ref('')
const cropSize = ref({ width: 0, height: 0 })
const announcementOpen = ref(false)
const canShare = ref(false)
const pending = ref<{ title: string; description: string; run: () => Promise<void> } | null>(null)

watch(
  () => props.detail,
  (detail) => {
    name.value = detail.title
    avatar.value = detail.avatar
  },
  { deep: true },
)

watch(open, (value) => {
  if (value) {
    void contact.$loadFriends(true).catch(() => undefined)
    selectedUserIds.value = []
  }
})

onMounted(() => {
  canShare.value = typeof navigator !== 'undefined' && typeof navigator.share === 'function'
})

async function refresh() {
  await chat.$loadDetail(props.detail.id, true).catch(() => undefined)
  await chat.$loadConversations(true).catch(() => undefined)
}

async function saveInfo() {
  if (saving.value) return
  const trimmed = name.value.trim()
  if (trimmed.length < 1 || trimmed.length > 60) {
    toast.error(t('group.name.invalid'))
    return
  }
  saving.value = true
  try {
    await api.group.update(props.detail.id, {
      name: trimmed,
      avatar: avatar.value,
    })
    toast.success(t('group.updated'))
    await refresh()
  } catch {
    toast.error(t('group.update.failed'))
  } finally {
    saving.value = false
  }
}

function clearCropSrc() {
  if (cropSrc.value) {
    URL.revokeObjectURL(cropSrc.value)
    cropSrc.value = ''
  }
}

watch(cropOpen, (value) => {
  if (!value) clearCropSrc()
})

async function pickAvatar(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  const prepared = await prepareImageFile(file, { maxSize: 10 * 1024 * 1024, maxDimension: 4096 })
  if ('error' in prepared) {
    toast.error(
      prepared.error === 'type'
        ? t('avatar.invalid.type')
        : prepared.error === 'size'
          ? t('avatar.invalid.size')
          : t('avatar.invalid.dimensions'),
    )
    return
  }
  clearCropSrc()
  cropSize.value = { width: prepared.width, height: prepared.height }
  cropSrc.value = prepared.url
  cropOpen.value = true
}

async function uploadGroupAvatar(file: File) {
  avatarUploading.value = true
  try {
    const media: Media = await api.media.upload({ file, kind: 'image' })
    avatar.value = media.url
  } catch {
    toast.error(t('chat.upload.failed'))
  } finally {
    avatarUploading.value = false
  }
}

function toggleUser(id: number) {
  selectedUserIds.value = selectedUserIds.value.includes(id)
    ? selectedUserIds.value.filter((v) => v !== id)
    : [...selectedUserIds.value, id]
}

async function addMembers() {
  if (!selectedUserIds.value.length) return
  try {
    await api.group.addGroupMembers(props.detail.id, { userIds: selectedUserIds.value })
    selectedUserIds.value = []
    toast.success(t('group.members.added'))
    await refresh()
  } catch {
    toast.error(t('group.members.add.failed'))
  }
}

function ask(title: string, description: string, run: () => Promise<void>) {
  pending.value = { title, description, run }
}

async function runPending() {
  const action = pending.value
  if (!action) return
  pending.value = null
  try {
    await action.run()
  } catch {
    toast.error(t('group.action.failed'))
  }
}

function removeMember(userId: number) {
  ask(t('group.member.remove.title'), t('group.member.remove.desc'), async () => {
    await api.group.removeGroupMember(props.detail.id, userId)
    toast.success(t('group.member.removed'))
    await refresh()
  })
}

function setRole(userId: number, next: 'admin' | 'member') {
  ask(next === 'admin' ? t('group.role.set.admin') : t('group.role.set.member'), t('group.role.desc'), async () => {
    const data: GroupRoleIn = { role: next }
    await api.group.setGroupMemberRole(props.detail.id, userId, data)
    toast.success(t('group.role.updated'))
    await refresh()
  })
}

function transferOwner(userId: number) {
  ask(t('group.owner.transfer.title'), t('group.owner.transfer.desc'), async () => {
    await api.group.transferGroupOwner(props.detail.id, { userId })
    toast.success(t('group.owner.transferred'))
    await refresh()
  })
}

function leave() {
  if (isOwner.value) return
  ask(t('group.leave.title'), t('group.leave.desc'), async () => {
    await api.group.leave(props.detail.id)
    open.value = false
    toast.success(t('group.left'))
    await navigateTo({ name: 'chats' })
  })
}

function dissolve() {
  ask(t('group.dissolve.title'), t('group.dissolve.desc'), async () => {
    await api.group.dissolve(props.detail.id)
    open.value = false
    toast.success(t('group.dissolved'))
    await navigateTo({ name: 'chats' })
  })
}

async function rotateCode() {
  try {
    await api.group.rotateGroupCode(props.detail.id)
    toast.success(t('group.code.rotated'))
    await refresh()
  } catch {
    toast.error(t('group.code.rotate.failed'))
  }
}

async function copyInvite() {
  if (!inviteCode.value) return
  const link = inviteLink.value
  try {
    await navigator.clipboard.writeText(link || inviteCode.value)
    toast.success(link ? t('group.invite.copy.link') : t('group.invite.copy.link.empty'))
  } catch {
    toast.error(t('copied.failed'))
  }
}

async function shareInvite() {
  const link = inviteLink.value
  if (!link || typeof navigator === 'undefined' || typeof navigator.share !== 'function') {
    await copyInvite()
    return
  }
  try {
    await navigator.share({ title: props.detail.title, url: link })
  } catch {
    await copyInvite()
  }
}

function memberRoleLabel(value: string): string {
  if (value === 'owner') return t('group.role.owner')
  if (value === 'admin') return t('group.role.admin')
  return t('group.role.member')
}

function canRemove(userId: number, targetRole: string): boolean {
  if (userId === selfId.value || targetRole === 'owner') return false
  if (role.value === 'owner') return true
  return role.value === 'admin' && targetRole === 'member'
}
</script>

<template>
  <UiSheet v-model:open="open">
    <UiSheetContent
      side="right"
      class="flex w-full flex-col gap-0 p-0 sm:max-w-md"
      style="padding-bottom: env(safe-area-inset-bottom)"
    >
      <UiSheetHeader class="border-b px-4 py-4">
        <UiSheetTitle class="font-heading text-xl">{{ detail.title }}</UiSheetTitle>
        <UiSheetDescription>{{ $t('group.panel.desc') }}</UiSheetDescription>
      </UiSheetHeader>

      <div class="min-h-0 flex-1 space-y-5 overflow-y-auto px-4 py-4">
        <section class="space-y-2">
          <div class="flex items-center gap-3">
            <UiAvatar class="size-12 shrink-0 border">
              <UiAvatarImage v-if="avatar" :src="app.mediaUrl(avatar)" alt="" />
              <UiAvatarFallback class="font-heading">{{ (name || detail.title || '?').slice(0, 1) }}</UiAvatarFallback>
            </UiAvatar>
            <div class="min-w-0 flex-1">
              <p class="text-xs text-muted-foreground">{{ $t('group.members.count', { n: members.length }) }}</p>
              <p class="truncate text-sm font-medium">{{ detail.title }}</p>
            </div>
            <input
              v-if="isOwner"
              ref="avatarInput"
              type="file"
              class="hidden"
              :accept="IMAGE_ACCEPT.join(',')"
              @change="pickAvatar"
            />
            <UiButton
              v-if="isOwner"
              variant="outline"
              size="sm"
              :disabled="avatarUploading"
              @click="avatarInput?.click()"
            >
              {{ avatarUploading ? $t('upload') : $t('group.avatar') }}
            </UiButton>
          </div>

          <template v-if="isOwner">
            <UiInput v-model="name" :placeholder="$t('group.name')" maxlength="60" />
            <UiButton size="sm" :disabled="saving" @click="saveInfo">{{ $t('update') }}</UiButton>
          </template>
        </section>

        <section class="space-y-2">
          <div class="flex items-center justify-between gap-2">
            <h3 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
              {{ $t('group.announcement') }}
            </h3>
            <UiButton v-if="canManage" variant="ghost" size="xs" @click="announcementOpen = true">
              <Pencil class="size-3.5" />{{ $t('group.announcement.edit') }}
            </UiButton>
          </div>
          <p v-if="announcement" class="whitespace-pre-wrap break-words rounded-lg bg-muted/50 p-3 text-sm">
            {{ announcement }}
          </p>
          <p v-else class="text-xs text-muted-foreground">{{ $t('group.announcement.none') }}</p>
        </section>

        <section class="space-y-2">
          <h3 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
            {{ $t('group.invite.code') }}
          </h3>
          <div class="flex items-center gap-2">
            <code class="min-w-0 flex-1 truncate rounded-lg border bg-muted/40 px-3 py-2 font-mono text-sm">{{
              inviteLink || inviteCode || '—'
            }}</code>
            <UiButton variant="outline" size="icon" class="size-10" :aria-label="$t('copy')" @click="copyInvite">
              <Copy class="size-4" />
            </UiButton>
            <UiButton
              v-if="canShare && inviteCode"
              variant="outline"
              size="icon"
              class="size-10"
              :aria-label="$t('group.invite.copy.link')"
              @click="shareInvite"
            >
              <Share2 class="size-4" />
            </UiButton>
            <UiButton
              v-if="isOwner"
              variant="outline"
              size="icon"
              class="size-10"
              :aria-label="$t('group.code.rotate')"
              @click="rotateCode"
            >
              <RefreshCw class="size-4" />
            </UiButton>
          </div>
        </section>

        <ChatPreferences :detail="detail" @search="emit('search')" />

        <section v-if="canManage" class="space-y-2">
          <h3 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
            {{ $t('group.members.add') }}
          </h3>
          <p v-if="!addable.length" class="text-xs text-muted-foreground">{{ $t('group.members.no.friends') }}</p>
          <template v-else>
            <div class="max-h-40 space-y-1 overflow-y-auto rounded-lg border p-1.5">
              <label
                v-for="friend in addable"
                :key="friend.id"
                class="flex min-h-10 cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 hover:bg-muted/60"
              >
                <UiCheckbox
                  :model-value="selectedUserIds.includes(friend.id)"
                  @update:model-value="toggleUser(friend.id)"
                />
                <span class="truncate text-sm">{{ friend.username }}</span>
              </label>
            </div>
            <UiButton size="sm" :disabled="!selectedUserIds.length" @click="addMembers">
              <UserPlus class="size-4" />{{ $t('group.members.add') }}
            </UiButton>
          </template>
        </section>

        <section class="space-y-2">
          <h3 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">{{ $t('group.members') }}</h3>
          <ul class="divide-y rounded-lg border">
            <li v-for="member in members" :key="member.user.id" class="flex items-center gap-2 px-3 py-2.5">
              <UiAvatar class="size-9 shrink-0 border">
                <UiAvatarImage v-if="member.user.avatar" :src="app.mediaUrl(member.user.avatar)" alt="" />
                <UiAvatarFallback>{{ (member.user.username || '?').slice(0, 1).toUpperCase() }}</UiAvatarFallback>
              </UiAvatar>
              <div class="min-w-0 flex-1">
                <p class="truncate text-sm font-medium">{{ member.user.username }}</p>
                <p class="flex items-center gap-1 text-[11px] text-muted-foreground">
                  <Crown v-if="member.role === 'owner'" class="size-3 text-primary" />
                  <Shield v-else-if="member.role === 'admin'" class="size-3 text-primary" />
                  {{ memberRoleLabel(member.role) }}
                </p>
              </div>
              <div class="flex shrink-0 items-center gap-1">
                <UiButton
                  v-if="isOwner && member.user.id !== selfId && member.role !== 'owner'"
                  variant="ghost"
                  size="icon-sm"
                  :aria-label="member.role === 'admin' ? $t('group.role.demote') : $t('group.role.promote')"
                  :title="member.role === 'admin' ? $t('group.role.demote') : $t('group.role.promote')"
                  @click="setRole(member.user.id, member.role === 'admin' ? 'member' : 'admin')"
                >
                  <Check v-if="member.role === 'admin'" class="size-4" />
                  <Shield v-else class="size-4" />
                </UiButton>
                <UiButton
                  v-if="isOwner && member.user.id !== selfId && member.role !== 'owner'"
                  variant="ghost"
                  size="icon-sm"
                  :aria-label="$t('group.owner.transfer')"
                  :title="$t('group.owner.transfer')"
                  @click="transferOwner(member.user.id)"
                >
                  <Crown class="size-4" />
                </UiButton>
                <UiButton
                  v-if="canRemove(member.user.id, member.role)"
                  variant="ghost"
                  size="icon-sm"
                  class="text-destructive"
                  :aria-label="$t('remove')"
                  :title="$t('remove')"
                  @click="removeMember(member.user.id)"
                >
                  <UserMinus class="size-4" />
                </UiButton>
              </div>
            </li>
          </ul>
        </section>
      </div>

      <div class="flex shrink-0 flex-wrap items-center gap-2 border-t px-4 py-3">
        <UiButton v-if="!isOwner" variant="outline" size="sm" @click="leave">
          <LogOut class="size-4" />{{ $t('group.leave') }}
        </UiButton>
        <UiButton v-else variant="outline" size="sm" disabled :title="$t('group.leave.owner.hint')">
          <LogOut class="size-4" />{{ $t('group.leave.owner.hint') }}
        </UiButton>
        <UiButton v-if="isOwner" variant="destructive" size="sm" class="ml-auto" @click="dissolve">
          <Trash2 class="size-4" />{{ $t('group.dissolve') }}
        </UiButton>
      </div>
    </UiSheetContent>
  </UiSheet>

  <ImageCropDialog
    v-model:open="cropOpen"
    :src="cropSrc"
    :source-size="cropSize"
    filename-prefix="group"
    @cropped="uploadGroupAvatar"
  />

  <GroupAnnouncementDialog v-model:open="announcementOpen" :detail="detail" :can-manage="canManage" />

  <UiAlertDialog
    :open="!!pending"
    @update:open="
      (value: boolean) => {
        if (!value) pending = null
      }
    "
  >
    <UiAlertDialogContent>
      <UiAlertDialogHeader>
        <UiAlertDialogTitle>{{ pending?.title }}</UiAlertDialogTitle>
        <UiAlertDialogDescription>{{ pending?.description }}</UiAlertDialogDescription>
      </UiAlertDialogHeader>
      <UiAlertDialogFooter>
        <UiAlertDialogCancel>{{ $t('cancel') }}</UiAlertDialogCancel>
        <UiAlertDialogAction @click="runPending">{{ $t('confirm') }}</UiAlertDialogAction>
      </UiAlertDialogFooter>
    </UiAlertDialogContent>
  </UiAlertDialog>
</template>
