<script setup lang="ts">
import { ALargeSmall, Check, ChevronRight, RefreshCw, Search } from '@lucide/vue'
import { computed, onMounted, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { listLocalFonts } from '~/lib/localFonts'
import {
  CHAT_FONT_SIZE_ORDER,
  CHAT_FONT_SIZES,
  FONT_PRESETS,
  fontState,
  resolveFontStack,
  sanitizeFontFamily,
  setChatFontSize,
  setCustomFont,
  setFontPreset,
} from '~/lib/theme'

const { t } = useI18n()
const isTauri = useIsTauri()

const sizeOpen = ref(false)
const sizeIndex = computed(() => CHAT_FONT_SIZE_ORDER.indexOf(fontState.size))

function onSizeSlide(value: number[] | number | undefined) {
  if (value === undefined) return
  const index = Array.isArray(value) ? (value[0] ?? 0) : value
  const size = CHAT_FONT_SIZE_ORDER[index]
  if (size) setChatFontSize(size)
}

const customInput = ref(fontState.custom)
watch(
  () => fontState.custom,
  (value) => {
    customInput.value = value
  },
)

function applyCustom() {
  if (!setCustomFont(customInput.value)) {
    toast.error(t('settings.font.invalid'))
    return
  }
  customInput.value = fontState.custom
}

const localFonts = ref<string[]>([])
const localLoading = ref(false)
const localFailed = ref(false)
const localSearch = ref('')

async function loadLocalFonts() {
  if (!isTauri.value) return
  localLoading.value = true
  localFailed.value = false
  try {
    const names = await listLocalFonts()
    const sanitized = names
      .map((name) => sanitizeFontFamily(name))
      .filter((name): name is string => typeof name === 'string')
    localFonts.value = Array.from(new Set(sanitized))
  } catch {
    localFailed.value = true
    localFonts.value = []
  } finally {
    localLoading.value = false
  }
}

const filteredLocalFonts = computed(() => {
  const query = localSearch.value.trim().toLowerCase()
  const matched = query ? localFonts.value.filter((name) => name.toLowerCase().includes(query)) : localFonts.value
  return matched.slice(0, 50)
})

function pickLocalFont(name: string) {
  if (!setCustomFont(name)) return
  customInput.value = fontState.custom
}

onMounted(() => {
  if (isTauri.value) void loadLocalFonts()
})
</script>

<template>
  <div class="space-y-4">
    <div class="space-y-1.5">
      <p class="text-xs text-muted-foreground">{{ $t('settings.font.family') }}</p>
      <div class="grid grid-cols-2 gap-2" role="radiogroup" :aria-label="$t('settings.font.family')">
        <button
          v-for="preset in FONT_PRESETS"
          :key="preset.key"
          type="button"
          role="radio"
          :aria-checked="fontState.preset === preset.key"
          class="flex items-center justify-between gap-2 rounded-lg border bg-card px-3 py-2 text-sm font-medium transition-colors hover:border-primary/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          :class="fontState.preset === preset.key ? 'border-primary ring-1 ring-primary' : 'border-border'"
          @click="setFontPreset(preset.key)"
        >
          <span class="truncate" :style="{ fontFamily: preset.stack }">{{ $t(preset.labelKey) }}</span>
          <Check v-if="fontState.preset === preset.key" class="size-4 shrink-0 text-primary" />
        </button>
      </div>
    </div>

    <div class="space-y-1.5">
      <p class="text-xs text-muted-foreground">{{ $t('settings.font.custom') }}</p>
      <div class="flex gap-2">
        <UiInput
          v-model="customInput"
          :placeholder="$t('settings.font.custom.placeholder')"
          maxlength="64"
          :aria-label="$t('settings.font.custom')"
          @keydown.enter="applyCustom"
        />
        <UiButton type="button" variant="outline" class="shrink-0" @click="applyCustom">
          {{ $t('settings.font.custom.apply') }}
        </UiButton>
      </div>
      <p class="text-xs text-muted-foreground">{{ $t('settings.font.custom.hint') }}</p>
    </div>

    <div v-if="isTauri" class="space-y-1.5">
      <p class="text-xs text-muted-foreground">{{ $t('settings.font.local') }}</p>
      <div v-if="localLoading" class="rounded-lg border bg-card px-3 py-2 text-xs text-muted-foreground">
        {{ $t('settings.font.local.loading') }}
      </div>
      <div v-else-if="localFailed" class="flex flex-wrap items-center gap-2 rounded-lg border bg-card px-3 py-2">
        <p class="min-w-0 flex-1 text-xs text-muted-foreground">{{ $t('settings.font.local.failed') }}</p>
        <UiButton type="button" variant="outline" size="sm" class="h-8" @click="loadLocalFonts">
          <RefreshCw class="size-3.5" />{{ $t('settings.font.local.retry') }}
        </UiButton>
      </div>
      <template v-else>
        <div class="relative">
          <Search
            class="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground"
          />
          <UiInput
            v-model="localSearch"
            class="pl-8"
            :placeholder="$t('settings.font.local.search')"
            :aria-label="$t('settings.font.local.search')"
          />
        </div>
        <p v-if="!filteredLocalFonts.length" class="rounded-lg border bg-card px-3 py-2 text-xs text-muted-foreground">
          {{ $t('settings.font.local.empty') }}
        </p>
        <div v-else class="max-h-56 overflow-y-auto rounded-lg border bg-card p-1">
          <button
            v-for="name in filteredLocalFonts"
            :key="name"
            type="button"
            class="flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-sm transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            :class="fontState.preset === 'custom' && fontState.custom === name ? 'bg-accent' : ''"
            @click="pickLocalFont(name)"
          >
            <span class="truncate" :style="{ fontFamily: `'${name}', sans-serif` }">{{ name }}</span>
            <Check
              v-if="fontState.preset === 'custom' && fontState.custom === name"
              class="size-3.5 shrink-0 text-primary"
            />
          </button>
        </div>
      </template>
    </div>

    <div class="space-y-1.5">
      <UiButton type="button" variant="outline" class="w-full justify-between" @click="sizeOpen = true">
        <span class="flex items-center gap-2">
          <ALargeSmall class="size-3.5 shrink-0" />{{ $t('settings.font.size') }}
        </span>
        <span class="flex items-center gap-1.5 text-muted-foreground">
          {{ $t(`settings.font.size.${fontState.size}`) }}
          <ChevronRight class="size-3.5 shrink-0" />
        </span>
      </UiButton>
    </div>

    <UixModal
      v-model:open="sizeOpen"
      :title="$t('settings.font.size')"
      :description="$t('settings.font.size.desc')"
      no-footer
    >
      <div class="space-y-4">
        <div
          class="flex flex-col gap-2 rounded-lg border bg-background/60 p-3"
          :style="{ fontFamily: resolveFontStack(), fontSize: CHAT_FONT_SIZES[fontState.size] }"
        >
          <div
            class="max-w-[80%] self-start rounded-xl bg-secondary px-2.5 py-1 leading-snug text-secondary-foreground"
          >
            {{ $t('settings.font.size.preview') }}
          </div>
          <div class="max-w-[80%] self-end rounded-xl bg-primary px-2.5 py-1 leading-snug text-primary-foreground">
            {{ $t('settings.font.size.preview') }}
          </div>
        </div>
        <div class="space-y-2">
          <UiSlider
            :model-value="[sizeIndex]"
            :min="0"
            :max="CHAT_FONT_SIZE_ORDER.length - 1"
            :step="1"
            @update:model-value="onSizeSlide"
          />
          <div class="grid grid-cols-7 gap-1 text-center text-[10px] leading-tight">
            <span
              v-for="(size, index) in CHAT_FONT_SIZE_ORDER"
              :key="size"
              :class="index === sizeIndex ? 'font-medium text-foreground' : 'text-muted-foreground'"
            >
              {{ $t(`settings.font.size.${size}`) }}
            </span>
          </div>
        </div>
      </div>
    </UixModal>
  </div>
</template>
