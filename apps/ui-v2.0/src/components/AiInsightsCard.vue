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
      <h2>AI Insights</h2>
      <button class="secondary-button small" type="button">View all</button>
    </div>
    <div class="insight-grid">
      <div v-for="insight in insights" :key="insight.id" class="insight-item" :class="`tone-${insight.tone}`">
        <div class="insight-title">
          <span><AppIcon :name="insight.icon" :size="16" /></span>
          <strong>{{ insight.title }}</strong>
        </div>
        <p>{{ insight.description }}</p>
        <button class="secondary-button" type="button">{{ insight.action }}</button>
      </div>
    </div>
    <div class="carousel-dots" aria-label="AI insight page 2 of 4">
      <i /><i class="active" /><i /><i />
    </div>
  </article>
</template>
