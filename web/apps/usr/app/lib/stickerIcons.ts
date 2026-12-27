import {
  Cat,
  Coffee,
  Crown,
  Flame,
  Flower2,
  Gamepad2,
  Ghost,
  Heart,
  Moon,
  Music,
  PartyPopper,
  Smile,
  Sparkles,
  Star,
  ThumbsUp,
} from '@lucide/vue'
import type { Component } from 'vue'

export const STICKER_ICONS: { key: string; icon: Component }[] = [
  { key: 'heart', icon: Heart },
  { key: 'smile', icon: Smile },
  { key: 'star', icon: Star },
  { key: 'cat', icon: Cat },
  { key: 'flame', icon: Flame },
  { key: 'sparkles', icon: Sparkles },
  { key: 'party', icon: PartyPopper },
  { key: 'ghost', icon: Ghost },
  { key: 'coffee', icon: Coffee },
  { key: 'moon', icon: Moon },
  { key: 'music', icon: Music },
  { key: 'gamepad', icon: Gamepad2 },
  { key: 'thumbs-up', icon: ThumbsUp },
  { key: 'crown', icon: Crown },
  { key: 'flower', icon: Flower2 },
]

export function stickerIcon(key: string): Component | undefined {
  return STICKER_ICONS.find((item) => item.key === key)?.icon
}
