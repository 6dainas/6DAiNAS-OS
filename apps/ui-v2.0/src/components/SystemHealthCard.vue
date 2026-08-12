<script setup lang="ts">
import { Check, HeartPulse } from '@lucide/vue'
import type { DashboardSnapshot } from '@/types/dashboard'

defineProps<{
  health: DashboardSnapshot['health']
}>()
</script>

<template>
  <article class="dashboard-card health-card">
    <h2>System Health</h2>
    <div class="health-content">
      <div class="health-gauge" :style="{ '--score': `${health.score * 3.6}deg` }">
        <div class="health-gauge-inner">
          <HeartPulse :size="37" />
          <strong>{{ health.status }}</strong>
        </div>
      </div>
      <div class="health-checks">
        <ul>
          <li v-for="check in health.checks" :key="check.label">
            <span><Check :size="12" stroke-width="3" /></span>
            {{ check.label }}
          </li>
        </ul>
        <button class="secondary-button" type="button">Run Health Check</button>
      </div>
    </div>
  </article>
</template>
