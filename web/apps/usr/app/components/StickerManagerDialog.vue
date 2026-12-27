<script setup lang="ts">
import { Check, Pencil, Plus, Smile, Trash2, Upload } from '@lucide/vue'
import { ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import type { StickerPack } from '@sdk/client/usr'
import { STICKER_ACCEPT, validateImageFile } from '~/lib/image'
import { mediaMaxMB, uploadErrorHint } from '~/lib/upload'
import { STICKER_ICONS } from '~/lib/stickerIcons'

const open = defineModel<boolean>('open', { default: false })

const { t } = useI18n()
const app = useAppStore()
const stickers = useStickerStore()

const newName = ref('')
const creating = ref(false)
const activePackId = ref<number | null>(null)
const editingPackId = ref<number | null>(null)
const editName = ref('')
const iconEditingPackId = ref<number | null>(null)
const emojiDraft = ref('')
const updatingIcon = ref(false)
const uploading = ref(false)
const uploadPackId = ref<number | null>(null)
const fileInput = ref<HTMLInputElement | null>(null)
const pending = ref<{ title: string; description: string; run: () => Promise<void> } | null>(null)
const pendingOpen = ref(false)

function runeLength(value: string): number {
  return [...value].length
}

function validName(value: string): boolean {
  const n = runeLength(value)
  return n >= 1 && n <= 30
}

watch(open, (value) => {
  iconEditingPackId.value = null
  emojiDraft.value = ''
  if (!value) return
  newName.value = ''
  editName.value = ''
  editingPackId.value = null
  pending.value = null
  pendingOpen.value = false
  void stickers.$load(true).catch(() => toast.error(t('chat.sticker.failed')))
})

watch(activePackId, () => {
  iconEditingPackId.value = null
  emojiDraft.value = ''
})

watch(
  () => stickers.packs,
  (packs) => {
    if (!packs.length) {
      activePackId.value = null
      return
    }
    if (!activePackId.value || !packs.some((p) => p.id === activePackId.value)) {
      activePackId.value = packs[0]!.id
    }
  },
  { immediate: true },
)

async function createPack() {
  const name = newName.value.trim()
  if (!validName(name)) {
    toast.error(t('chat.sticker.name.invalid'))
    return
  }
  if (creating.value) return
  creating.value = true
  try {
    await stickers.$createPack(name)
    newName.value = ''
  } catch {
    toast.error(t('chat.sticker.failed'))
  } finally {
    creating.value = false
  }
}

function startRename(id: number, name: string) {
  editingPackId.value = id
  editName.value = name
}

async function saveRename(id: number) {
  const name = editName.value.trim()
  if (!validName(name)) {
    toast.error(t('chat.sticker.name.invalid'))
    return
  }
  try {
    await stickers.$renamePack(id, name)
    editingPackId.value = null
    editName.value = ''
  } catch {
    toast.error(t('chat.sticker.failed'))
  }
}

function startIconEdit(id: number) {
  if (iconEditingPackId.value === id) {
    iconEditingPackId.value = null
    emojiDraft.value = ''
    return
  }
  iconEditingPackId.value = id
  emojiDraft.value = ''
}

async function applyIcon(id: number, icon: string, emoji: string) {
  if (updatingIcon.value) return
  updatingIcon.value = true
  try {
    await stickers.$updatePackIcon(id, icon, emoji)
    iconEditingPackId.value = null
    emojiDraft.value = ''
  } catch {
    toast.error(t('chat.sticker.failed'))
  } finally {
    updatingIcon.value = false
  }
}

function chooseIcon(pack: StickerPack, key: string) {
  if (pack.icon === key && !pack.emoji) return
  void applyIcon(pack.id, key, '')
}

function validEmoji(value: string): boolean {
  const runes = [...value]
  if (runes.length < 1 || runes.length > 8) return false
  let nonASCII = false
  for (const rune of runes) {
    if ((rune.codePointAt(0) ?? 0) > 127) {
      nonASCII = true
      continue
    }
    if (/[\s\p{C}\p{L}]/u.test(rune)) return false
  }
  if (!nonASCII) return false
  return [...new Intl.Segmenter(undefined, { granularity: 'grapheme' }).segment(value)].length === 1
}

function submitEmoji(pack: StickerPack) {
  const emoji = emojiDraft.value.trim()
  if (!validEmoji(emoji)) {
    toast.error(t('chat.sticker.pack.icon.invalid'))
    return
  }
  void applyIcon(pack.id, '', emoji)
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
    toast.error(t('chat.sticker.failed'))
  }
}

