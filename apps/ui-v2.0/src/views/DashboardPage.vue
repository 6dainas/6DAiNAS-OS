<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import AiInsightsCard from '@/components/AiInsightsCard.vue'
import FavoriteAppsCard from '@/components/FavoriteAppsCard.vue'
import MetricCard from '@/components/MetricCard.vue'
import StorageOverviewCard from '@/components/StorageOverviewCard.vue'
import SystemHealthCard from '@/components/SystemHealthCard.vue'
import { dashboardService } from '@/services/dashboard'
import type { DashboardSnapshot } from '@/types/dashboard'

const snapshot = ref<DashboardSnapshot | null>(null)
const now = ref(new Date())
let clockTimer: ReturnType<typeof setInterval> | undefined

const time = computed(() => new Intl.DateTimeFormat('en-US', {
  hour: '2-digit',
  minute: '2-digit',
}).format(now.value))

const date = computed(() => new Intl.DateTimeFormat('en-US', {
  weekday: 'short',
  month: 'short',
  day: 'numeric',
  year: 'numeric',
}).format(now.value))

onMounted(async () => {
  snapshot.value = await dashboardService.getSnapshot()
  clockTimer = setInterval(() => {
    now.value = new Date()
  }, 30_000)
})

onBeforeUnmount(() => {
  if (clockTimer) clearInterval(clockTimer)
})
</script>

<template>
  <main class="dashboard-page">
    <div v-if="snapshot" class="dashboard-content">
      <section class="dashboard-hero dashboard-card">
        <div class="welcome-copy">
          <h1>Welcome back, {{ snapshot.userName }} <span aria-hidden="true">👋</span></h1>
          <p>Here's what's happening with your 6DAiNAS today.</p>
        </div>
        <div class="dashboard-clock">
          <strong>{{ time }}</strong>
          <span>{{ date }}</span>
        </div>
        <div class="metric-grid">
          <MetricCard v-for="metric in snapshot.metrics" :key="metric.id" :metric="metric" />
        </div>
      </section>

      <section class="dashboard-grid dashboard-grid-top">
        <SystemHealthCard :health="snapshot.health" />
        <StorageOverviewCard :storage="snapshot.storage" />
      </section>

      <section class="dashboard-grid dashboard-grid-bottom">
        <FavoriteAppsCard :apps="snapshot.favoriteApps" />
        <AiInsightsCard :insights="snapshot.insights" />
      </section>
    </div>
    <div v-else class="dashboard-loading" role="status">Loading dashboard…</div>
  </main>
</template>
