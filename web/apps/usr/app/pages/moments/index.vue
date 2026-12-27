<script setup lang="ts">
import { PenLine, RefreshCw } from '@lucide/vue'
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { api } from '@sdk/client/usr'
import type { Post } from '@sdk/client/usr'

definePageMeta({
  name: 'moments',
})

const { t } = useI18n()
const selfId = computed(() => useAuthStore().id)
const contact = useContactStore()

const posts = ref<Post[]>([])
const loading = ref(false)
const loadingMore = ref(false)
const hasMore = ref(false)
const failed = ref(false)
const scrollEl = ref<HTMLElement | null>(null)
const pullDistance = ref(0)
let feedSeq = 0

async function refresh() {
  if (loading.value) return
  const seq = ++feedSeq
  loading.value = true
  failed.value = false
  try {
    const data = await api.post.list({ limit: 20 })
    if (seq !== feedSeq) return
    posts.value = data.content ?? []
    hasMore.value = !!data.hasMore
  } catch {
    if (seq === feedSeq) failed.value = true
  } finally {
    if (seq === feedSeq) loading.value = false
  }
}

watch(
  () => contact.profileRevision,
  () => {
    void refresh()
  },
)

async function loadMore() {
  if (loading.value || loadingMore.value || !hasMore.value) return
  const seq = feedSeq
  const last = posts.value.at(-1)
  loadingMore.value = true
  try {
    const data = await api.post.list({ before: last?.id, limit: 20 })
    if (seq !== feedSeq) return
    const seen = new Set(posts.value.map((p) => p.id))
    posts.value.push(...(data.content ?? []).filter((p) => !seen.has(p.id)))
    hasMore.value = !!data.hasMore
  } catch {
    if (seq === feedSeq) toast.error(t('moments.load.failed'))
  } finally {
    loadingMore.value = false
  }
}

function onPostUpdated(id: number, visibility: string, audienceIds: number[]) {
  const post = posts.value.find((p) => p.id === id)
  if (post) {
    post.visibility = visibility
    post.audienceIds = audienceIds
  }
}

function onPostRemoved(id: number) {
  posts.value = posts.value.filter((p) => p.id !== id)
}

let lastFocusRefresh = 0
function onFocus() {
  if (document.visibilityState !== 'visible') return
  const now = Date.now()
  if (now - lastFocusRefresh < 1000) return
  lastFocusRefresh = now
  void refresh()
}

let touchStartY = 0
let pulling = false
function onTouchStart(event: TouchEvent) {
  const el = scrollEl.value
  if (el && el.scrollTop <= 0) {
    touchStartY = event.touches[0]?.clientY ?? 0
    pulling = true
  } else {
    pulling = false
  }
}
function onTouchMove(event: TouchEvent) {
  if (!pulling) return
  const dy = Math.max(0, (event.touches[0]?.clientY ?? 0) - touchStartY)
  pullDistance.value = Math.min(72, dy)
}
function onTouchEnd() {
  if (!pulling) return
  pulling = false
  const shouldRefresh = pullDistance.value >= 56
  pullDistance.value = 0
  if (shouldRefresh) void refresh()
}

function onScroll() {
  const el = scrollEl.value
  if (!el) return
  if (el.scrollTop + el.clientHeight >= el.scrollHeight - 120) void loadMore()
}

onMounted(() => {
  window.addEventListener('focus', onFocus)
  document.addEventListener('visibilitychange', onFocus)
  void refresh()
})

onBeforeUnmount(() => {
  window.removeEventListener('focus', onFocus)
  document.removeEventListener('visibilitychange', onFocus)
})
</script>

<template>
  <div
    ref="scrollEl"
    class="h-full overflow-y-auto"
    @scroll="onScroll"
    @touchstart.passive="onTouchStart"
    @touchmove.passive="onTouchMove"
    @touchend="onTouchEnd"
  >
    <div
      class="mx-auto flex w-full max-w-[640px] flex-col gap-4 px-4 py-5 md:pr-4 md:pl-14"
      :style="{ paddingTop: `calc(1.25rem + ${pullDistance}px)` }"
    >
      <div class="flex items-end justify-between gap-3">
        <div>
          <h1 class="font-heading text-2xl font-semibold tracking-tight">{{ $t('urls.moments') }}</h1>
          <p class="mt-0.5 text-sm text-muted-foreground">{{ $t('moments.desc') }}</p>
        </div>
        <div class="flex items-center gap-2">
          <UiButton variant="ghost" size="icon" class="size-10" :aria-label="$t('refresh')" @click="refresh">
            <RefreshCw
              class="size-4 transition-transform duration-300"
              :class="loading ? 'animate-spin' : 'hover:rotate-45'"
            />
          </UiButton>
          <UiButton as-child class="h-10">
            <NuxtLink :to="{ name: 'moments-new' }"> <PenLine class="size-4" />{{ $t('moments.publish') }} </NuxtLink>
          </UiButton>
        </div>
      </div>

      <Transition name="fade">
        <div v-if="pullDistance > 0" class="flex justify-center text-xs text-muted-foreground">
          {{ pullDistance >= 56 ? $t('moments.release.refresh') : $t('moments.pull.refresh') }}
        </div>
      </Transition>

      <div v-if="loading && !posts.length" class="flex justify-center py-12">
        <UiSpinner class="size-6 text-primary" />
      </div>
      <div
        v-else-if="failed && !posts.length"
        class="flex flex-col items-center gap-3 rounded-2xl border bg-card px-6 py-12 text-center"
      >
        <p class="text-sm text-muted-foreground">{{ $t('moments.load.failed') }}</p>
        <UiButton variant="outline" @click="refresh">{{ $t('refresh') }}</UiButton>
      </div>
      <div
        v-else-if="!posts.length"
        class="flex flex-col items-center gap-2 rounded-2xl border bg-card px-6 py-12 text-center"
      >
        <p class="font-heading text-lg font-semibold">{{ $t('moments.empty.title') }}</p>
        <p class="text-sm text-muted-foreground">{{ $t('moments.empty.desc') }}</p>
      </div>
      <template v-else>
        <MomentCard
          v-for="(post, index) in posts"
          :key="post.id"
          class="anim-list-in"
          :style="{ '--i': Math.min(index, 8) }"
          :post="post"
          :self-id="selfId"
          @updated="(visibility: string, audienceIds: number[]) => onPostUpdated(post.id, visibility, audienceIds)"
          @removed="onPostRemoved"
        />
        <div v-if="loadingMore" class="flex justify-center py-3">
          <UiSpinner class="size-5 text-primary" />
        </div>
        <div v-else-if="hasMore" class="flex justify-center py-3">
          <UiButton variant="ghost" size="sm" @click="loadMore">{{ $t('load.more') }}</UiButton>
        </div>
        <p v-else class="py-2 text-center text-xs text-muted-foreground">{{ $t('moments.reached.end') }}</p>
      </template>
    </div>
  </div>
</template>
