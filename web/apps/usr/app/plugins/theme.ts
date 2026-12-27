import { watch } from 'vue'
import {
  buildThemeTokens,
  CHAT_FONT_SIZES,
  fontState,
  loadFont,
  loadPalette,
  paletteState,
  resolveColor,
  resolveFontStack,
} from '~/lib/theme'
import type { ThemeMode } from '~/lib/theme'

export default defineNuxtPlugin(() => {
  const appConfig = useAppConfig()
  const root = document.documentElement
  loadPalette()
  loadFont()

  function apply() {
    const mode: ThemeMode = root.classList.contains('dark') ? 'dark' : 'light'
    const primary = paletteState[mode] ?? resolveColor(appConfig.theme?.primary, mode)
    const tokens = buildThemeTokens(primary, mode)
    for (const [key, value] of Object.entries(tokens)) root.style.setProperty(key, value)
  }

  function applyFont() {
    root.style.setProperty('--font-sans', resolveFontStack())
    root.style.setProperty('--chat-font-size', CHAT_FONT_SIZES[fontState.size])
  }

  apply()
  applyFont()
  new MutationObserver(apply).observe(root, { attributes: true, attributeFilter: ['class'] })
  watch(() => appConfig.theme?.primary, apply, { deep: true })
  watch(paletteState, apply, { deep: true })
  watch(fontState, applyFont, { deep: true })
})
