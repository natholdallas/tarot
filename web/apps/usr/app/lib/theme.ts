import { reactive } from 'vue'

export type ThemeMode = 'light' | 'dark'

export interface PalettePreset {
  key: string
  light: string
  dark: string
}

export type FontSize = 'xxs' | 'xs' | 'sm' | 'md' | 'lg' | 'xl' | 'xxl'
export type FontPresetKey = 'default' | 'system'

export interface FontState {
  preset: FontPresetKey | 'custom'
  custom: string
  size: FontSize
}

export const CHAT_FONT_SIZE_ORDER: FontSize[] = ['xxs', 'xs', 'sm', 'md', 'lg', 'xl', 'xxl']
export const CHAT_FONT_SIZES: Record<FontSize, string> = {
  xxs: '11px',
  xs: '12px',
  sm: '13px',
  md: '14px',
  lg: '16px',
  xl: '18px',
  xxl: '20px',
}

export const FONT_PRESETS: { key: FontPresetKey; labelKey: string; stack: string }[] = [
  {
    key: 'default',
    labelKey: 'settings.font.default',
    stack: "'Inter', 'Outfit', system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif",
  },
  {
    key: 'system',
    labelKey: 'settings.font.system',
    stack: "system-ui, -apple-system, 'Segoe UI', Roboto, 'Noto Sans SC', 'Helvetica Neue', Arial, sans-serif",
  },
]

const LEGACY_FONTS: Record<string, FontPresetKey> = {
  default: 'default',
  sans: 'system',
}

const FONT_FAMILY_PATTERN = /^[\p{L}\p{N} ._@+&()-]+$/u

const FONT_STORAGE_KEY = 'tarot:chat-font'

export const fontState = reactive<FontState>({ preset: 'default', custom: '', size: 'md' })

let fontLoaded = false

export function sanitizeFontFamily(raw: string): string | undefined {
  const trimmed = raw.trim()
  if (!trimmed || [...trimmed].length > 64) return undefined
  if (!FONT_FAMILY_PATTERN.test(trimmed)) return undefined
  return trimmed.replace(/ {2,}/g, ' ')
}

export function resolveFontStack(state: FontState = fontState): string {
  if (state.preset === 'custom') {
    const custom = sanitizeFontFamily(state.custom)
    if (custom) {
      return `'${custom}', system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif`
    }
    return FONT_PRESETS[0]!.stack
  }
  return FONT_PRESETS.find((preset) => preset.key === state.preset)?.stack ?? FONT_PRESETS[0]!.stack
}

function isPresetKey(value: string): value is FontPresetKey {
  return FONT_PRESETS.some((preset) => preset.key === value)
}

export function loadFont() {
  if (fontLoaded || typeof window === 'undefined') return
  fontLoaded = true
  try {
    const raw = window.localStorage.getItem(FONT_STORAGE_KEY)
    if (!raw) return
    const parsed = JSON.parse(raw) as { preset?: unknown; custom?: unknown; size?: unknown; family?: unknown }
    if (typeof parsed.size === 'string' && parsed.size in CHAT_FONT_SIZES) {
      fontState.size = parsed.size as FontSize
    }
    if (typeof parsed.preset === 'string') {
      const custom = typeof parsed.custom === 'string' ? sanitizeFontFamily(parsed.custom) : undefined
      if (parsed.preset === 'custom') {
        fontState.preset = custom ? 'custom' : 'default'
        fontState.custom = custom ?? ''
      } else if (isPresetKey(parsed.preset)) {
        fontState.preset = parsed.preset
        fontState.custom = custom ?? ''
      }
      return
    }
    if (typeof parsed.family === 'string' && parsed.family in LEGACY_FONTS) {
      fontState.preset = LEGACY_FONTS[parsed.family]!
    }
  } catch {
    return
  }
}

function persistFont() {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(
      FONT_STORAGE_KEY,
      JSON.stringify({ preset: fontState.preset, custom: fontState.custom, size: fontState.size }),
    )
  } catch {
    return
  }
}

export function setFontPreset(key: FontPresetKey) {
  if (!isPresetKey(key)) return
  fontState.preset = key
  persistFont()
}

export function setCustomFont(name: string): boolean {
  const sanitized = sanitizeFontFamily(name)
  if (!sanitized) return false
  fontState.preset = 'custom'
  fontState.custom = sanitized
  persistFont()
  return true
}

export function setChatFontSize(size: FontSize) {
  if (!(size in CHAT_FONT_SIZES)) return
  fontState.size = size
  persistFont()
}

