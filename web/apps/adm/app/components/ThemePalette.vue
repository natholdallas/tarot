<script setup lang="ts">
import { computed } from 'vue'
import {
  PALETTE_PRESETS,
  hasCustomPalette,
  loadPalette,
  paletteState,
  resetPalette,
  resolveColor,
  setPaletteColor,
  setPalettePreset,
} from '~/lib/theme'
import type { PalettePreset } from '~/lib/theme'

loadPalette()

const appConfig = useAppConfig()

const light = computed(() => paletteState.light ?? resolveColor(appConfig.theme?.primary, 'light'))
const dark = computed(() => paletteState.dark ?? resolveColor(appConfig.theme?.primary, 'dark'))
const custom = computed(() => hasCustomPalette())

function inputValue(event: Event): string {
  return (event.target as HTMLInputElement).value
}

function isPreset(preset: PalettePreset): boolean {
  return light.value.toUpperCase() === preset.light && dark.value.toUpperCase() === preset.dark
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <div class="flex items-center gap-3">
      <VIcon icon="mdi-palette" size="20" class="text-medium-emphasis" />
      <div class="min-w-0 flex-1">
        <p class="text-body-medium font-weight-medium">{{ $t('settings.palette') }}</p>
        <p class="text-body-small text-medium-emphasis">{{ $t('settings.palette.desc') }}</p>
      </div>
      <VBtn v-if="custom" variant="text" size="small" class="text-none" @click="resetPalette()">
        {{ $t('settings.palette.reset') }}
      </VBtn>
    </div>

    <div>
      <p class="mb-2 text-body-small font-weight-medium text-medium-emphasis">
        {{ $t('settings.palette.preset') }}
      </p>
      <div class="flex flex-wrap gap-2" role="radiogroup" :aria-label="$t('settings.palette.preset')">
        <button
          v-for="preset in PALETTE_PRESETS"
          :key="preset.key"
          type="button"
          role="radio"
          :aria-label="preset.key"
          :aria-checked="isPreset(preset)"
          class="relative size-9 shrink-0 overflow-hidden rounded-full border transition focus-visible:outline-none"
          :class="isPreset(preset) ? 'ring-2 ring-primary' : 'border-on-surface/15 hover:scale-105'"
          @click="setPalettePreset(preset)"
        >
          <span
            class="absolute inset-0"
            :style="{ background: `linear-gradient(135deg, ${preset.light} 0 50%, ${preset.dark} 50% 100%)` }"
          />
        </button>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <label class="flex items-center gap-3 rounded-lg border border-on-surface/10 px-3 py-2">
        <span class="min-w-0 flex-1">
          <span class="block text-body-small text-medium-emphasis">{{ $t('settings.palette.light') }}</span>
          <span class="block font-mono text-body-medium">{{ light }}</span>
        </span>
        <input
          type="color"
          class="h-8 w-10 shrink-0 cursor-pointer rounded border border-on-surface/10 bg-transparent p-0.5"
          :value="light"
          :aria-label="$t('settings.palette.light')"
          @input="setPaletteColor('light', inputValue($event))"
        />
      </label>
      <label class="flex items-center gap-3 rounded-lg border border-on-surface/10 px-3 py-2">
        <span class="min-w-0 flex-1">
          <span class="block text-body-small text-medium-emphasis">{{ $t('settings.palette.dark') }}</span>
          <span class="block font-mono text-body-medium">{{ dark }}</span>
        </span>
        <input
          type="color"
          class="h-8 w-10 shrink-0 cursor-pointer rounded border border-on-surface/10 bg-transparent p-0.5"
          :value="dark"
          :aria-label="$t('settings.palette.dark')"
          @input="setPaletteColor('dark', inputValue($event))"
        />
      </label>
    </div>
  </div>
</template>
