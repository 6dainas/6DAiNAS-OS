<script setup lang="ts">
import { AlertTriangle, Check, HeartPulse, X } from '@lucide/vue'
import type { DashboardSnapshot } from '@/types/dashboard'

defineProps<{
  health: DashboardSnapshot['health']
  refreshing: boolean
}>()

const emit = defineEmits<{ refresh: [] }>()
</script>

<template>
  <article class="dashboard-card health-card">
    <h2>System Health</h2>
    <div class="health-content">
      <div class="health-gauge" :class="{ unavailable: health.score === null }" :style="{ '--score': `${(health.score ?? 0) * 3.6}deg` }">
        <div class="health-gauge-inner">
          <HeartPulse :size="37" />
          <strong>{{ health.status }}</strong>
        </div>
      </div>
      <div class="health-checks">
        <ul>
          <li v-for="check in health.checks" :key="check.label" :class="{ unhealthy: check.available && !check.healthy, unavailable: !check.available }">
            <span><AlertTriangle v-if="!check.available" :size="12" stroke-width="3" /><Check v-else-if="check.healthy" :size="12" stroke-width="3" /><X v-else :size="12" stroke-width="3" /></span>
            {{ check.label }}
          </li>
        </ul>
        <button class="secondary-button" type="button" :disabled="refreshing" @click="emit('refresh')">
          {{ refreshing ? 'Checking…' : health.complete ? 'Refresh Health Check' : 'Retry Health Data' }}
        </button>
      </div>
    </div>
  </article>
</template>