function deletePack(id: number) {
  ask(t('chat.sticker.delete.title'), t('chat.sticker.delete.desc'), async () => {
    await stickers.$deletePack(id)
    if (activePackId.value === id) activePackId.value = null
  })
}

function deleteSticker(id: number) {
  ask(t('chat.sticker.delete.title'), t('chat.sticker.delete.desc'), async () => {
    await stickers.$deleteSticker(id)
  })
}

function triggerUpload(packId: number) {
  uploadPackId.value = packId
  fileInput.value?.click()
}

async function onPickSticker(event: Event) {
  const target = event.target as HTMLInputElement
  const file = target.files?.[0]
  target.value = ''
  const packId = uploadPackId.value
  if (!file || !packId) return
  const maxMB = mediaMaxMB(app.cfg)
  const checked = await validateImageFile(file, {
    maxSize: maxMB * 1024 * 1024,
    maxDimension: 4096,
    accept: STICKER_ACCEPT,
  })
  if ('error' in checked) {
    toast.error(
      checked.error === 'type'
        ? t('chat.sticker.invalid.type')
        : checked.error === 'size'
          ? t('avatar.invalid.size', { size: maxMB })
          : t('avatar.invalid.dimensions'),
    )
    return
  }
  const base = file.name.replace(/\.[^.]+$/, '') || file.name
  const name = [...base].slice(0, 30).join('')
  uploading.value = true
  try {
    await stickers.$addSticker(packId, file, name)
  } catch (err) {
    const hint = uploadErrorHint(err, maxMB * 1024 * 1024)
    toast.error(hint ? t(hint.key, hint.params ?? {}) : t('chat.sticker.failed'))
  } finally {
    uploading.value = false
  }
}
</script>

