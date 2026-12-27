<script setup lang="ts">
import {
  AtSign,
  Check,
  Copy,
  Crown,
  LogOut,
  Pencil,
  RefreshCw,
  Share2,
  Shield,
  Tag,
  Trash2,
  UserMinus,
  UserPlus,
} from '@lucide/vue'
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import type { ConversationDetail, GroupRoleIn, PublicUser } from '@sdk/client/usr'
import { IMAGE_ACCEPT, prepareImageFile } from '~/lib/image'
import { avatarMaxMB, formatBytes, uploadErrorHint } from '~/lib/upload'
import { groupTagClass, groupTagLabel } from '~/lib/groupTag'

const props = defineProps<{ detail: ConversationDetail }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ mention: [user: PublicUser] }>()

const { t } = useI18n()
const app = useAppStore()
const chat = useChatStore()
const selfId = computed(() => useAuthStore().id)

const role = computed(() => props.detail.role || props.detail.group?.role || 'member')
const AVATAR_INPUT_MAX_BYTES = 10 * 1024 * 1024
const avatarMaxBytes = computed(() => avatarMaxMB(app.cfg) * 1024 * 1024)
const members = computed(() => props.detail.members ?? [])
const memberIds = computed(() => members.value.map((m) => m.user.id))
const groupInfo = computed(() => props.detail.group)
const isOwner = computed(() => role.value === 'owner')
const canManage = computed(() => role.value === 'owner' || role.value === 'admin')

const name = ref(props.detail.title)
const avatar = ref(props.detail.avatar)
const nameEditing = ref(false)
const nameSaving = ref(false)
const nameInput = ref<HTMLInputElement | null>(null)
const inviteCode = computed(() => props.detail.group?.inviteCode ?? '')
const inviteLink = computed(() => app.inviteLink(inviteCode.value))
const announcement = computed(() => props.detail.group?.announcement ?? '')

const addOpen = ref(false)
const settingsSaving = ref(false)
const avatarUploading = ref(false)
const avatarInput = ref<HTMLInputElement | null>(null)
const cropOpen = ref(false)
const cropSrc = ref('')
const cropSize = ref({ width: 0, height: 0 })
const announcementEditing = ref(false)
const announcementDraft = ref('')
const announcementSaving = ref(false)
const canShare = ref(false)
const pending = ref<{ title: string; description: string; run: () => Promise<void> } | null>(null)
const pendingOpen = ref(false)
const tagOpen = ref(false)
const tagTarget = ref<{ userId: number; tag: string } | null>(null)
const tagName = ref('')
const tagSaving = ref(false)

watch(
  () => props.detail,
  (detail) => {
    if (!nameEditing.value) name.value = detail.title
    avatar.value = detail.avatar
  },
  { deep: true },
)

onMounted(() => {
  canShare.value = typeof navigator !== 'undefined' && typeof navigator.share === 'function'
})

async function refresh() {
  await chat.$loadDetail(props.detail.id, true).catch(() => undefined)
  await chat.$syncNow().catch(() => undefined)
}

function onInvited() {
  void chat.$loadDetail(props.detail.id, true).catch(() => undefined)
}

async function beginEditName() {
  if (!isOwner.value) return
  name.value = props.detail.title
  nameEditing.value = true
  await nextTick()
  nameInput.value?.focus()
  nameInput.value?.select()
}

function cancelEditName() {
  nameEditing.value = false
  name.value = props.detail.title
}

function onNameBlur() {
  if (!nameEditing.value || nameSaving.value) return
  cancelEditName()
}

async function saveName() {
  if (nameSaving.value) return
  const trimmed = name.value.trim()
  if (trimmed.length < 1 || trimmed.length > 60) {
    toast.error(t('group.name.invalid'))
    return
  }
  if (trimmed === props.detail.title) {
    cancelEditName()
    return
  }
  nameSaving.value = true
  try {
    await api.group.update(props.detail.id, { name: trimmed }, { meta: { silent: true } })
    nameEditing.value = false
    toast.success(t('group.updated'))
    await refresh()
  } catch {
    toast.error(t('group.update.failed'))
  } finally {
    nameSaving.value = false
  }
}

type GroupSettings = {
  muteAll: boolean
  recallAdmin: boolean
  editAdmin: boolean
}

function currentSettings(): GroupSettings {
  const info = props.detail.group
  return {
    muteAll: !!info?.muteAll,
    recallAdmin: !!info?.recallAdmin,
    editAdmin: !!info?.editAdmin,
  }
}

