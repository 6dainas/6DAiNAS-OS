<script setup lang="ts">
import { computed } from 'vue'
import { t } from '@/i18n'
import AppIcon from './AppIcon.vue'
import type { Metric } from '@/types/dashboard'

const props = defineProps<{
  metric: Metric
}>()

// The line needs two samples; the first poll of a session has one.
const chartPoints = computed(() => {
  const chart = props.metric.chart
  if (!chart || chart.length < 2) return ''
  const maximum = Math.max(...chart, 1)
  return chart.map((value, index) => `${((index / (chart.length - 1)) * 120).toFixed(1)},${(35 - (value / maximum) * 28).toFixed(1)}`).join(' ')
})
</script>

<template>
  <article class="ui-card kpi" :class="[`tone-${metric.tone}`, { unavailable: !metric.available }]" :aria-label="`${metric.label}: ${metric.available ? metric.value : t('unavailable')}`">
    <div class="kpi-label"><AppIcon :name="metric.icon" :size="16" /><span>{{ metric.label }}</span></div>
    <strong class="kpi-value">{{ metric.value }}</strong>
    <p class="kpi-detail">{{ metric.detail }}</p>
    <svg v-if="metric.available && chartPoints" class="kpi-chart" viewBox="0 0 120 38" preserveAspectRatio="none" aria-hidden="true">
      <defs>
        <linearGradient :id="`kpi-fill-${metric.id}`" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stop-color="currentColor" stop-opacity=".28" />
          <stop offset="1" stop-color="currentColor" stop-opacity="0" />
        </linearGradient>
      </defs>
      <polygon :points="`0,38 ${chartPoints} 120,38`" :fill="`url(#kpi-fill-${metric.id})`" />
      <polyline :points="chartPoints" fill="none" stroke="currentColor" stroke-width="1.6" vector-effect="non-scaling-stroke" />
    </svg>
  </article>
</template>
