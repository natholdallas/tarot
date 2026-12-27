<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import type { Sticker } from '@sdk/client/usr'

const open = defineModel<boolean>('open', { default: false })
const props = defineProps<{ sticker: Sticker | null }>()

const { t } = useI18n()
const app = useAppStore()
const stickers = useStickerStore()

const newName = ref('')
const creating = ref(false)
const savingId = ref<number | null>(null)

watch(open, (value) => {
  if (!value) return
  newName.value = ''
  creating.value = false
  savingId.value = null
  void stickers.$load(true).catch(() => toast.error(t('chat.sticker.failed')))
})

function defaultName(): string {
  const raw = props.sticker?.name.trim() || t('chat.sticker.title')
  return [...raw].slice(0, 30).join('')
}

async function saveTo(packId: number) {
  const sticker = props.sticker
  if (!sticker || savingId.value !== null || creating.value) return
  savingId.value = packId
  try {
    await stickers.$addFromSticker(packId, sticker.id, defaultName())
    toast.success(t('chat.sticker.save.success'))
    open.value = false
  } catch {
    toast.error(t('chat.sticker.failed'))
  } finally {
    savingId.value = null
  }
}

async function createAndSave() {
  const sticker = props.sticker
  if (!sticker || creating.value || savingId.value !== null) return
  const name = newName.value.trim()
  const length = [...name].length
  if (length < 1 || length > 30) {
    toast.error(t('chat.sticker.name.invalid'))
    return
  }
  creating.value = true
  try {
    const pack = await stickers.$createPack(name)
    await stickers.$addFromSticker(pack.id, sticker.id, defaultName())
    toast.success(t('chat.sticker.save.success'))
    newName.value = ''
    open.value = false
  } catch {
    toast.error(t('chat.sticker.failed'))
  } finally {
    creating.value = false
  }
}
</script>

<template>
  <UiDialog v-model:open="open">
    <UiDialogContent class="flex max-h-[80dvh] flex-col sm:max-w-md">
      <UiDialogHeader>
        <UiDialogTitle class="font-heading text-xl">{{ $t('chat.sticker.save.title') }}</UiDialogTitle>
        <UiDialogDescription>{{ $t('chat.sticker.save.desc') }}</UiDialogDescription>
      </UiDialogHeader>

      <div v-if="props.sticker" class="flex justify-center rounded-lg border bg-muted/40 p-3">
        <img
          :src="app.mediaUrl(props.sticker.url)"
          :alt="props.sticker.name"
          class="max-h-24 max-w-24 object-contain"
        />
      </div>

      <div class="min-h-0 flex-1 overflow-y-auto rounded-lg border">
        <p v-if="!stickers.packs.length" class="px-4 py-6 text-center text-sm text-muted-foreground">
          {{ $t('chat.sticker.none') }}
        </p>
        <ul v-else class="divide-y">
          <li v-for="pack in stickers.packs" :key="pack.id">
            <button
              type="button"
              class="flex w-full items-center justify-between gap-3 px-3 py-2.5 text-left transition-colors hover:bg-muted/60 disabled:opacity-50"
              :disabled="savingId !== null || creating"
              @click="saveTo(pack.id)"
            >
              <span class="flex min-w-0 flex-1 items-center gap-1.5 text-sm font-medium">
                <StickerPackIcon :pack="pack" class="size-4 shrink-0" />
                <span class="min-w-0 truncate">
                  <span class="text-xs font-normal text-muted-foreground">#{{ pack.id }}</span>
                  {{ pack.name }}
                </span>
              </span>
              <span class="shrink-0 text-xs text-muted-foreground">{{ pack.stickers?.length ?? 0 }}</span>
            </button>
          </li>
        </ul>
      </div>

      <div class="flex items-center gap-2">
        <UiInput
          v-model="newName"
          :placeholder="$t('chat.sticker.pack.name')"
          maxlength="30"
          @keyup.enter="createAndSave"
        />
        <UiButton size="sm" :disabled="creating || savingId !== null || !newName.trim()" @click="createAndSave">
          <Plus class="size-4" />{{ $t('chat.sticker.pack.new') }}
        </UiButton>
      </div>

      <UiDialogFooter>
        <UiButton variant="outline" @click="open = false">{{ $t('cancel') }}</UiButton>
      </UiDialogFooter>
    </UiDialogContent>
  </UiDialog>
</template>