async function saveSettings(patch: Partial<GroupSettings>) {
  if (settingsSaving.value) return
  settingsSaving.value = true
  try {
    await api.group.updateGroupSettings(props.detail.id, { ...currentSettings(), ...patch }, { meta: { silent: true } })
    toast.success(t('group.settings.updated'))
    await refresh()
  } catch {
    toast.error(t('group.settings.failed'))
  } finally {
    settingsSaving.value = false
  }
}

function startAnnouncementEdit() {
  announcementDraft.value = announcement.value
  announcementEditing.value = true
}

function cancelAnnouncementEdit() {
  announcementEditing.value = false
  announcementDraft.value = ''
}

async function saveAnnouncement() {
  if (announcementSaving.value) return
  announcementSaving.value = true
  try {
    await api.group.updateGroupAnnouncement(
      props.detail.id,
      { announcement: announcementDraft.value.trim() },
      { meta: { silent: true } },
    )
    toast.success(t('group.announcement.saved'))
    announcementEditing.value = false
    announcementDraft.value = ''
    await refresh()
  } catch {
    toast.error(t('group.announcement.failed'))
  } finally {
    announcementSaving.value = false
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
  const prepared = await prepareImageFile(file, {
    maxSize: AVATAR_INPUT_MAX_BYTES,
    maxDimension: 4096,
  })
  if ('error' in prepared) {
    toast.error(
      prepared.error === 'type'
        ? t('avatar.invalid.type')
        : prepared.error === 'size'
          ? t('avatar.invalid.size', { size: AVATAR_INPUT_MAX_BYTES / 1024 / 1024 })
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
  if (file.size > avatarMaxBytes.value) {
    toast.error(t('upload.too.large', { size: formatBytes(avatarMaxBytes.value) }))
    return
  }
  avatarUploading.value = true
  try {
    const detail = await api.group.uploadGroupAvatar(props.detail.id, { file }, { meta: { silent: true } })
    avatar.value = detail.avatar
    toast.success(t('group.updated'))
    await refresh()
  } catch (err) {
    const hint = uploadErrorHint(err, avatarMaxBytes.value)
    toast.error(hint ? t(hint.key, hint.params ?? {}) : t('upload.failed'))
  } finally {
    avatarUploading.value = false
  }
}

function ask(title: string, description: string, run: () => Promise<void>) {
  pending.value = { title, description, run }
  pendingOpen.value = true
}

async function runPending() {
  const action = pending.value
  if (!action) return
  pending.value = null
  pendingOpen.value = false
  try {
    await action.run()
  } catch {
    toast.error(t('group.action.failed'))
  }
}

function openTag(userId: number, current: string) {
  tagTarget.value = { userId, tag: current }
  tagName.value = current
  tagOpen.value = true
}

async function saveTag() {
  const target = tagTarget.value
  if (!target || tagSaving.value) return
  const tag = tagName.value.trim()
  if ([...tag].length > 20) {
    toast.error(t('group.tag.invalid'))
    return
  }
  tagSaving.value = true
  try {
    await api.group.setGroupMemberTag(props.detail.id, target.userId, { tag }, { meta: { silent: true } })
    tagOpen.value = false
    toast.success(t('group.tag.updated'))
    await refresh()
  } catch {
    toast.error(t('group.action.failed'))
  } finally {
    tagSaving.value = false
  }
}

function removeMember(userId: number) {
  ask(t('group.member.remove.title'), t('group.member.remove.desc'), async () => {
    await api.group.removeGroupMember(props.detail.id, userId, { meta: { silent: true } })
    toast.success(t('group.member.removed'))
    await refresh()
  })
}

function setRole(userId: number, next: 'admin' | 'member') {
  ask(next === 'admin' ? t('group.role.set.admin') : t('group.role.set.member'), t('group.role.desc'), async () => {
    const data: GroupRoleIn = { role: next }
    await api.group.setGroupMemberRole(props.detail.id, userId, data, { meta: { silent: true } })
    toast.success(t('group.role.updated'))
    await refresh()
  })
}

function transferOwner(userId: number) {
  ask(t('group.owner.transfer.title'), t('group.owner.transfer.desc'), async () => {
    await api.group.transferGroupOwner(props.detail.id, { userId }, { meta: { silent: true } })
    toast.success(t('group.owner.transferred'))
    await refresh()
  })
}

function leave() {
  if (isOwner.value) return
  ask(t('group.leave.title'), t('group.leave.desc'), async () => {
    await api.group.leave(props.detail.id, { meta: { silent: true } })
    open.value = false
    toast.success(t('group.left'))
    await navigateTo({ name: 'chats' })
  })
}

function dissolve() {
  ask(t('group.dissolve.title'), t('group.dissolve.desc'), async () => {
    await api.group.dissolve(props.detail.id, { meta: { silent: true } })
    open.value = false
    toast.success(t('group.dissolved'))
    await navigateTo({ name: 'chats' })
  })
}

async function rotateCode() {
  try {
    await api.group.rotateGroupCode(props.detail.id, { meta: { silent: true } })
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

function canTag(userId: number, targetRole: string): boolean {
  if (!canManage.value || userId === selfId.value) return false
  if (role.value === 'owner') return targetRole !== 'owner'
  if (role.value === 'admin') return targetRole === 'member'
  return false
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
              <div class="flex min-w-0 items-center gap-1">
                <template v-if="isOwner">
                  <input
                    v-if="nameEditing"
                    ref="nameInput"
                    v-model="name"
                    class="min-w-0 flex-1 border-b border-primary bg-transparent py-0.5 text-base font-medium outline-none disabled:opacity-60"
                    maxlength="60"
                    :disabled="nameSaving"
                    @keydown.enter.prevent="saveName"
                    @keydown.esc.prevent="cancelEditName"
                    @blur="onNameBlur"
                  />
                  <button
                    v-else
                    type="button"
                    class="min-w-0 truncate text-left text-base font-medium transition-colors hover:text-primary"
                    @click="beginEditName"
                  >
                    {{ detail.title }}
                  </button>
                </template>
                <span v-else class="min-w-0 truncate text-base font-medium">{{ detail.title }}</span>
                <Pencil v-if="isOwner && !nameEditing" class="size-3.5 shrink-0 text-muted-foreground" />
              </div>
              <p class="text-xs text-muted-foreground">{{ $t('group.members.count', { count: members.length }) }}</p>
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
        </section>

        <section class="space-y-2">
          <div class="flex items-center justify-between gap-2">
            <h3 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
              {{ $t('group.members') }}
            </h3>
            <UiButton v-if="canManage" variant="outline" size="xs" @click="addOpen = true">
              <UserPlus class="size-3.5" />{{ $t('group.members.add') }}
            </UiButton>
          </div>
          <ul class="divide-y rounded-lg border">
            <UiContextMenu v-for="member in members" :key="member.user.id">
              <UiContextMenuTrigger as-child>
                <li class="flex items-center gap-2 px-3 py-2.5">
                  <UiAvatar class="size-9 shrink-0 border">
                    <UiAvatarImage v-if="member.user.avatar" :src="app.mediaUrl(member.user.avatar)" alt="" />
                    <UiAvatarFallback>{{ (member.user.nickname || '?').slice(0, 1).toUpperCase() }}</UiAvatarFallback>
                  </UiAvatar>
                  <div class="flex min-w-0 flex-1 items-center gap-1.5">
                    <span class="min-w-0 truncate text-sm font-medium">{{ member.user.nickname }}</span>
                    <span
                      class="inline-flex shrink-0 items-center gap-0.5 rounded-full px-1.5 py-px text-[10px] font-medium"
                      :class="groupTagClass(member.role)"
                    >
                      <Crown v-if="member.role === 'owner'" class="size-3" />
                      <Shield v-else-if="member.role === 'admin'" class="size-3" />
                      {{ groupTagLabel(t, member.role, member.tag) }}
                    </span>
                  </div>
                  <div class="flex shrink-0 items-center gap-1">
                    <UiButton
                      v-if="canTag(member.user.id, member.role)"
                      variant="ghost"
                      size="icon-sm"
                      :aria-label="$t('group.tag.set')"
                      :title="$t('group.tag.set')"
                      @click="openTag(member.user.id, member.tag ?? '')"
                    >
                      <Tag class="size-4" />
                    </UiButton>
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
              </UiContextMenuTrigger>
              <UiContextMenuContent v-if="member.user.id !== selfId" class="w-44">
                <UiContextMenuItem @click="emit('mention', member.user)">
                  <AtSign class="size-4" />{{ $t('chat.menu.mention') }} {{ member.user.nickname }}
                </UiContextMenuItem>
              </UiContextMenuContent>
            </UiContextMenu>
          </ul>
        </section>

        <section v-if="isOwner" class="space-y-3 rounded-lg border p-3">
          <h3 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
            {{ $t('group.settings') }}
          </h3>
          <div class="flex items-center justify-between gap-3">
            <div class="min-w-0">
              <p class="text-sm">{{ $t('group.settings.mute.all') }}</p>
              <p class="text-xs text-muted-foreground">{{ $t('group.settings.mute.all.desc') }}</p>
            </div>
            <UiSwitch
              :model-value="!!groupInfo?.muteAll"
              :disabled="settingsSaving"
              @update:model-value="(value) => saveSettings({ muteAll: value === true })"
            />
          </div>
          <div class="flex items-center justify-between gap-3">
            <p class="text-sm">{{ $t('group.settings.recall.admin') }}</p>
            <UiSwitch
              :model-value="!!groupInfo?.recallAdmin"
              :disabled="settingsSaving"
              @update:model-value="(value) => saveSettings({ recallAdmin: value === true })"
            />
          </div>
          <div class="flex items-center justify-between gap-3">
            <p class="text-sm">{{ $t('group.settings.edit.admin') }}</p>
            <UiSwitch
              :model-value="!!groupInfo?.editAdmin"
              :disabled="settingsSaving"
              @update:model-value="(value) => saveSettings({ editAdmin: value === true })"
            />
          </div>
        </section>

        <section class="space-y-2">
          <div class="flex items-center justify-between gap-2">
            <h3 class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
              {{ $t('group.announcement') }}
            </h3>
            <UiButton v-if="canManage && !announcementEditing" variant="ghost" size="xs" @click="startAnnouncementEdit">
              <Pencil class="size-3.5" />{{ $t('group.announcement.edit') }}
            </UiButton>
          </div>
          <template v-if="canManage && announcementEditing">
            <UiTextarea v-model="announcementDraft" maxlength="1000" rows="5" />
            <div class="flex justify-end gap-2">
              <UiButton variant="outline" size="sm" :disabled="announcementSaving" @click="cancelAnnouncementEdit">
                {{ $t('cancel') }}
              </UiButton>
              <UiButton size="sm" :disabled="announcementSaving" @click="saveAnnouncement">
                {{ $t('confirm') }}
              </UiButton>
            </div>
          </template>
          <template v-else>
            <p v-if="announcement" class="whitespace-pre-wrap break-words rounded-lg bg-muted/50 p-3 text-sm">
              {{ announcement }}
            </p>
            <p v-else class="text-xs text-muted-foreground">{{ $t('group.announcement.none') }}</p>
          </template>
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

        <ChatPreferences :detail="detail" />
      </div>

      <div class="flex shrink-0 flex-wrap items-center gap-2 border-t px-4 py-3">
        <UiButton v-if="!isOwner" variant="outline" size="sm" class="whitespace-nowrap" @click="leave">
          <LogOut class="size-4" />{{ $t('group.leave') }}
        </UiButton>
        <UiButton
          v-else
          variant="outline"
          size="sm"
          class="whitespace-nowrap"
          disabled
          :title="$t('group.leave.owner.hint')"
        >
          <LogOut class="size-4" />{{ $t('group.leave.owner.hint') }}
        </UiButton>
        <UiButton v-if="isOwner" variant="destructive" size="sm" class="whitespace-nowrap sm:ml-auto" @click="dissolve">
          <Trash2 class="size-4" />{{ $t('group.dissolve') }}
        </UiButton>
      </div>
    </UiSheetContent>
  </UiSheet>

  <AddGroupMembersDialog
    v-model:open="addOpen"
    :conversation-id="detail.id"
    :member-ids="memberIds"
    @invited="onInvited"
  />

  <ImageCropDialog
    v-model:open="cropOpen"
    :src="cropSrc"
    :source-size="cropSize"
    filename-prefix="group"
    @cropped="uploadGroupAvatar"
  />

  <UiDialog v-model:open="tagOpen">
    <UiDialogContent class="sm:max-w-sm">
      <UiDialogHeader>
        <UiDialogTitle class="font-heading text-xl">{{ $t('group.tag.title') }}</UiDialogTitle>
        <UiDialogDescription>{{ $t('group.tag.desc') }}</UiDialogDescription>
      </UiDialogHeader>
      <UiInput v-model="tagName" maxlength="20" :placeholder="$t('group.tag.title')" @keyup.enter="saveTag" />
      <UiDialogFooter>
        <UiButton variant="outline" @click="tagOpen = false">{{ $t('cancel') }}</UiButton>
        <UiButton :disabled="tagSaving" @click="saveTag">{{ $t('confirm') }}</UiButton>
      </UiDialogFooter>
    </UiDialogContent>
  </UiDialog>

  <UiAlertDialog
    :open="pendingOpen"
    @update:open="
      (value: boolean) => {
        if (!value) pendingOpen = false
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
