<script setup lang="ts">
import { User, UserIn, UsersPage, api } from '@sdk/client/adm'
import type { TargetPasswordIn } from '@sdk/client/adm'
import { clampPageAfterRemoval } from '~/lib/page'

definePageMeta({
  name: 'user',
})

const app = useAppStore()
app.$load()

const { mdAndDown } = useVDisplay()
const { t } = useI18n()
const snackbar = useSnackBar()

const queries = ref({ page: 1, size: 20, column: 'id', desc: true })
const banFilter = ref<'all' | 'banned' | 'active'>('all')

const filterItems = computed(() => [
  { value: 'all', title: t('user.filter.all') },
  { value: 'banned', title: t('user.filter.banned') },
  { value: 'active', title: t('user.filter.active') },
])

const listParams = computed(() => ({
  ...queries.value,
  banned: banFilter.value === 'all' ? undefined : banFilter.value === 'banned',
}))

const { mi, mo, sc, su, reset } = useCrud({ ...inst(UserIn), id: 0 })
const { loading, data, send } = useWatcher(() => api.user.list(listParams.value), [() => ({ ...listParams.value })], {
  immediate: true,
  debounce: 200,
  abortLast: true,
  initialData: inst(UsersPage),
})

watch(banFilter, () => {
  queries.value.page = 1
})

const { loading: creating, send: create } = useRequest(
  () => api.user.create({ username: mi.value.username, password: mi.value.password }),
  { immediate: false },
).onSuccess(() => {
  reset()
  send()
})
const { loading: updating, send: update } = useRequest(
  () => api.user.update(mo.value.id, { username: mo.value.username }),
  { immediate: false },
).onSuccess(() => {
  reset()
  send()
})
const { loading: removing, send: remove } = useRequest(() => api.user.remove(mo.value.id), {
  immediate: false,
}).onSuccess(() => {
  removeOpen.value = false
  const remaining = Math.max(0, (data.value?.total ?? 1) - 1)
  queries.value.page = clampPageAfterRemoval(queries.value.page, remaining, queries.value.size)
  send()
})

const removeOpen = ref(false)
const infoOpen = ref(false)
const infoItem = ref<User>(inst(User))

const resetOpen = ref(false)
const resetResult = ref('')
const resetTarget = ref<User>(inst(User))
const { loading: resetting, send: resetPassword } = useRequest(
  (body: TargetPasswordIn) => api.user.resetUserPassword(resetTarget.value.id, body),
  { immediate: false },
).onSuccess(({ data }) => {
  resetResult.value = data.password
})

function askReset(item: User) {
  resetTarget.value = item
  resetResult.value = ''
  resetOpen.value = true
}

// ---- ban / unban ----
const banOpen = ref(false)
const banTarget = ref<User>(inst(User))
const banReason = ref('')
const banError = ref('')
const { loading: banning, send: ban } = useRequest(
  () => api.user.ban(banTarget.value.id, { reason: banReason.value.trim() }),
  { immediate: false },
)
  .onSuccess(() => {
    banOpen.value = false
    snackbar.success(t('ban.success'))
    const remaining =
      banFilter.value === 'active' ? Math.max(0, (data.value?.total ?? 1) - 1) : (data.value?.total ?? 0)
    queries.value.page = clampPageAfterRemoval(queries.value.page, remaining, queries.value.size)
    send()
  })
  .onError(() => {
    snackbar.error(t('ban.failed'))
  })

function askBan(item: User) {
  banTarget.value = item
  banReason.value = ''
  banError.value = ''
  banOpen.value = true
}

function confirmBan() {
  const reason = banReason.value.trim()
  if (!reason) {
    banError.value = t('ban.reason.required')
    return
  }
  if (reason.length > 255) {
    banError.value = t('va.max', { v: 255 })
    return
  }
  banError.value = ''
  ban()
}

const unbanOpen = ref(false)
const unbanTarget = ref<User>(inst(User))
const { loading: unbanning, send: unban } = useRequest(() => api.user.unban(unbanTarget.value.id), {
  immediate: false,
})
  .onSuccess(() => {
    unbanOpen.value = false
    snackbar.success(t('bans.unban.success'))
    const remaining =
      banFilter.value === 'banned' ? Math.max(0, (data.value?.total ?? 1) - 1) : (data.value?.total ?? 0)
    queries.value.page = clampPageAfterRemoval(queries.value.page, remaining, queries.value.size)
    send()
  })
  .onError(() => {
    snackbar.error(t('bans.unban.failed'))
  })

function askUnban(item: User) {
  unbanTarget.value = item
  unbanOpen.value = true
}

// ---- friends drawer ----
const friendsOpen = ref(false)
const friendsTarget = ref<User>(inst(User))
function showFriends(item: User) {
  friendsTarget.value = item
  friendsOpen.value = true
}

const headers = computed(() =>
  [
    { title: t('model.id'), key: 'id', sortable: true },
    { title: t('user.username'), key: 'username', sortable: true },
    { title: t('user.status'), key: 'status', sortable: false },
    { title: t('user.avatar'), key: 'avatar', sortable: false },
    { key: 'actions', sortable: false, align: 'end' as const },
  ].filter((h) => !(mdAndDown.value && h.key === 'id')),
)

function edit(item: User) {
  mo.value = cpm({ ...item, password: '' }) as typeof mo.value
  su.value = true
}
function showInfo(item: User) {
  infoItem.value = item
  infoOpen.value = true
}
function askRemove(item: User) {
  mo.value = cpm({ ...item, password: '' }) as typeof mo.value
  removeOpen.value = true
}
</script>

