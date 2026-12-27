<script setup lang="ts">
import { Ellipsis, Heart, MessageCircle, Trash2 } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import type { Post, PostComment } from '@sdk/client/usr'

const props = defineProps<{ post: Post; selfId: number }>()
const emit = defineEmits<{ updated: [visibility: string, audienceIds: number[]]; removed: [id: number]; changed: [] }>()

const { t, locale } = useI18n()
const app = useAppStore()
const contact = useContactStore()

const liked = ref(props.post.likedByMe)
const likeCount = ref(props.post.likeCount)
const commentCount = ref(props.post.commentCount)
const visibility = ref(props.post.visibility)

const visibilityOpen = ref(false)
const removeOpen = ref(false)
const removeLoading = ref(false)
const likeLoading = ref(false)

const commentsOpen = ref(false)
const comments = ref<PostComment[]>([])
const commentsPage = ref(0)
const commentsTotal = ref(0)
const commentsLoading = ref(false)
const commentText = ref('')
const commentSending = ref(false)

watch(
  () => props.post,
  (post) => {
    liked.value = post.likedByMe
    likeCount.value = post.likeCount
    commentCount.value = post.commentCount
    visibility.value = post.visibility
  },
)

const isSelf = computed(() => props.post.author.id === props.selfId)
const authorInitial = computed(() => (props.post.author.nickname || '?').slice(0, 1).toUpperCase())
const authorLink = computed<RouteLocationRaw>(() =>
  isSelf.value ? { name: 'settings' } : { name: 'user', params: { id: props.post.author.id } },
)

const visibilityLabel = computed(() => t(`moments.visibility.${visibility.value}`))

const relativeTime = computed(() => {
  const date = new Date(props.post.createdAt)
  if (Number.isNaN(date.getTime())) return ''
  const diff = date.getTime() - Date.now()
  const rtf = new Intl.RelativeTimeFormat(locale.value, { numeric: 'auto' })
  const minutes = Math.round(diff / 60_000)
  if (Math.abs(minutes) < 60) return rtf.format(minutes, 'minute')
  const hours = Math.round(minutes / 60)
  if (Math.abs(hours) < 24) return rtf.format(hours, 'hour')
  const days = Math.round(hours / 24)
  if (Math.abs(days) < 30) return rtf.format(days, 'day')
  return date.toLocaleDateString(locale.value, { year: 'numeric', month: 'short', day: 'numeric' })
})

const absoluteTime = computed(() => {
  const date = new Date(props.post.createdAt)
  return Number.isNaN(date.getTime()) ? '' : date.toLocaleString(locale.value)
})

function commentInitial(comment: PostComment): string {
  return (comment.user.nickname || '?').slice(0, 1).toUpperCase()
}

function canDeleteComment(comment: PostComment): boolean {
  return comment.user.id === props.selfId || props.post.author.id === props.selfId
}

async function toggleLike() {
  if (likeLoading.value) return
  likeLoading.value = true
  const next = !liked.value
  try {
    if (next) await api.post.like(props.post.id, { meta: { silent: true } })
    else await api.post.unlike(props.post.id, { meta: { silent: true } })
    liked.value = next
    likeCount.value = Math.max(0, likeCount.value + (next ? 1 : -1))
  } catch {
    toast.error(t('moments.like.failed'))
  } finally {
    likeLoading.value = false
  }
}

async function loadComments(reset = false) {
  if (commentsLoading.value) return
  if (reset) {
    commentsPage.value = 0
    comments.value = []
    commentsTotal.value = 0
  }
  commentsLoading.value = true
  try {
    const next = commentsPage.value + 1
    const data = await api.post.listPostComments(props.post.id, { page: next, size: 20 }, { meta: { silent: true } })
    commentsPage.value = next
    commentsTotal.value = data.total
    const incoming = data.content ?? []
    if (next === 1) comments.value = [...incoming]
    else {
      const seen = new Set(comments.value.map((c) => c.id))
      comments.value.push(...incoming.filter((c) => !seen.has(c.id)))
    }
  } catch {
    toast.error(t('moments.comments.load.failed'))
  } finally {
    commentsLoading.value = false
  }
}

