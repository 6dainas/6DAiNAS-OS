<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  values: number[]
  color?: string
  maximum?: number
}>(), { color: 'var(--accent)', maximum: 100 })

const points = computed(() => {
  if (!props.values.length) return ''
  const maximum = Math.max(props.maximum, ...props.values, 1)
  const values = props.values.length === 1 ? [props.values[0], props.values[0]] : props.values
  return values.map((value, index) => `${index / (values.length - 1) * 100},${40 - value / maximum * 36}`).join(' ')
})
</script>

<template>
  <svg class="analytics-line-chart" viewBox="0 0 100 44" preserveAspectRatio="none" aria-hidden="true">
    <line v-for="y in [4, 13, 22, 31, 40]" :key="y" x1="0" :y1="y" x2="100" :y2="y" />
    <!-- The colour is a theme token, so it goes through style: a presentation attribute does not resolve var() everywhere. -->
    <polyline v-if="points" :points="points" fill="none" :style="{ stroke: color }" stroke-width="1.4" vector-effect="non-scaling-stroke" />
  </svg>
</template>
