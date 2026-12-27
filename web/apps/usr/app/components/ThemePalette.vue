<script setup lang="ts">
import { Palette } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import {
  PALETTE_PRESETS,
  hasCustomPalette,
  loadPalette,
  normalizeHex,
  paletteState,
  resetPalette,
  resolveColor,
  setPaletteColor,
  setPalettePreset,
} from '~/lib/theme'
import type { PalettePreset, ThemeMode } from '~/lib/theme'

loadPalette()

const appConfig = useAppConfig()

const light = computed(() => paletteState.light ?? resolveColor(appConfig.theme?.primary, 'light'))
const dark = computed(() => paletteState.dark ?? resolveColor(appConfig.theme?.primary, 'dark'))
const custom = computed(() => hasCustomPalette())
const lightInput = ref(light.value)
const darkInput = ref(dark.value)

watch(light, (value) => {
  lightInput.value = value
})
watch(dark, (value) => {
  darkInput.value = value
})

function commitHex(mode: ThemeMode) {
  const draft = mode === 'light' ? lightInput.value : darkInput.value
  const hex = normalizeHex(draft)
  if (!hex) {
    if (mode === 'light') lightInput.value = light.value
    else darkInput.value = dark.value
    return
  }
  setPaletteColor(mode, hex)
  if (mode === 'light') lightInput.value = hex
  else darkInput.value = hex
}

function inputValue(event: Event): string {
  return (event.target as HTMLInputElement).value
}

function isPreset(preset: PalettePreset): boolean {
  return light.value.toUpperCase() === preset.light && dark.value.toUpperCase() === preset.dark
}
</script>

<template>
  <div class="space-y-3 p-4">
    <div class="flex items-center gap-3">
      <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
        <Palette class="size-4" />
      </span>
      <div class="min-w-0 flex-1 space-y-0.5">
        <p class="text-sm font-medium">{{ $t('settings.palette') }}</p>
        <p class="text-xs text-muted-foreground">{{ $t('settings.palette.desc') }}</p>
      </div>
      <UiButton v-if="custom" variant="ghost" size="sm" class="h-8" @click="resetPalette()">
        {{ $t('settings.palette.reset') }}
      </UiButton>
    </div>

    <div class="space-y-2">
      <p class="text-xs text-muted-foreground">{{ $t('settings.palette.preset') }}</p>
      <div class="flex flex-wrap gap-2" role="radiogroup" :aria-label="$t('settings.palette.preset')">
        <button
          v-for="preset in PALETTE_PRESETS"
          :key="preset.key"
          type="button"
          role="radio"
          :aria-label="preset.key"
          :aria-checked="isPreset(preset)"
          class="relative size-9 shrink-0 overflow-hidden rounded-full border ring-offset-2 ring-offset-card transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          :class="isPreset(preset) ? 'ring-2 ring-primary' : 'border-border hover:scale-105'"
          @click="setPalettePreset(preset)"
        >
          <span
            class="absolute inset-0"
            :style="{ background: `linear-gradient(135deg, ${preset.light} 0 50%, ${preset.dark} 50% 100%)` }"
          />
        </button>
      </div>
    </div>

    <div class="space-y-2">
      <p class="text-xs text-muted-foreground">{{ $t('settings.palette.custom') }}</p>
      <div class="grid gap-3 sm:grid-cols-2">
        <div
          class="flex items-center gap-3 rounded-lg border bg-background/50 px-3 py-2 focus-within:ring-2 focus-within:ring-ring"
        >
          <span class="min-w-0 flex-1 space-y-1">
            <span class="block text-xs text-muted-foreground">{{ $t('settings.palette.light') }}</span>
            <UiInput
              v-model="lightInput"
              maxlength="7"
              class="h-8 w-28 font-mono text-sm"
              :aria-label="$t('settings.palette.light')"
              @keydown.enter="commitHex('light')"
              @blur="commitHex('light')"
            />
          </span>
          <input
            type="color"
            class="size-8 shrink-0 cursor-pointer rounded-md border border-border bg-transparent p-0.5"
            :value="light"
            :aria-label="$t('settings.palette.light')"
            @input="setPaletteColor('light', inputValue($event))"
          />
        </div>
        <div
          class="flex items-center gap-3 rounded-lg border bg-background/50 px-3 py-2 focus-within:ring-2 focus-within:ring-ring"
        >
          <span class="min-w-0 flex-1 space-y-1">
            <span class="block text-xs text-muted-foreground">{{ $t('settings.palette.dark') }}</span>
            <UiInput
              v-model="darkInput"
              maxlength="7"
              class="h-8 w-28 font-mono text-sm"
              :aria-label="$t('settings.palette.dark')"
              @keydown.enter="commitHex('dark')"
              @blur="commitHex('dark')"
            />
          </span>
          <input
            type="color"
            class="size-8 shrink-0 cursor-pointer rounded-md border border-border bg-transparent p-0.5"
            :value="dark"
            :aria-label="$t('settings.palette.dark')"
            @input="setPaletteColor('dark', inputValue($event))"
          />
        </div>
      </div>
    </div>
  </div>
</template>
