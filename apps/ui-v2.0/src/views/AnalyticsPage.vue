<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { AlertTriangle, RefreshCw } from '@lucide/vue'
import AnalyticsLineChart from '@/components/AnalyticsLineChart.vue'
import MetricCard from '@/components/MetricCard.vue'
import { useAnalytics } from '@/composables/use-analytics'
import type { Metric } from '@/types/dashboard'

/*
 * Analytics, UI 2.0 final design. The NAS keeps no history yet, so every
 * figure here is either "now" or "since this page was opened", and the page
 * says so. Nothing is compared with last week and nothing is forecast.
 */

const { sample, history, loading, refreshing, error, refreshAnalytics, startAnalyticsPolling, stopAnalyticsPolling } = useAnalytics()

function formatBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.min(Math.floor(Math.log(value) / Math.log(1024)), units.length - 1)
  return `${(value / 1024 ** index).toFixed(index ? 1 : 0)} ${units[index]}`
}

const systemHistory = computed(() => history.value.filter((point) => point.availability.system))
const storageHistory = computed(() => history.value.filter((point) => point.availability.storage))
const cpuHistory = computed(() => systemHistory.value.map((point) => point.cpuPercent))
const memoryHistory = computed(() => systemHistory.value.map((point) => point.memoryPercent))
const networkHistory = computed(() => systemHistory.value.map((point) => point.networkSentPerSecond + point.networkReceivedPerSecond))
const networkMax = computed(() => Math.max(...networkHistory.value, 1))
const collectionAge = computed(() => {
  if (!systemHistory.value.length) return 'Awaiting valid telemetry'
  const seconds = Math.max(0, Math.round((Date.now() - Date.parse(systemHistory.value[0]!.timestamp)) / 1000))
  return seconds < 60 ? `${seconds}s collected` : `${Math.floor(seconds / 60)}m collected`
})
const sessionRange = computed(() => {
  if (!systemHistory.value.length) return 'No valid system samples'
  const format = (value: string) => new Intl.DateTimeFormat('en-US', {
    hour: '2-digit', minute: '2-digit', second: '2-digit',
  }).format(new Date(value))
  const first = format(systemHistory.value[0]!.timestamp)
  const last = format(systemHistory.value[systemHistory.value.length - 1]!.timestamp)
  return first === last ? `Started ${first}` : `${first} – ${last}`
})

const storageHistoryValues = computed(() => storageHistory.value.map((point) => point.storagePercent))

const metrics = computed<Metric[]>(() => {
  const current = sample.value
  if (!current) return []
  const system = current.availability.system
  const storage = current.availability.storage
  return [
    { id: 'analytics-cpu', label: 'CPU', icon: 'cpu', tone: 'blue', available: system, value: system ? `${current.point.cpuPercent.toFixed(1)}%` : '—', detail: system ? 'now' : 'Not reported', chart: cpuHistory.value },
    { id: 'analytics-memory', label: 'Memory', icon: 'memory', tone: 'green', available: system, value: system ? `${current.point.memoryPercent.toFixed(1)}%` : '—', detail: system ? 'now' : 'Not reported', chart: memoryHistory.value },
    { id: 'analytics-storage', label: 'Storage', icon: 'storage', tone: 'amber', available: storage, value: storage ? `${current.point.storagePercent.toFixed(1)}%` : '—', detail: storage ? `${formatBytes(current.storageUsedBytes)} of ${formatBytes(current.storageTotalBytes)}` : 'Not reported', chart: storageHistoryValues.value },
    { id: 'analytics-network', label: 'Network', icon: 'network', tone: 'violet', available: system, value: system ? `↓ ${formatBytes(current.point.networkReceivedPerSecond)}/s` : '—', detail: system ? `↑ ${formatBytes(current.point.networkSentPerSecond)}/s` : 'Not reported', chart: networkHistory.value },
  ]
})

onMounted(startAnalyticsPolling)
onBeforeUnmount(stopAnalyticsPolling)
</script>

