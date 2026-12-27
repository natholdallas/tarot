<script setup lang="ts">
import { Plus, Settings2, Smile } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import type { Sticker } from '@sdk/client/usr'

const props = withDefaults(defineProps<{ disabled?: boolean }>(), { disabled: false })
const emit = defineEmits<{ send: [sticker: Sticker] }>()

const { t } = useI18n()
const app = useAppStore()
const stickers = useStickerStore()

const open = ref(false)
const managerOpen = ref(false)
const activePackId = ref<number | null>(null)

const activePack = computed(() => stickers.packs.find((pack) => pack.id === activePackId.value) ?? null)

watch(open, (value) => {
  if (!value) return
  activePackId.value = stickers.packs[0]?.id ?? null
  void stickers.$load().catch(() => undefined)
})

watch(
  () => stickers.packs,
  (packs) => {
    if (!packs.length) {
      activePackId.value = null
      return
    }
    if (!activePackId.value || !packs.some((pack) => pack.id === activePackId.value)) {
      activePackId.value = packs[0]!.id
    }
  },
  { immediate: true },
)

function pick(sticker: Sticker) {
  emit('send', sticker)
  open.value = false
}

function openManager() {
  open.value = false
  managerOpen.value = true
}
</script>

<template>
  <UiPopover v-model:open="open">
    <UiPopoverTrigger as-child>
      <button
        type="button"
        class="grid size-9 shrink-0 place-items-center rounded-lg text-muted-foreground transition-[background-color,color,transform] duration-150 hover:bg-muted hover:text-foreground active:scale-90 disabled:pointer-events-none disabled:opacity-40"
        :disabled="props.disabled"
        :aria-label="t('chat.sticker.title')"
        :title="t('chat.sticker.title')"
      >
        <Smile class="size-4" />
      </button>
    </UiPopoverTrigger>
    <UiPopoverContent side="top" align="start" class="w-80 max-w-[calc(100vw-1.5rem)] p-0">
      <div class="flex items-center justify-between border-b px-3 py-2">
        <span class="text-sm font-medium">{{ $t('chat.sticker.title') }}</span>
        <UiButton variant="ghost" size="xs" @click="openManager">
          <Settings2 class="size-3.5" />{{ $t('chat.sticker.manage') }}
        </UiButton>
      </div>
      <div
        v-if="stickers.packs.length"
        class="no-scrollbar flex items-center gap-1 overflow-x-auto border-b px-2 py-1.5"
      >
        <button
          v-for="pack in stickers.packs"
          :key="pack.id"
          type="button"
          class="grid size-9 shrink-0 place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
          :class="activePackId === pack.id ? 'bg-primary/10 text-primary' : ''"
          :aria-label="pack.name"
          :title="pack.name"
          @click="activePackId = pack.id"
        >
          <StickerPackIcon :pack="pack" class="size-4" />
        </button>
      </div>
      <div class="max-h-72 overflow-y-auto p-2">
        <div
          v-if="!stickers.packs.length"
          class="flex flex-col items-center gap-2 py-6 text-center text-xs text-muted-foreground"
        >
          <span>{{ $t('chat.sticker.none') }}</span>
          <UiButton size="xs" variant="outline" @click="openManager">
            <Plus class="size-3.5" />{{ $t('chat.sticker.pack.new') }}
          </UiButton>
        </div>
        <div v-else-if="activePack?.stickers?.length" class="grid grid-cols-4 gap-1.5">
          <button
            v-for="sticker in activePack.stickers"
            :key="sticker.id"
            type="button"
            class="grid aspect-square place-items-center rounded-lg border bg-muted/40 p-1 transition-[background-color,transform] duration-150 hover:bg-muted active:scale-95"
            :aria-label="sticker.name"
            :title="sticker.name"
            @click="pick(sticker)"
          >
            <img :src="app.mediaUrl(sticker.url)" :alt="sticker.name" class="max-h-full max-w-full object-contain" />
          </button>
        </div>
        <div v-else class="flex flex-col items-center gap-2 py-6 text-center text-xs text-muted-foreground">
          <span>{{ $t('chat.sticker.none') }}</span>
          <UiButton size="xs" variant="outline" @click="openManager">
            <Plus class="size-3.5" />{{ $t('chat.sticker.pack.new') }}
          </UiButton>
        </div>
      </div>
    </UiPopoverContent>
  </UiPopover>

  <StickerManagerDialog v-model:open="managerOpen" />
</template>