// Two-tone presets; every preset keeps enough contrast in both modes for
// primary/primary-foreground. The first entry is the neutral default.
export const PALETTE_PRESETS: PalettePreset[] = [
  { key: 'neutral', light: '#171717', dark: '#E5E5E5' },
  { key: 'warm', light: '#B53700', dark: '#ED845B' },
  { key: 'ocean', light: '#1D4ED8', dark: '#7DA7FF' },
  { key: 'forest', light: '#15803D', dark: '#6FD48C' },
  { key: 'violet', light: '#6D28D9', dark: '#B99BFF' },
  { key: 'rose', light: '#BE185D', dark: '#F790B8' },
  { key: 'teal', light: '#0E7490', dark: '#5ED3E8' },
  { key: 'amber', light: '#B45309', dark: '#F5B95B' },
  { key: 'slate', light: '#334155', dark: '#A8B5C7' },
  { key: 'crimson', light: '#B91C1C', dark: '#F58A8A' },
  { key: 'coral', light: '#EA580C', dark: '#FF9E6B' },
  { key: 'gold', light: '#A16207', dark: '#E6C15A' },
  { key: 'lime', light: '#4D7C0F', dark: '#A3D95A' },
  { key: 'emerald', light: '#047857', dark: '#5ED3A0' },
  { key: 'mint', light: '#0F766E', dark: '#5FD6C8' },
  { key: 'cyan', light: '#0891B2', dark: '#67D4EE' },
  { key: 'sky', light: '#0369A1', dark: '#7CC4F2' },
  { key: 'indigo', light: '#4338CA', dark: '#9D97FF' },
  { key: 'purple', light: '#7E22CE', dark: '#C99BFF' },
  { key: 'fuchsia', light: '#A21CAF', dark: '#E58BEA' },
  { key: 'pink', light: '#DB2777', dark: '#F78DBE' },
  { key: 'magenta', light: '#BE123C', dark: '#F58BA4' },
  { key: 'brown', light: '#78350F', dark: '#C89670' },
  { key: 'olive', light: '#3F6212', dark: '#A8C46B' },
  { key: 'steel', light: '#475569', dark: '#A7B3C4' },
]

