import { reactive } from 'vue'

export type ThemeMode = 'light' | 'dark'

export interface PalettePreset {
  key: string
  light: string
  dark: string
}

export const PALETTE_PRESETS: PalettePreset[] = [
  { key: 'ink', light: '#171717', dark: '#E5E5E5' },
  { key: 'warm', light: '#B53700', dark: '#ED845B' },
  { key: 'ocean', light: '#1D4ED8', dark: '#7DA7FF' },
  { key: 'forest', light: '#15803D', dark: '#6FD48C' },
  { key: 'violet', light: '#6D28D9', dark: '#B99BFF' },
  { key: 'rose', light: '#BE185D', dark: '#F790B8' },
  { key: 'teal', light: '#0E7490', dark: '#5ED3E8' },
  { key: 'amber', light: '#B45309', dark: '#F5B95B' },
]

const STORAGE_KEY = 'tarot:adm-theme-palette'
const FALLBACK: Record<ThemeMode, string> = {
  light: '#171717',
  dark: '#E5E5E5',
}

export const paletteState = reactive<Partial<Record<ThemeMode, string>>>({})

let loaded = false

export function normalizeHex(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined
  const hex = value.trim().replace(/^#/, '')
  if (/^[0-9a-f]{3}$/i.test(hex)) {
    return `#${hex
      .split('')
      .map((c) => c + c)
      .join('')
      .toUpperCase()}`
  }
  if (/^[0-9a-f]{6}$/i.test(hex)) return `#${hex.toUpperCase()}`
  return undefined
}

export function resolveColor(input: unknown, mode: ThemeMode): string {
  if (typeof input === 'string') return normalizeHex(input) ?? FALLBACK[mode]
  if (input && typeof input === 'object') {
    const colors = input as Partial<Record<ThemeMode, string>>
    const primary = normalizeHex(colors.light) ?? FALLBACK.light
    if (mode === 'light') return primary
    return normalizeHex(colors.dark) ?? primary
  }
  return FALLBACK[mode]
}

export function loadPalette() {
  if (loaded || typeof window === 'undefined') return
  loaded = true
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) return
    const parsed = JSON.parse(raw) as Partial<Record<ThemeMode, unknown>>
    const light = normalizeHex(parsed.light)
    const dark = normalizeHex(parsed.dark)
    if (light) paletteState.light = light
    if (dark) paletteState.dark = dark
  } catch {
    return
  }
}

function persist() {
  if (typeof window === 'undefined') return
  try {
    const payload: Partial<Record<ThemeMode, string>> = {}
    if (paletteState.light) payload.light = paletteState.light
    if (paletteState.dark) payload.dark = paletteState.dark
    if (payload.light || payload.dark) {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(payload))
    } else {
      window.localStorage.removeItem(STORAGE_KEY)
    }
  } catch {
    return
  }
}

export function setPaletteColor(mode: ThemeMode, value: unknown) {
  const hex = normalizeHex(value)
  if (!hex) return
  paletteState[mode] = hex
  persist()
}

export function setPalettePreset(preset: PalettePreset) {
  paletteState.light = preset.light
  paletteState.dark = preset.dark
  persist()
}

export function resetPalette() {
  delete paletteState.light
  delete paletteState.dark
  persist()
}

export function hasCustomPalette(): boolean {
  return !!(paletteState.light || paletteState.dark)
}
