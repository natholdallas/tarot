import { watch } from 'vue'
import { loadPalette, paletteState, resolveColor } from '~/lib/theme'

function luminance(hex: string): number {
  const [r = 0, g = 0, b = 0] = [1, 3, 5].map((i) => {
    const value = Number.parseInt(hex.slice(i, i + 2), 16) / 255
    return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

function darken(hex: string, amount = 0.2): string {
  const channels = [1, 3, 5].map((i) => {
    const value = Math.round(Number.parseInt(hex.slice(i, i + 2), 16) * (1 - amount))
    return value.toString(16).padStart(2, '0')
  })
  return `#${channels.join('')}`.toUpperCase()
}

export default defineNuxtPlugin({
  name: 'theme',
  dependsOn: ['vuetify:nuxt:client:plugin'],
  setup() {
    const appConfig = useAppConfig()
    const theme = useNuxtApp().$vuetify.theme
    loadPalette()

    function apply() {
      for (const mode of ['light', 'dark'] as const) {
        const colors = theme.themes.value[mode]?.colors
        if (!colors) continue
        const primary = paletteState[mode] ?? resolveColor(appConfig.theme?.primary, mode)
        colors.primary = primary
        colors['primary-darken-1'] = darken(primary)
        colors['on-primary'] = luminance(primary) > 0.179 ? '#171717' : '#FAFAFA'
      }
    }

    apply()
    watch(() => appConfig.theme?.primary, apply, { deep: true })
    watch(paletteState, apply, { deep: true })
  },
})