watch(
  () => contact.profileRevision,
  () => {
    if (commentsOpen.value && !commentsLoading.value) void loadComments(true)
  },
)

function toggleComments() {
  commentsOpen.value = !commentsOpen.value
  if (commentsOpen.value && !commentsPage.value) void loadComments(true)
}

async function submitComment() {
  const text = commentText.value.trim()
  if (!text || commentSending.value) return
  commentSending.value = true
  try {
    const created = await api.post.createPostComment(props.post.id, { content: text }, { meta: { silent: true } })
    comments.value = [...comments.value, created]
    commentsTotal.value += 1
    commentCount.value += 1
    commentText.value = ''
  } catch {
    toast.error(t('moments.comment.failed'))
  } finally {
    commentSending.value = false
  }
}

async function removeComment(comment: PostComment) {
  try {
    await api.post.deletePostComment(props.post.id, comment.id, { meta: { silent: true } })
    comments.value = comments.value.filter((c) => c.id !== comment.id)
    commentsTotal.value = Math.max(0, commentsTotal.value - 1)
    commentCount.value = Math.max(0, commentCount.value - 1)
  } catch {
    toast.error(t('moments.comment.delete.failed'))
  }
}

async function removePost() {
  if (removeLoading.value) return
  removeLoading.value = true
  try {
    await api.post.remove(props.post.id, { meta: { silent: true } })
    removeOpen.value = false
    toast.success(t('moments.deleted'))
    emit('removed', props.post.id)
  } catch {
    toast.error(t('moments.delete.failed'))
  } finally {
    removeLoading.value = false
  }
}

function onVisibilityUpdated(next: string, audienceIds: number[]) {
  visibility.value = next
  emit('updated', next, audienceIds)
}
</script>

