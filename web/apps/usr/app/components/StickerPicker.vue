<script setup lang="ts">
import { Plus, Settings2, Smile } from '@lucide/vue'
import { ref, watch } from 'vue'
import type { Sticker, StickerPack } from '@sdk/client/usr'

const props = withDefaults(defineProps<{ disabled?: boolean }>(), { disabled: false })
const emit = defineEmits<{ send: [sticker: Sticker] }>()

const { t } = useI18n()
const app = useAppStore()
const stickers = useStickerStore()

const open = ref(false)
const managerOpen = ref(false)

watch(open, (value) => {
  if (!value) return
  void stickers.$load().catch(() => undefined)
})

function pick(sticker: Sticker) {
  emit('send', sticker)
  open.value = false
}

function openManager() {
  open.value = false
  managerOpen.value = true
}

function stickerCount(pack: StickerPack): number {
  return pack.stickers?.length ?? 0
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
        <template v-else>
          <div v-for="pack in stickers.packs" :key="pack.id" class="mb-3 last:mb-0">
            <p class="mb-1 truncate px-1 text-[11px] font-medium text-muted-foreground">
              #{{ pack.id }} · {{ pack.name }} · {{ stickerCount(pack) }}
            </p>
            <div class="grid grid-cols-4 gap-1.5">
              <button
                v-for="sticker in pack.stickers"
                :key="sticker.id"
                type="button"
                class="grid aspect-square place-items-center rounded-lg border bg-muted/40 p-1 transition-[background-color,transform] duration-150 hover:bg-muted active:scale-95"
                :aria-label="sticker.name"
                :title="sticker.name"
                @click="pick(sticker)"
              >
                <img
                  :src="app.mediaUrl(sticker.url)"
                  :alt="sticker.name"
                  class="max-h-full max-w-full object-contain"
                />
              </button>
            </div>
          </div>
        </template>
      </div>
    </UiPopoverContent>
  </UiPopover>

  <StickerManagerDialog v-model:open="managerOpen" />
</template>