<template>
  <UiDialog v-model:open="open">
    <UiDialogContent class="flex max-h-[85dvh] flex-col sm:max-w-lg">
      <UiDialogHeader>
        <UiDialogTitle class="font-heading text-xl">{{ $t('chat.sticker.manage') }}</UiDialogTitle>
        <UiDialogDescription>{{ $t('chat.sticker.title') }}</UiDialogDescription>
      </UiDialogHeader>

      <div class="flex items-center gap-2">
        <UiInput
          v-model="newName"
          :placeholder="$t('chat.sticker.pack.name')"
          maxlength="30"
          @keyup.enter="createPack"
        />
        <UiButton size="sm" :disabled="creating || !newName.trim()" @click="createPack">
          <Plus class="size-4" />{{ $t('chat.sticker.pack.new') }}
        </UiButton>
      </div>

      <input ref="fileInput" type="file" class="hidden" :accept="STICKER_ACCEPT.join(',')" @change="onPickSticker" />

      <div class="min-h-0 flex-1 overflow-y-auto rounded-lg border">
        <p v-if="!stickers.packs.length" class="px-4 py-8 text-center text-sm text-muted-foreground">
          {{ $t('chat.sticker.none') }}
        </p>
        <div v-else class="divide-y">
          <section v-for="pack in stickers.packs" :key="pack.id" class="p-3">
            <div class="flex items-center gap-2">
              <button
                type="button"
                class="flex min-w-0 flex-1 items-center gap-1.5 text-left text-sm font-medium"
                @click="activePackId = pack.id"
              >
                <StickerPackIcon :pack="pack" class="size-4 shrink-0" />
                <span class="min-w-0 truncate">
                  {{ pack.name }}
                  <span class="text-xs font-normal text-muted-foreground">
                    #{{ pack.id }} · {{ pack.stickers?.length ?? 0 }}
                  </span>
                </span>
              </button>
              <template v-if="!pack.isDefault">
                <UiButton
                  size="icon-sm"
                  variant="ghost"
                  :aria-label="$t('chat.sticker.pack.icon.edit')"
                  :title="$t('chat.sticker.pack.icon.edit')"
                  @click="startIconEdit(pack.id)"
                >
                  <Smile class="size-4" />
                </UiButton>
                <template v-if="editingPackId === pack.id">
                  <UiInput v-model="editName" maxlength="30" class="h-8 w-36" @keyup.enter="saveRename(pack.id)" />
                  <UiButton size="icon-sm" variant="ghost" :aria-label="$t('confirm')" @click="saveRename(pack.id)">
                    <Check class="size-4" />
                  </UiButton>
                </template>
                <UiButton
                  v-else
                  size="icon-sm"
                  variant="ghost"
                  :aria-label="$t('chat.menu.edit')"
                  :title="$t('chat.menu.edit')"
                  @click="startRename(pack.id, pack.name)"
                >
                  <Pencil class="size-4" />
                </UiButton>
                <UiButton
                  size="icon-sm"
                  variant="ghost"
                  class="text-destructive"
                  :aria-label="$t('chat.sticker.delete')"
                  :title="$t('chat.sticker.delete')"
                  @click="deletePack(pack.id)"
                >
                  <Trash2 class="size-4" />
                </UiButton>
              </template>
            </div>

            <div
              v-if="!pack.isDefault && iconEditingPackId === pack.id"
              class="mt-2 space-y-2 rounded-lg border bg-muted/30 p-3"
            >
              <p class="text-xs text-muted-foreground">{{ $t('chat.sticker.pack.icon.desc') }}</p>
              <div class="grid grid-cols-8 gap-1">
                <button
                  v-for="item in STICKER_ICONS"
                  :key="item.key"
                  type="button"
                  class="grid size-8 place-items-center rounded-md border bg-card transition-colors hover:bg-muted disabled:opacity-50"
                  :class="
                    pack.icon === item.key && !pack.emoji
                      ? 'border-primary bg-primary/10 text-primary'
                      : 'text-muted-foreground'
                  "
                  :aria-label="item.key"
                  :title="item.key"
                  :disabled="updatingIcon"
                  @click="chooseIcon(pack, item.key)"
                >
                  <component :is="item.icon" class="size-4" />
                </button>
              </div>
              <div class="flex items-center gap-2">
                <UiInput
                  v-model="emojiDraft"
                  maxlength="8"
                  :placeholder="$t('chat.sticker.pack.icon.emoji.placeholder')"
                  class="h-8"
                />
                <UiButton size="sm" :disabled="updatingIcon" @click="submitEmoji(pack)">
                  {{ $t('confirm') }}
                </UiButton>
                <UiButton size="sm" variant="outline" :disabled="updatingIcon" @click="applyIcon(pack.id, '', '')">
                  {{ $t('chat.sticker.pack.icon.clear') }}
                </UiButton>
              </div>
            </div>

            <div v-if="activePackId === pack.id" class="mt-2">
              <div v-if="pack.stickers?.length" class="grid grid-cols-4 gap-2">
                <div
                  v-for="sticker in pack.stickers"
                  :key="sticker.id"
                  class="group/sticker relative grid aspect-square place-items-center rounded-lg border bg-muted/40 p-1.5"
                >
                  <img
                    :src="app.mediaUrl(sticker.url)"
                    :alt="sticker.name"
                    class="max-h-full max-w-full object-contain"
                  />
                  <button
                    type="button"
                    class="absolute -top-1.5 -right-1.5 grid size-5 place-items-center rounded-full border bg-card text-destructive opacity-100 transition-opacity md:opacity-0 md:group-hover/sticker:opacity-100"
                    :aria-label="$t('chat.sticker.delete.title')"
                    :title="$t('chat.sticker.delete.title')"
                    @click="deleteSticker(sticker.id)"
                  >
                    <Trash2 class="size-3" />
                  </button>
                </div>
              </div>
              <p v-else class="py-2 text-xs text-muted-foreground">{{ $t('chat.sticker.none') }}</p>
              <UiButton size="sm" variant="outline" class="mt-2" :disabled="uploading" @click="triggerUpload(pack.id)">
                <Upload class="size-4" />{{ $t('chat.sticker.pack.add') }}
              </UiButton>
            </div>
          </section>
        </div>
      </div>

      <UiDialogFooter>
        <UiButton variant="outline" @click="open = false">{{ $t('cancel') }}</UiButton>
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