<template>
  <main class="dashboard-page">
    <div v-if="sample" class="analytics-v2">
      <header class="ui-title">
        <div>
          <h1>Analytics</h1>
          <p>System performance and resource use, since this page was opened</p>
        </div>
        <div class="ui-title-actions">
          <span class="ui-pill muted" title="The figures are kept only while this page stays open">Live session · {{ sessionRange }}</span>
          <button class="ui-button" type="button" :disabled="refreshing || loading" @click="refreshAnalytics(true)"><RefreshCw :size="14" :class="{ spinning: refreshing }" aria-hidden="true" /> Refresh</button>
        </div>
      </header>

      <p v-for="warning in sample.warnings" :key="warning" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ warning }}</p>

      <section class="dash-kpis" aria-label="Now">
        <MetricCard v-for="metric in metrics" :key="metric.id" :metric="metric" />
      </section>

      <section class="ui-card analytics-chart-card" aria-labelledby="analytics-performance-title">
        <div class="ui-card-head">
          <h2 id="analytics-performance-title">System performance over time</h2>
          <span class="analytics-legend"><span class="cpu">CPU</span><span class="memory">Memory</span></span>
        </div>
        <div class="analytics-chart">
          <div class="analytics-y" aria-hidden="true"><span>100%</span><span>75%</span><span>50%</span><span>25%</span><span>0%</span></div>
          <div class="analytics-plot">
            <AnalyticsLineChart :values="cpuHistory" />
            <AnalyticsLineChart :values="memoryHistory" color="var(--ok)" />
            <p v-if="!sample.availability.system" class="analytics-plot-empty" role="status">System figures were not reported, so nothing was recorded.</p>
          </div>
        </div>
        <div class="analytics-x"><span>{{ systemHistory.length ? sessionRange : 'Session start' }}</span><span>Now</span></div>
        <p class="ui-hint">A sample every 10 seconds, {{ systemHistory.length }} of the last 120 kept ({{ collectionAge }}). The NAS does not store history yet, so this starts again when the page is reloaded.</p>
      </section>

      <div class="analytics-columns">
        <section class="ui-card analytics-card" aria-labelledby="analytics-apps-title">
          <div class="ui-card-head"><h2 id="analytics-apps-title">Memory by app</h2><span v-if="sample.availability.applications" class="ui-pill muted">{{ sample.runningApps }} of {{ sample.installedApps }} running</span></div>
          <ul v-if="sample.availability.applications && sample.topApps.length" class="analytics-apps">
            <li v-for="app in sample.topApps.slice(0, 5)" :key="app.id">
              <div><strong>{{ app.name }}</strong><span>{{ formatBytes(app.memoryBytes) }} · CPU {{ app.cpuPercent.toFixed(1) }}%</span></div>
              <div class="ui-meter" role="img" :aria-label="`${app.memoryPercent.toFixed(0)}% of memory`"><i :style="{ width: `${Math.min(100, Math.max(1, app.memoryPercent))}%` }" /></div>
            </li>
          </ul>
          <p v-else class="ui-empty">{{ sample.availability.applications ? 'No app is reporting its use right now.' : 'App figures were not reported.' }}</p>
          <div class="analytics-card-foot"><a class="ui-button" href="/ui-v2/#/apps">Open Apps</a></div>
        </section>

        <section class="ui-card analytics-card" aria-labelledby="analytics-storage-title">
          <div class="ui-card-head"><h2 id="analytics-storage-title">Storage</h2></div>
          <template v-if="sample.availability.storage">
            <p class="analytics-figure"><strong>{{ formatBytes(sample.storageUsedBytes) }}</strong> of {{ formatBytes(sample.storageTotalBytes) }} · {{ sample.point.storagePercent.toFixed(0) }}%</p>
            <div class="ui-meter" :class="{ warn: sample.point.storagePercent >= 80 }" role="img" :aria-label="`${sample.point.storagePercent.toFixed(0)}% used`"><i :style="{ width: `${Math.min(100, sample.point.storagePercent)}%` }" /></div>
            <p class="ui-hint">{{ formatBytes(sample.storageTotalBytes - sample.storageUsedBytes) }} free. Growth over days cannot be shown until the NAS stores daily figures.</p>
          </template>
          <p v-else class="ui-empty">Storage figures were not reported.</p>
          <div class="analytics-card-foot"><a class="ui-button" href="/ui-v2/#/storage">Open Storage</a></div>
        </section>
      </div>
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>Analytics did not load</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="refreshAnalytics()">Try again</button>
    </div>
    <div v-else class="ui-state" role="status">Starting to collect figures…</div>
  </main>
</template>