<template>
  <ComCtl :loading="[loading, resetting, banning, unbanning]" class="flex w-full flex-col gap-4 p-2 lg:p-3">
    <AppPageHeader icon="mdi-account-group" :title="$t('urls.user')" :description="$t('user.desc')" :count="data.total">
      <template #actions>
        <VSelect
          v-model="banFilter"
          :items="filterItems"
          item-title="title"
          item-value="value"
          :label="$t('user.filter.label')"
          variant="outlined"
          density="compact"
          hide-details
          class="min-w-[160px]"
        />
        <VBtn color="primary" prepend-icon="mdi-plus" class="text-none" @click="sc = true">{{ $t('create') }}</VBtn>
      </template>
    </AppPageHeader>

    <VCard border rounded="lg" class="flex-1 min-h-0 overflow-hidden">
      <VDataTableServer
        v-model:items-per-page="queries.size"
        v-model:page="queries.page"
        :headers="headers"
        :items="data.content"
        :items-length="data.total"
        :items-per-page-options="[10, 20, 50, 100]"
        :loading="loading || removing"
        no-data-text="no.data"
        class="adm-table"
        height="100%"
        fixed-header
        density="comfortable"
        hover
        @update:options="({ sortBy }) => vtables.sort(queries, sortBy)"
      >
        <template #[`item.id`]="{ item }"
          ><span class="tabular-nums">{{ item.id }}</span></template
        >
        <template #[`item.username`]="{ item }">{{ item.username }}</template>
        <template #[`item.status`]="{ item }">
          <VChip v-if="item.is_banned" size="small" color="error" variant="tonal" prepend-icon="mdi-account-cancel">
            {{ $t('user.status.banned') }}
          </VChip>
          <VChip v-else size="small" color="success" variant="tonal">{{ $t('user.status.normal') }}</VChip>
        </template>
        <template #[`item.avatar`]="{ item }">
          <VAvatar size="36" rounded="lg" color="primary" variant="tonal" class="overflow-hidden">
            <VxImg v-if="item.avatar" :src="app.mediaUrl(item.avatar)" cover />
            <span v-else class="text-body-medium font-weight-bold">{{
              (item.username || '?').slice(0, 1).toUpperCase()
            }}</span>
          </VAvatar>
        </template>
        <template #[`item.actions`]="{ item }">
          <div class="flex items-center justify-end gap-1">
            <AppIconBtn icon="mdi-account-multiple-outline" :tooltip="$t('user.friends')" @click="showFriends(item)" />
            <AppIconBtn icon="mdi-pencil" :tooltip="$t('update')" @click="edit(item)" />
            <AppIconBtn icon="mdi-lock-reset" :tooltip="$t('reset.password')" @click="askReset(item)" />
            <AppIconBtn icon="mdi-information" :tooltip="$t('info')" @click="showInfo(item)" />
            <AppIconBtn
              v-if="item.is_banned"
              icon="mdi-account-check"
              tone="success"
              :tooltip="$t('user.unban')"
              @click="askUnban(item)"
            />
            <AppIconBtn v-else icon="mdi-account-cancel" tone="error" :tooltip="$t('user.ban')" @click="askBan(item)" />
            <AppIconBtn icon="mdi-delete" tone="error" :tooltip="$t('remove')" @click="askRemove(item)" />
          </div>
        </template>
      </VDataTableServer>
    </VCard>

    <AppModal v-model="sc" :title="$t('create')" icon="mdi-plus" no-footer>
      <FormUser v-model="mi" :loading="creating" @submit="create" />
    </AppModal>

    <AppModal v-model="su" :title="$t('update')" icon="mdi-pencil" no-footer>
      <FormUser v-model="mo" :loading="updating" :show-password="false" @submit="update" />
    </AppModal>

    <AppModal v-model="infoOpen" :title="$t('info')" icon="mdi-information" no-footer>
      <AppRecordInfo :info="infoItem" />
    </AppModal>

    <AppModal
      v-model="banOpen"
      :title="$t('ban.dialog.title')"
      :description="$t('ban.dialog.desc')"
      icon="mdi-account-cancel"
      tone="error"
      :confirm-text="$t('ban.confirm')"
      :loading="banning"
      @confirm="confirmBan"
    >
      <VTextField
        v-model="banReason"
        :label="$t('ban.reason.label')"
        :error-messages="banError"
        maxlength="255"
        counter="255"
        variant="outlined"
        density="comfortable"
        autofocus
      />
    </AppModal>

    <AppModal
      v-model="unbanOpen"
      :title="$t('bans.unban.title')"
      :description="$t('bans.unban.confirm')"
      icon="mdi-account-check"
      :confirm-text="$t('user.unban')"
      :loading="unbanning"
      @confirm="unban"
    />

    <AppResetPassword
      v-model="resetOpen"
      :loading="resetting"
      :result="resetResult"
      @confirm="(password) => resetPassword({ password })"
    />

    <AppModal
      v-model="removeOpen"
      :title="$t('dialog')"
      :description="$t('dialog.desc')"
      icon="mdi-delete"
      tone="error"
      :confirm-text="$t('remove')"
      :loading="removing"
      @cancel="removeOpen = false"
      @confirm="remove"
    />

    <UserFriendsDrawer v-model:open="friendsOpen" :user-id="friendsTarget.id" :username="friendsTarget.username" />
  </ComCtl>
</template>
