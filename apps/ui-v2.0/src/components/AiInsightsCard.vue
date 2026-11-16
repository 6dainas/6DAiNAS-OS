<script setup lang="ts">
import AppIcon from './AppIcon.vue'
import type { Insight } from '@/types/dashboard'

defineProps<{
  insights: Insight[]
}>()
</script>

<template>
  <article class="dashboard-card insights-card">
    <div class="card-heading-row">
      <h2>System Insights <small>DERIVED LOCALLY</small></h2>
    </div>
    <div class="insight-grid">
      <div v-for="insight in insights" :key="insight.id" class="insight-item" :class="`tone-${insight.tone}`">
        <div class="insight-title">
          <span><AppIcon :name="insight.icon" :size="16" /></span>
          <strong>{{ insight.title }}</strong>
        </div>
        <p>{{ insight.description }}</p>
        <span class="insight-action-label">{{ insight.action }}</span>
      </div>
    </div>
  </article>
</template>
