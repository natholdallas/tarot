import { useLocalStorage } from '@vueuse/core'

export type ThemeMode = 'system' | 'dark' | 'light'

type Conf = { theme: ThemeMode; isSidebarRail: boolean }

function isSystemDark() {
  return typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: dark)').matches
}

function resolveTheme(theme: ThemeMode): Exclude<ThemeMode, 'system'> {
  return theme === 'system' ? (isSystemDark() ? 'dark' : 'light') : theme
}

export const useConfStore = defineStore('conf', () => {
  const conf = useLocalStorage<Conf>('conf', { theme: 'system', isSidebarRail: false }, { mergeDefaults: true })
  // Vuetify's VApp passes its `theme` prop straight to provideTheme, which
  // looks the name up in computedThemes. 'system' is not a theme entry, so
  // passing it leaves `theme.current` undefined and crashes useTheme(). Give
  // VApp undefined to fall back to Vuetify's resolved system theme instead.
  const vuetifyTheme = computed(() => (conf.value.theme === 'system' ? undefined : conf.value.theme))

  function $switchTheme() {
    conf.value.theme = resolveTheme(conf.value.theme) === 'dark' ? 'light' : 'dark'
  }

  return { ...toRefs(conf.value), vuetifyTheme, $switchTheme }
})
