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
    await api.sticker.createStickerPack({ name })
    await $load(true)
  }

  async function $renamePack(id: number, name: string) {
    await api.sticker.renameStickerPack(id, { name })
    await $load(true)
  }

  async function $deletePack(id: number) {
    await api.sticker.deleteStickerPack(id)
    await $load(true)
  }

  async function $addSticker(packId: number, file: File, name: string): Promise<Sticker> {
    const media = await api.media.upload({ file, kind: 'image' })
    const sticker = await api.sticker.create({ packId, mediaId: media.id, name })
    await $load(true)
    return sticker
  }

  async function $deleteSticker(id: number) {
    await api.sticker.remove(id)
    await $load(true)
  }

  function $reset() {
    packs.value = []
    loaded.value = false
  }

  return { packs, loaded, $load, $createPack, $renamePack, $deletePack, $addSticker, $deleteSticker, $reset }
})
