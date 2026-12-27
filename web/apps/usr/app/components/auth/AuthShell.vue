<script setup lang="ts">
import { ShieldCheck, Sparkles, Type } from '@lucide/vue'

defineProps<{
  title: string
  description: string
}>()

const features = [
  { key: 'sign.in.brand.feature.theme', icon: Sparkles },
  { key: 'sign.in.brand.feature.font', icon: Type },
  { key: 'sign.in.brand.feature.secure', icon: ShieldCheck },
] as const
</script>

<template>
  <div class="min-h-full overflow-y-auto">
    <div class="mx-auto flex min-h-full w-full max-w-5xl items-center justify-center p-4 sm:p-6">
      <div class="grid w-full gap-6 lg:grid-cols-[1fr_460px] lg:items-center lg:gap-10">
        <section
          class="relative hidden min-h-[560px] overflow-hidden rounded-3xl border bg-card/70 p-8 lg:flex lg:flex-col lg:justify-center"
        >
          <div
            class="pointer-events-none absolute inset-0"
            :style="{
              background:
                'radial-gradient(circle at 18% 18%, color-mix(in srgb, var(--primary) 26%, transparent), transparent 55%), radial-gradient(circle at 82% 76%, color-mix(in srgb, var(--primary) 18%, transparent), transparent 50%)',
            }"
            aria-hidden="true"
          />
          <div
            class="pointer-events-none absolute inset-0 opacity-40"
            :style="{
              backgroundImage:
                'linear-gradient(to right, color-mix(in srgb, var(--border) 70%, transparent) 1px, transparent 1px), linear-gradient(to bottom, color-mix(in srgb, var(--border) 70%, transparent) 1px, transparent 1px)',
              backgroundSize: '36px 36px',
            }"
            aria-hidden="true"
          />

          <div class="relative z-10 flex flex-col gap-8">
            <div class="flex items-center gap-2.5">
              <span class="grid size-9 place-items-center rounded-xl bg-primary text-primary-foreground shadow-sm">
                <Sparkles class="size-4.5" />
              </span>
              <span class="text-lg font-semibold tracking-tight">{{ $t('app.name') }}</span>
            </div>

            <div class="space-y-3">
              <h1 class="text-3xl leading-tight font-semibold text-foreground">
                {{ $t('sign.in.brand.title') }}
              </h1>
              <p class="max-w-sm text-sm leading-relaxed text-muted-foreground">
                {{ $t('sign.in.brand.desc') }}
              </p>
            </div>

            <ul class="space-y-3">
              <li
                v-for="feature in features"
                :key="feature.key"
                class="flex items-center gap-3 text-sm text-foreground"
              >
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-primary/10 text-primary">
                  <component :is="feature.icon" class="size-4" />
                </span>
                {{ $t(feature.key) }}
              </li>
            </ul>
          </div>
        </section>

        <div class="w-full max-w-[460px] justify-self-center space-y-4 lg:justify-self-end">
          <div class="flex items-center justify-center gap-2 lg:hidden">
            <span class="grid size-8 place-items-center rounded-lg bg-primary text-primary-foreground shadow-sm">
              <Sparkles class="size-4" />
            </span>
            <span class="text-base font-semibold tracking-tight">{{ $t('app.name') }}</span>
          </div>

          <div class="rounded-2xl border bg-card/85 p-6 shadow-xl backdrop-blur">
            <header class="space-y-1.5 pb-5">
              <UiCardTitle>{{ title }}</UiCardTitle>
              <UiCardDescription>{{ description }}</UiCardDescription>
            </header>
            <slot />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