const STORAGE_KEY = 'tarot:theme-palette'
const FALLBACK: Record<ThemeMode, string> = {
  light: PALETTE_PRESETS[0]!.light,
  dark: PALETTE_PRESETS[0]!.dark,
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

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

function hexToHsl(hex: string): { h: number; s: number; l: number } {
  const normalized = normalizeHex(hex) ?? FALLBACK.light
  const r = Number.parseInt(normalized.slice(1, 3), 16) / 255
  const g = Number.parseInt(normalized.slice(3, 5), 16) / 255
  const b = Number.parseInt(normalized.slice(5, 7), 16) / 255
  const max = Math.max(r, g, b)
  const min = Math.min(r, g, b)
  const delta = max - min
  const l = (max + min) / 2
  if (delta === 0) return { h: 0, s: 0, l: l * 100 }
  const s = delta / (1 - Math.abs(2 * l - 1))
  let h: number
  if (max === r) h = ((g - b) / delta) % 6
  else if (max === g) h = (b - r) / delta + 2
  else h = (r - g) / delta + 4
  return { h: (((h * 60) % 360) + 360) % 360, s: s * 100, l: l * 100 }
}

function hslToHex(h: number, s: number, l: number): string {
  const hue = ((h % 360) + 360) % 360
  const sat = clamp(s, 0, 100) / 100
  const light = clamp(l, 0, 100) / 100
  const c = (1 - Math.abs(2 * light - 1)) * sat
  const x = c * (1 - Math.abs(((hue / 60) % 2) - 1))
  const m = light - c / 2
  let rgb: [number, number, number]
  if (hue < 60) rgb = [c, x, 0]
  else if (hue < 120) rgb = [x, c, 0]
  else if (hue < 180) rgb = [0, c, x]
  else if (hue < 240) rgb = [0, x, c]
  else if (hue < 300) rgb = [x, 0, c]
  else rgb = [c, 0, x]
  return `#${rgb
    .map((value) =>
      Math.round((value + m) * 255)
        .toString(16)
        .padStart(2, '0'),
    )
    .join('')
    .toUpperCase()}`
}

function luminance(hex: string): number {
  const normalized = normalizeHex(hex) ?? '#000000'
  const [r = 0, g = 0, b = 0] = [1, 3, 5].map((i) => {
    const value = Number.parseInt(normalized.slice(i, i + 2), 16) / 255
    return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
function srgbMix(base: string, tint: string, amount: number): string {
  const a = normalizeHex(base) ?? '#000000'
  const b = normalizeHex(tint) ?? '#000000'
  const channels = [1, 3, 5].map((i) => {
    const baseValue = Number.parseInt(a.slice(i, i + 2), 16)
    const tintValue = Number.parseInt(b.slice(i, i + 2), 16)
    return Math.round(baseValue * (1 - amount) + tintValue * amount)
  })
  return `#${channels.map((value) => value.toString(16).padStart(2, '0')).join('')}`.toUpperCase()
}

function contrastRatio(a: string, b: string): number {
  const lumA = luminance(a)
  const lumB = luminance(b)
  return (Math.max(lumA, lumB) + 0.05) / (Math.min(lumA, lumB) + 0.05)
}

function pickOn(bg: string): string {
  const candidates = ['#171717', '#FAFAFA', '#000000', '#FFFFFF']
  let best = candidates[0]!
  let bestRatio = contrastRatio(best, bg)
  for (const candidate of candidates.slice(1)) {
    const ratio = contrastRatio(candidate, bg)
    if (ratio > bestRatio) {
      best = candidate
      bestRatio = ratio
    }
  }
  return best
}

function readable(fg: string, backgrounds: string[], min: number): string {
  if (backgrounds.every((bg) => contrastRatio(fg, bg) >= min)) return fg
  const { h, s, l } = hexToHsl(fg)
  const worst = (candidate: string) => Math.min(...backgrounds.map((bg) => contrastRatio(candidate, bg)))
  const direction = worst('#FFFFFF') > worst('#000000') ? 1 : -1
  const endpoint = direction > 0 ? 100 : 0
  for (let next = l + direction; direction > 0 ? next <= endpoint : next >= endpoint; next += direction) {
    const candidate = hslToHex(h, s, next)
    if (backgrounds.every((bg) => contrastRatio(candidate, bg) >= min)) return candidate
  }
  return direction > 0 ? '#FFFFFF' : '#000000'
}

const CHART_HUE_OFFSETS = [0, 32, 75, 130, 215]
const SENDER_HUE_OFFSETS = [0, 38, 76, 150, 210, 280]

// Neutral palettes follow shadcn's default neutral theme (matching the webgx
// reference): white/black surfaces, neutral borders, and a muted focus ring.
const NEUTRAL_CHARTS = ['#D4D4D4', '#737373', '#525252', '#404040', '#262626']
const NEUTRAL_RING: Record<ThemeMode, string> = { light: '#A1A1A1', dark: '#737373' }
const NEUTRAL_BORDER: Record<ThemeMode, string> = {
  light: '#E5E5E5',
  dark: 'oklch(1 0 0 / 10%)',
}
const NEUTRAL_INPUT: Record<ThemeMode, string> = {
  light: '#E5E5E5',
  dark: 'oklch(1 0 0 / 15%)',
}

function neutralSurfaces(mode: ThemeMode) {
  return mode === 'light'
    ? {
        background: '#FFFFFF',
        foreground: '#0A0A0A',
        card: '#FFFFFF',
        secondary: '#F5F5F5',
        accent: '#F5F5F5',
        mutedForeground: '#737373',
        secondaryForeground: '#171717',
        sidebar: '#FAFAFA',
      }
    : {
        background: '#0A0A0A',
        foreground: '#FAFAFA',
        card: '#0D0D0D',
        secondary: '#262626',
        accent: '#262626',
        mutedForeground: '#A1A1A1',
        secondaryForeground: '#FAFAFA',
        sidebar: '#171717',
      }
}

// buildThemeTokens derives every surface, chart, tag, and sender color from
// the chosen primary so switching the palette restyles the whole interface.
export function buildThemeTokens(primaryInput: string, mode: ThemeMode): Record<string, string> {
  const primary = normalizeHex(primaryInput) ?? FALLBACK[mode]
  const { h, s } = hexToHsl(primary)
  const neutral = s < 8
  const surfaces = neutral ? neutralSurfaces(mode) : undefined
  const surfaceS = s < 8 ? s : clamp(s * 0.3, 6, 22)
  const neutralS = s < 8 ? s : clamp(s * 0.22, 4, 14)
  const darkSurfaceS = s < 8 ? s : clamp(s * 0.24, 5, 16)
  const darkNeutralS = s < 8 ? s : clamp(s * 0.16, 3, 10)
  const borderS = s < 8 ? s : mode === 'light' ? clamp(s * 0.35, 4, 16) : clamp(s * 0.3, 4, 14)

  const background = surfaces
    ? surfaces.background
    : mode === 'light'
      ? hslToHex(h, surfaceS, 97)
      : hslToHex(h, darkSurfaceS, 10)
  const foreground = surfaces
    ? surfaces.foreground
    : mode === 'light'
      ? hslToHex(h, neutralS, 16)
      : hslToHex(h, darkNeutralS, 95)
  const card = surfaces ? surfaces.card : mode === 'light' ? hslToHex(h, surfaceS, 99) : hslToHex(h, darkSurfaceS, 13)
  const secondary = surfaces
    ? surfaces.secondary
    : mode === 'light'
      ? hslToHex(h, surfaceS, 93)
      : hslToHex(h, darkSurfaceS, 18)
  const muted = secondary
  const accent = surfaces
    ? surfaces.accent
    : mode === 'light'
      ? hslToHex(h, surfaceS, 92)
      : hslToHex(h, darkSurfaceS, 19)
  const mutedForeground = surfaces
    ? surfaces.mutedForeground
    : mode === 'light'
      ? hslToHex(h, neutralS, 45)
      : hslToHex(h, darkNeutralS, 70)
  const border = surfaces ? NEUTRAL_BORDER[mode] : hslToHex(h, borderS, mode === 'light' ? 86 : 28)
  const input = surfaces ? NEUTRAL_INPUT[mode] : border
  const ring = surfaces ? NEUTRAL_RING[mode] : primary
  const sidebar = surfaces
    ? surfaces.sidebar
    : mode === 'light'
      ? hslToHex(h, surfaceS, 95)
      : hslToHex(h, darkSurfaceS, 12)
  const secondaryForeground = surfaces ? surfaces.secondaryForeground : foreground
  const onPrimary = surfaces ? (luminance(primary) > 0.179 ? '#171717' : '#FAFAFA') : pickOn(primary)

  const tokens: Record<string, string> = {
    '--background': background,
    '--foreground': foreground,
    '--card': card,
    '--card-foreground': foreground,
    '--popover': card,
    '--popover-foreground': foreground,
    '--primary': primary,
    '--primary-foreground': onPrimary,
    '--secondary': secondary,
    '--secondary-foreground': secondaryForeground,
    '--muted': muted,
    '--muted-foreground': mutedForeground,
    '--accent': accent,
    '--accent-foreground': secondaryForeground,
    '--border': border,
    '--input': input,
    '--ring': ring,
    '--sidebar': sidebar,
    '--sidebar-foreground': foreground,
    '--sidebar-primary': primary,
    '--sidebar-primary-foreground': onPrimary,
    '--sidebar-accent': secondary,
    '--sidebar-accent-foreground': secondaryForeground,
    '--sidebar-border': border,
    '--sidebar-ring': ring,
  }

  if (surfaces) {
    NEUTRAL_CHARTS.forEach((color, index) => {
      tokens[`--chart-${index + 1}`] = color
    })
  } else {
    const chartS = clamp(s, 45, 68)
    const chartL = mode === 'light' ? 55 : 68
    CHART_HUE_OFFSETS.forEach((offset, index) => {
      tokens[`--chart-${index + 1}`] = hslToHex(h + offset, chartS, chartL)
    })
  }

  const tagS = s < 8 ? s : clamp(s, 48, 72)
  const tagL = mode === 'light' ? 38 : 74
  const tagRoles: { role: string; hue: number }[] = [
    { role: 'owner', hue: h },
    { role: 'admin', hue: h + 42 },
    { role: 'member', hue: h - 42 },
  ]
  const emitTags = (prefix: string, bg: string) => {
    for (const { role, hue } of tagRoles) {
      const tagBase = hslToHex(hue, tagS, tagL)
      const tagBg = srgbMix(bg, tagBase, 0.16)
      tokens[`${prefix}-${role}-fg`] = readable(tagBase, [tagBg], 4.5)
      tokens[`${prefix}-${role}-bg`] = tagBg
    }
  }
  emitTags('--tag', background)

  const senderS = s < 8 ? s : clamp(s, 45, 70)
  const senderL = mode === 'light' ? 38 : 72
  SENDER_HUE_OFFSETS.forEach((offset, index) => {
    const sender = hslToHex(h + offset, senderS, senderL)
    tokens[`--sender-${index + 1}`] = readable(sender, [background, card, secondary], 4.5)
  })

  const dangerSeed = mode === 'light' ? '#DC2626' : '#F87171'
  const emitBubble = (surface: 'primary' | 'secondary', bg: string, fg: string) => {
    const track = srgbMix(bg, fg, 0.3)
    tokens[`--bubble-${surface}-fg`] = fg
    tokens[`--bubble-${surface}-muted`] = readable(srgbMix(bg, fg, 0.22), [bg], 4.5)
    tokens[`--bubble-${surface}-track`] = track
    tokens[`--bubble-${surface}-danger`] = readable(dangerSeed, [bg], 4.5)
    if (surface === 'primary') {
      tokens['--bubble-primary-fill'] = fg
      tokens['--bubble-primary-btn-bg'] = fg
      tokens['--bubble-primary-btn-fg'] = bg
    } else {
      tokens['--bubble-secondary-fill'] = readable(primary, [bg, track], 3)
      tokens['--bubble-secondary-btn-bg'] = primary
      tokens['--bubble-secondary-btn-fg'] = onPrimary
    }
    emitTags(`--bubble-${surface}-tag`, bg)
  }
  emitBubble('primary', primary, onPrimary)
  emitBubble('secondary', secondary, secondaryForeground)

  return tokens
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
