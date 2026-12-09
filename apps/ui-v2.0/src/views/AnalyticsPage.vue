<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { Activity, AlertTriangle, Boxes, Cpu, Database, Gauge, MemoryStick, RefreshCw, Router } from '@lucide/vue'
import AnalyticsLineChart from '@/components/AnalyticsLineChart.vue'
import { useAnalytics } from '@/composables/use-analytics'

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

onMounted(startAnalyticsPolling)
onBeforeUnmount(stopAnalyticsPolling)
</script>

<template>
  <main class="dashboard-page analytics-page">
    <div v-if="sample" class="analytics-content">
      <header class="analytics-heading">
        <div><p>LIVE SESSION ANALYTICS</p><h1>Analytics</h1><span>Rolling performance data collected while this UI session is open.</span></div>
        <div class="analytics-heading-controls" role="group" aria-label="Live analytics session controls">
          <span title="Analytics are retained only while this browser tab remains open"><strong>Live session</strong>{{ sessionRange }}</span>
          <span><strong>10 second samples</strong>{{ collectionAge }}</span>
          <button type="button" :disabled="refreshing" @click="refreshAnalytics(true)"><RefreshCw :size="15" :class="{ spinning: refreshing }" /> Refresh</button>
        </div>
      </header>
      <div v-if="sample.warnings.length" class="apps-notice warning"><AlertTriangle :size="15" /> {{ sample.warnings.join(' ') }}</div>

      <section class="analytics-summary-grid">
        <article class="dashboard-card tone-blue" :class="{ unavailable: !sample.availability.system }"><span><Cpu :size="21" /></span><div><small>CPU</small><strong>{{ sample.availability.system ? `${sample.point.cpuPercent.toFixed(1)}%` : '—' }}</strong><p>{{ sample.availability.system ? 'Current utilization' : 'Telemetry unavailable' }}</p></div><AnalyticsLineChart :values="cpuHistory" /></article>
        <article class="dashboard-card tone-green" :class="{ unavailable: !sample.availability.system }"><span><MemoryStick :size="21" /></span><div><small>Memory</small><strong>{{ sample.availability.system ? `${sample.point.memoryPercent.toFixed(1)}%` : '—' }}</strong><p>{{ sample.availability.system ? 'Current utilization' : 'Telemetry unavailable' }}</p></div><AnalyticsLineChart :values="memoryHistory" color="var(--ok)" /></article>
        <article class="dashboard-card tone-amber" :class="{ unavailable: !sample.availability.storage }"><span><Database :size="21" /></span><div><small>Storage</small><strong>{{ sample.availability.storage ? `${sample.point.storagePercent.toFixed(1)}%` : '—' }}</strong><p>{{ sample.availability.storage ? `${formatBytes(sample.storageUsedBytes)} / ${formatBytes(sample.storageTotalBytes)}` : 'Capacity unavailable' }}</p></div><AnalyticsLineChart :values="storageHistory.map(point => point.storagePercent)" color="var(--warn)" /></article>
        <article class="dashboard-card tone-violet" :class="{ unavailable: !sample.availability.system }"><span><Router :size="21" /></span><div><small>Network</small><strong>{{ sample.availability.system ? `↓ ${formatBytes(sample.point.networkReceivedPerSecond)}/s` : '—' }}</strong><p>{{ sample.availability.system ? `↑ ${formatBytes(sample.point.networkSentPerSecond)}/s` : 'Counters unavailable' }}</p></div><AnalyticsLineChart :values="networkHistory" color="var(--ai)" :maximum="networkMax" /></article>
        <article class="dashboard-card tone-cyan" :class="{ unavailable: !sample.availability.applications }"><span><Boxes :size="21" /></span><div><small>Applications</small><strong>{{ sample.availability.applications ? sample.runningApps : '—' }}</strong><p>{{ sample.availability.applications ? `${sample.installedApps} installed` : 'Inventory unavailable' }}</p></div></article>
      </section>

      <section class="dashboard-card performance-panel">
        <div class="card-heading-row"><div><h2>System Performance</h2><p class="performance-session-note"><Activity :size="14" /> Session samples every 10 seconds; no persistent time-series store, comparisons or forecasts.</p></div><span>{{ systemHistory.length }} / 120 VALID SAMPLES</span></div>
        <div class="performance-legend"><span class="cpu">CPU</span><span class="memory">Memory</span></div>
        <div class="performance-chart-layout">
          <div class="performance-y-axis" aria-hidden="true"><span>100%</span><span>75%</span><span>50%</span><span>25%</span><span>0%</span></div>
          <div class="performance-chart-column">
            <div class="performance-chart-wrap">
              <AnalyticsLineChart :values="cpuHistory" />
              <AnalyticsLineChart :values="memoryHistory" color="var(--ok)" />
              <div v-if="!sample.availability.system" class="performance-unavailable" role="status">System telemetry unavailable. No chart points were recorded.</div>
            </div>
            <div class="performance-axis"><span>{{ systemHistory.length ? sessionRange : 'Session start' }}</span><span>Now</span></div>
          </div>
        </div>
      </section>

      <section class="analytics-detail-grid">
        <article class="dashboard-card analytics-detail-card">
          <div class="card-heading-row"><h2>Storage Capacity</h2><span>CURRENT</span></div>
          <div class="capacity-visual" :class="{ unavailable: !sample.availability.storage }" :style="{ '--capacity': `${sample.availability.storage ? sample.point.storagePercent : 0}%` }"><strong>{{ sample.availability.storage ? `${sample.point.storagePercent.toFixed(0)}%` : '—' }}</strong><span>{{ sample.availability.storage ? 'used' : 'unavailable' }}</span></div>
          <p>{{ sample.availability.storage ? `${formatBytes(sample.storageTotalBytes - sample.storageUsedBytes)} currently available.` : 'Storage capacity could not be loaded.' }}</p>
          <div class="analytics-unavailable"><Gauge :size="16" /><span>Growth forecasting needs persisted daily capacity samples.</span></div>
        </article>
        <article class="dashboard-card analytics-detail-card top-resource-panel">
          <div class="card-heading-row"><h2>Top Resource Apps</h2><span>LIVE</span></div>
          <ul v-if="sample.availability.applications && sample.topApps.length"><li v-for="app in sample.topApps.slice(0, 5)" :key="app.id"><strong>{{ app.name }}</strong><span>CPU {{ app.cpuPercent.toFixed(1) }}%</span><span>RAM {{ formatBytes(app.memoryBytes) }}</span><i :style="{ width: `${Math.min(100, Math.max(app.cpuPercent, app.memoryPercent))}%` }" /></li></ul>
          <p v-else class="analytics-empty">{{ sample.availability.applications ? 'No application resource samples are currently reported.' : 'Application metrics are unavailable. No resource ranking can be shown.' }}</p>
          <a href="/ui-v2/#/apps">Open application management</a>
        </article>
        <article class="dashboard-card analytics-detail-card">
          <div class="card-heading-row"><h2>Session Insights</h2><span>LOCAL</span></div>
          <ul class="session-insights">
            <li><Cpu :size="16" /><span><strong>CPU now</strong>{{ sample.availability.system ? `${sample.point.cpuPercent.toFixed(1)}% utilization` : 'Telemetry unavailable' }}</span></li>
            <li><MemoryStick :size="16" /><span><strong>Memory now</strong>{{ sample.availability.system ? `${sample.point.memoryPercent.toFixed(1)}% utilization` : 'Telemetry unavailable' }}</span></li>
            <li><Router :size="16" /><span><strong>Traffic now</strong>{{ sample.availability.system ? `${formatBytes(sample.point.networkSentPerSecond + sample.point.networkReceivedPerSecond)}/s combined` : 'Counters unavailable' }}</span></li>
          </ul>
          <div class="analytics-unavailable"><AlertTriangle :size="16" /><span>Anomaly detection needs a durable baseline and is not enabled.</span></div>
        </article>
      </section>
    </div>
    <div v-else-if="error" class="dashboard-state dashboard-error" role="alert"><AlertTriangle :size="30" /><h1>Analytics unavailable</h1><p>{{ error }}</p><button class="secondary-button" type="button" @click="refreshAnalytics()">Try again</button></div>
    <div v-else class="dashboard-loading" role="status">Starting live analytics collection…</div>
  </main>
</template>