<template>
  <article
    class="overflow-hidden rounded-2xl border bg-card transition-[border-color,box-shadow] duration-200 hover:border-border"
  >
    <div class="flex items-start gap-3 px-4 pt-4">
      <NuxtLink :to="authorLink" class="shrink-0">
        <UiAvatar class="size-10 border">
          <UiAvatarImage v-if="props.post.author.avatar" :src="app.mediaUrl(props.post.author.avatar)" alt="" />
          <UiAvatarFallback class="font-heading">{{ authorInitial }}</UiAvatarFallback>
        </UiAvatar>
      </NuxtLink>
      <div class="min-w-0 flex-1">
        <div class="flex items-center gap-2">
          <NuxtLink :to="authorLink" class="truncate text-sm font-semibold hover:underline">
            {{ props.post.author.nickname }}
          </NuxtLink>
          <UiBadge v-if="isSelf" variant="secondary" class="shrink-0">{{ visibilityLabel }}</UiBadge>
        </div>
        <p class="text-xs text-muted-foreground" :title="absoluteTime">{{ relativeTime }}</p>
      </div>
      <UiDropdownMenu v-if="isSelf">
        <UiDropdownMenuTrigger as-child>
          <UiButton variant="ghost" size="icon" class="size-10 shrink-0" :aria-label="$t('action')">
            <Ellipsis class="size-4" />
          </UiButton>
        </UiDropdownMenuTrigger>
        <UiDropdownMenuContent align="end">
          <UiDropdownMenuItem @click="visibilityOpen = true">
            {{ $t('moments.visibility.edit') }}
          </UiDropdownMenuItem>
          <UiDropdownMenuItem class="text-destructive" @click="removeOpen = true">
            <Trash2 class="size-4" />{{ $t('remove') }}
          </UiDropdownMenuItem>
        </UiDropdownMenuContent>
      </UiDropdownMenu>
    </div>

    <div class="px-4 pt-3">
      <p v-if="props.post.content" class="whitespace-pre-wrap break-words text-sm leading-relaxed">
        {{ props.post.content }}
      </p>
      <div v-if="props.post.attachments.length" class="mt-3">
        <MediaGallery :items="props.post.attachments" />
      </div>
    </div>

    <div class="flex items-center gap-1 px-2 py-2">
      <button
        type="button"
        class="flex min-h-10 items-center gap-1.5 rounded-lg px-2.5 text-sm transition-[background-color,color,transform] duration-150 hover:bg-muted active:scale-95"
        :class="liked ? 'text-primary' : 'text-muted-foreground'"
        :aria-pressed="liked"
        :disabled="likeLoading"
        @click="toggleLike"
      >
        <Heart class="size-4 transition-transform duration-200" :class="liked ? 'anim-pop fill-current' : ''" />
        <span class="tabular-nums">{{ likeCount }}</span>
      </button>
      <button
        type="button"
        class="flex min-h-10 items-center gap-1.5 rounded-lg px-2.5 text-sm text-muted-foreground transition-[background-color,color,transform] duration-150 hover:bg-muted active:scale-95"
        @click="toggleComments"
      >
        <MessageCircle class="size-4" />
        <span class="tabular-nums">{{ commentCount }}</span>
      </button>
    </div>

    <Transition name="fade">
      <div v-if="commentsOpen" class="border-t bg-muted/20 px-4 py-3">
        <div v-if="commentsLoading && !comments.length" class="flex justify-center py-3">
          <UiSpinner class="size-4 text-muted-foreground" />
        </div>
        <p v-else-if="!comments.length" class="py-2 text-center text-xs text-muted-foreground">
          {{ $t('moments.comments.empty') }}
        </p>
        <ul v-else class="space-y-2.5">
          <li v-for="comment in comments" :key="comment.id" class="flex items-start gap-2">
            <UiAvatar class="size-7 shrink-0 border">
              <UiAvatarImage v-if="comment.user.avatar" :src="app.mediaUrl(comment.user.avatar)" alt="" />
              <UiAvatarFallback class="text-[10px]">{{ commentInitial(comment) }}</UiAvatarFallback>
            </UiAvatar>
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-1.5">
                <span class="truncate text-xs font-medium">{{ comment.user.nickname }}</span>
                <button
                  v-if="canDeleteComment(comment)"
                  type="button"
                  class="ml-auto shrink-0 text-[11px] text-muted-foreground hover:text-destructive"
                  @click="removeComment(comment)"
                >
                  {{ $t('remove') }}
                </button>
              </div>
              <p class="whitespace-pre-wrap break-words text-sm">{{ comment.content }}</p>
            </div>
          </li>
        </ul>
        <div v-if="comments.length < commentsTotal" class="mt-2 flex justify-center">
          <UiButton variant="ghost" size="sm" :disabled="commentsLoading" @click="loadComments()">
            {{ $t('load.more') }}
          </UiButton>
        </div>
        <div class="mt-3 flex items-center gap-2">
          <UiInput
            v-model="commentText"
            :placeholder="$t('moments.comment.placeholder')"
            maxlength="1000"
            class="h-10 transition-shadow duration-150 focus-visible:shadow-[0_0_0_3px_color-mix(in_oklch,var(--primary)_12%,transparent)]"
            @keyup.enter="submitComment"
          />
          <UiButton
            size="sm"
            class="h-10 shrink-0"
            :disabled="commentSending || !commentText.trim()"
            @click="submitComment"
          >
            {{ $t('submit') }}
          </UiButton>
        </div>
      </div>
    </Transition>

    <MomentVisibilityDialog v-model:open="visibilityOpen" :post="props.post" @updated="onVisibilityUpdated" />

    <UiAlertDialog :open="removeOpen" @update:open="(value: boolean) => (removeOpen = value)">
      <UiAlertDialogContent>
        <UiAlertDialogHeader>
          <UiAlertDialogTitle>{{ $t('moments.delete.title') }}</UiAlertDialogTitle>
          <UiAlertDialogDescription>{{ $t('moments.delete.desc') }}</UiAlertDialogDescription>
        </UiAlertDialogHeader>
        <UiAlertDialogFooter>
          <UiAlertDialogCancel>{{ $t('cancel') }}</UiAlertDialogCancel>
          <UiAlertDialogAction :disabled="removeLoading" @click="removePost">{{ $t('remove') }}</UiAlertDialogAction>
        </UiAlertDialogFooter>
      </UiAlertDialogContent>
    </UiAlertDialog>
  </article>
</template>
