<script setup lang="ts">
import { computed, ref } from 'vue'
import { mentionUserId, segmentRichText } from '~/lib/richtext'
import type { RichEntity, RichSegment } from '~/lib/richtext'
import { cn } from '~/lib/utils'

const props = withDefaults(defineProps<{ text: string; entities?: RichEntity[] }>(), {
  entities: () => [],
})

const { openExternal } = useOpener()
const revealed = ref<Record<string, boolean>>({})

const segments = computed(() => segmentRichText(props.text, props.entities))

function spoilerKeys(segment: RichSegment): string[] {
  return segment.marks
    .filter((mark) => mark.type === 'spoiler')
    .map((mark) => `${mark.type}:${mark.offset}:${mark.length}`)
}

function spoiled(segment: RichSegment): boolean {
  const keys = spoilerKeys(segment)
  if (!keys.length) return false
  return keys.some((key) => !revealed.value[key])
}

function reveal(segment: RichSegment) {
  const keys = spoilerKeys(segment)
  if (!keys.length) return
  const next = { ...revealed.value }
  for (const key of keys) next[key] = true
  revealed.value = next
}

function linkOf(segment: RichSegment): string {
  const link = segment.marks.find((mark) => mark.type === 'link')
  return link?.url ?? ''
}

function mentionOf(segment: RichSegment): string {
  const mention = segment.marks.find((mark) => mark.type === 'mention')
  return mention?.url ?? ''
}

function classesOf(segment: RichSegment): string {
  const types = new Set(segment.marks.map((mark) => mark.type))
  return cn(
    types.has('bold') && 'font-bold',
    types.has('italic') && 'italic',
    types.has('underline') && 'underline underline-offset-2',
    types.has('strikethrough') && 'line-through',
    types.has('code') &&
      'rounded bg-[color-mix(in_oklch,currentColor_15%,transparent)] px-1 py-0.5 font-mono text-[0.92em]',
    types.has('pre') && 'bg-[color-mix(in_oklch,currentColor_10%,transparent)] font-mono text-[0.92em]',
    types.has('quote') && 'border-l-2 border-current/50 pl-2 italic opacity-85',
    spoiled(segment) && 'cursor-pointer select-none blur-[5px]',
  )
}

async function openLink(segment: RichSegment) {
  await openExternal(linkOf(segment))
}

function openMention(segment: RichSegment) {
  const userId = mentionUserId(mentionOf(segment))
  if (!userId) return
  void navigateTo({ name: 'user', params: { id: userId } })
}
</script>

<template>
  <div class="whitespace-pre-wrap break-words">
    <template v-for="segment in segments" :key="segment.key">
      <button
        v-if="mentionOf(segment)"
        type="button"
        class="cursor-pointer rounded bg-[color-mix(in_oklch,currentColor_15%,transparent)] px-0.5 font-medium text-current transition-colors hover:bg-[color-mix(in_oklch,currentColor_25%,transparent)]"
        :class="classesOf(segment)"
        @click.stop="openMention(segment)"
      >
        {{ segment.text }}
      </button>
      <button
        v-else-if="linkOf(segment)"
        type="button"
        class="cursor-pointer underline underline-offset-2 hover:opacity-80"
        :class="classesOf(segment)"
        @click="openLink(segment)"
      >
        {{ segment.text }}
      </button>
      <span v-else :class="classesOf(segment)" @click="reveal(segment)">{{ segment.text }}</span>
    </template>
  </div>
</template>
