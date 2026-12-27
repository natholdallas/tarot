<script setup lang="ts">
import { VisAxis, VisLine, VisXYContainer } from '@unovis/vue'
import { useTheme } from 'vuetify'

type Tone = 'primary' | 'info' | 'success' | 'warning'
type Point = { date: string; value: number }
type ChartPoint = Point & { x: number }

const props = withDefaults(defineProps<{ points: Point[]; tone?: Tone }>(), { tone: 'primary' })

const theme = useTheme()
const palette = computed<Record<string, string>>(
  () => (theme.current.value?.colors ?? {}) as unknown as Record<string, string>,
)
const fallback: Record<Tone, string> = {
  primary: '#C0562B',
  info: '#2E6F95',
  success: '#4F7A3A',
  warning: '#B07A1E',
}
const color = computed(() => palette.value[props.tone] || fallback[props.tone])

const data = computed<ChartPoint[]>(() => props.points.map((p, i) => ({ ...p, x: i })))
const x = (d: ChartPoint) => d.x
const y = (d: ChartPoint) => d.value

function formatX(v: number): string {
  const p = data.value[Math.round(v)]
  return p ? p.date.slice(5) : ''
}
function formatY(v: number): string {
  return Number.isInteger(v) ? String(v) : v.toFixed(1)
}
</script>

<template>
  <VisXYContainer :data="data" :height="220" :margin="{ top: 8, left: 40, bottom: 28, right: 12 }">
    <VisLine :x="x" :y="y" :color="color" :line-width="2" />
    <VisAxis type="x" :x="x" :tick-format="formatX" :grid-line="false" :tick-min-spacing="48" />
    <VisAxis type="y" :y="y" :tick-format="formatY" :grid-line="true" :tick-min-spacing="24" />
  </VisXYContainer>
</template>
