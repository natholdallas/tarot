import { api } from '@sdk/client/usr'
import type { Sticker, StickerPack } from '@sdk/client/usr'

export const useStickerStore = defineStore('sticker', () => {
  const packs = ref<StickerPack[]>([])
  const loaded = ref(false)

  async function $load(force = false) {
    if (loaded.value && !force) return
    const data = await api.sticker.listStickerPacks()
    packs.value = data ?? []
    loaded.value = true
  }

  async function $createPack(name: string) {
    const pack = await api.sticker.createStickerPack({ name })
    await $load(true)
    return pack
  }

  async function $renamePack(id: number, name: string) {
    await api.sticker.renameStickerPack(id, { name })
    await $load(true)
  }

  async function $updatePackIcon(id: number, icon: string, emoji: string) {
    await api.sticker.updateStickerPackIcon(id, { icon, emoji })
    await $load(true)
  }

  async function $deletePack(id: number) {
    await api.sticker.deleteStickerPack(id)
    await $load(true)
  }

  async function $addSticker(packId: number, file: File, name: string): Promise<Sticker> {
    const media = await api.media.upload({ file, kind: 'image' }, { meta: { silent: true } })
    const sticker = await api.sticker.create({ packId, mediaId: media.id, name })
    await $load(true)
    return sticker
  }

  async function $addFromSticker(packId: number, stickerId: number, name: string): Promise<Sticker> {
    const sticker = await api.sticker.create({ packId, stickerId, name })
    await $load(true)
    return sticker
  }

  async function $deleteSticker(id: number) {
    await api.sticker.remove(id)
    await $load(true)
  }

  function $hasSticker(sticker: Sticker): boolean {
    return packs.value.some((pack) =>
      (pack.stickers ?? []).some((item) => item.id === sticker.id || item.url === sticker.url),
    )
  }

  function $reset() {
    packs.value = []
    loaded.value = false
  }

  return {
    packs,
    loaded,
    $load,
    $createPack,
    $renamePack,
    $updatePackIcon,
    $deletePack,
    $addSticker,
    $addFromSticker,
    $deleteSticker,
    $hasSticker,
    $reset,
  }
})
