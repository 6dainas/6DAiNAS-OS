<script setup lang="ts">
import { computed } from 'vue'
import AppIcon from './AppIcon.vue'
import type { Metric } from '@/types/dashboard'

const props = defineProps<{
  metric: Metric
}>()

const chartPoints = computed(() => {
  if (!props.metric.chart?.length) return ''
  const maximum = Math.max(...props.metric.chart, 1)
  return props.metric.chart
    .map((value, index) => {
      const x = (index / (props.metric.chart!.length - 1)) * 120
      const y = 35 - (value / maximum) * 28
      return `${x},${y}`
    })
    .join(' ')
})
</script>

<template>
  <article class="metric-card" :class="[`tone-${metric.tone}`, { unavailable: !metric.available }]" :aria-label="`${metric.label}: ${metric.available ? metric.value : 'unavailable'}`">
    <div class="metric-heading">
      <span class="metric-icon"><AppIcon :name="metric.icon" :size="18" /></span>
      <span>{{ metric.label }}</span>
    </div>
    <strong class="metric-value">{{ metric.value }}</strong>
    <p>{{ metric.detail }}</p>
    <svg v-if="metric.available && chartPoints" class="metric-chart" viewBox="0 0 120 38" preserveAspectRatio="none" aria-hidden="true">
      <defs>
        <linearGradient :id="`fill-${metric.id}`" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stop-color="currentColor" stop-opacity=".3" />
          <stop offset="1" stop-color="currentColor" stop-opacity="0" />
        </linearGradient>
      </defs>
      <polygon :points="`0,38 ${chartPoints} 120,38`" :fill="`url(#fill-${metric.id})`" />
      <polyline :points="chartPoints" fill="none" stroke="currentColor" stroke-width="1.2" vector-effect="non-scaling-stroke" />
    </svg>
  </article>
</template>
