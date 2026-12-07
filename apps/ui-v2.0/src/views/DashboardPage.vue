<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { AlertTriangle, RefreshCw, Wifi } from '@lucide/vue'
import AiInsightsCard from '@/components/AiInsightsCard.vue'
import FavoriteAppsCard from '@/components/FavoriteAppsCard.vue'
import MetricCard from '@/components/MetricCard.vue'
import StorageOverviewCard from '@/components/StorageOverviewCard.vue'
import SystemHealthCard from '@/components/SystemHealthCard.vue'
import { useDashboard } from '@/composables/use-dashboard'

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, loading, refreshing, error, refreshDashboard } = useDashboard()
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

const filteredApps = computed(() => {
  const apps = snapshot.value?.favoriteApps ?? []
  const query = props.searchQuery.trim().toLocaleLowerCase()
  return query ? apps.filter((app) => app.name.toLocaleLowerCase().includes(query)) : apps
})

onMounted(() => {
  if (!snapshot.value && !loading.value) void refreshDashboard()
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
          <p>Live status from your 6DAiNAS system.</p>
        </div>
        <div class="dashboard-clock">
          <strong>{{ time }}</strong>
          <span>{{ date }}</span>
        </div>
        <div class="live-data-strip" :class="{ warning: snapshot.warnings.length }" role="status">
          <span><Wifi :size="14" /> Updated {{ new Date(snapshot.refreshedAt).toLocaleTimeString() }}</span>
          <span v-if="snapshot.warnings.length" :title="snapshot.warnings.join(' ')" :aria-label="snapshot.warnings.join(' ')"><AlertTriangle :size="14" /> {{ snapshot.warnings.length }} data source{{ snapshot.warnings.length === 1 ? '' : 's' }} unavailable. Affected widgets are marked below.</span>
          <span v-else>All dashboard data sources responded.</span>
          <button type="button" :disabled="refreshing" @click="refreshDashboard(true)">
            <RefreshCw :size="14" :class="{ spinning: refreshing }" /> Refresh
          </button>
        </div>
        <div class="metric-grid">
          <MetricCard v-for="metric in snapshot.metrics" :key="metric.id" :metric="metric" />
        </div>
      </section>

      <section class="dashboard-grid dashboard-grid-top">
        <SystemHealthCard :health="snapshot.health" :refreshing="refreshing" @refresh="refreshDashboard(true)" />
        <StorageOverviewCard :storage="snapshot.storage" />
      </section>

      <section class="dashboard-grid dashboard-grid-bottom">
        <FavoriteAppsCard :apps="filteredApps" :available="snapshot.favoriteAppsAvailable" :filter-active="Boolean(searchQuery.trim())" />
        <AiInsightsCard :insights="snapshot.insights" />
      </section>
    </div>
    <div v-else-if="error" class="dashboard-state dashboard-error" role="alert">
      <AlertTriangle :size="30" />
      <h1>Dashboard unavailable</h1>
      <p>{{ error }}</p>
      <button class="secondary-button" type="button" @click="refreshDashboard()">Try again</button>
    </div>
    <div v-else class="dashboard-loading" role="status">Loading live system data…</div>
  </main>
</template>
