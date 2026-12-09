<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import {
  Activity,
  AlertTriangle,
  Cable,
  CircleCheck,
  ExternalLink,
  Gauge,
  LockKeyhole,
  Network,
  Plug,
  RefreshCw,
  Router,
  Server,
  ShieldCheck,
} from '@lucide/vue'
import AnalyticsLineChart from '@/components/AnalyticsLineChart.vue'
import { useNetwork } from '@/composables/use-network'

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, history, refreshing, error, refreshNetwork, startNetworkPolling, stopNetworkPolling } = useNetwork()

function formatBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.min(Math.floor(Math.log(value) / Math.log(1024)), units.length - 1)
  return `${(value / 1024 ** index).toFixed(index ? 1 : 0)} ${units[index]}`
}

const query = computed(() => props.searchQuery.trim().toLocaleLowerCase())
const filteredAdapters = computed(() => (snapshot.value?.adapters ?? []).filter((adapter) =>
  !query.value || adapter.name.toLocaleLowerCase().includes(query.value) || adapter.state.toLocaleLowerCase().includes(query.value)))
const filteredServices = computed(() => (snapshot.value?.publishedServices ?? []).filter((service) =>
  !query.value || service.name.toLocaleLowerCase().includes(query.value)
  || String(service.port).includes(query.value) || service.protocol.toLocaleLowerCase().includes(query.value)))
const sentHistory = computed(() => history.value.map((point) => point.sentPerSecond))
const receivedHistory = computed(() => history.value.map((point) => point.receivedPerSecond))
const trafficMax = computed(() => Math.max(...sentHistory.value, ...receivedHistory.value, 1))
const networkHealthy = computed(() => {
  const current = snapshot.value
  return Boolean(current?.availability.counters && current.activeAdapterCount > 0 && current.totalErrors === 0)
})

function countValue(available: boolean, value: number): string | number {
  return available ? value : '—'
}

onMounted(startNetworkPolling)
onBeforeUnmount(stopNetworkPolling)
</script>

<template>
  <main class="dashboard-page network-page">
    <div v-if="snapshot" class="network-content">
      <header class="network-heading">
        <div><p>LIVE NETWORK CONSOLE</p><h1><Network :size="24" /> 6D AI Network</h1><span>Inspect physical adapters, traffic counters and application-published services.</span></div>
        <button type="button" :disabled="refreshing" @click="refreshNetwork(true)"><RefreshCw :size="15" :class="{ spinning: refreshing }" /> Refresh</button>
      </header>

      <div class="network-boundary"><LockKeyhole :size="15" /><span>This release provides authenticated, read-only network visibility. Interface, firewall, DNS, VPN and tunnel writes are disabled until dedicated backend contracts enforce validation, authorization and rollback.</span></div>
      <div v-if="snapshot.warnings.length" class="apps-notice warning"><AlertTriangle :size="15" /> {{ snapshot.warnings.join(' ') }}</div>

      <section class="network-summary-grid" aria-label="Network summary">
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.counters }"><span class="tone-blue"><Cable :size="21" /></span><div><small>Adapters</small><strong>{{ countValue(snapshot.availability.counters, snapshot.adapters.length) }}</strong><p>{{ snapshot.availability.counters ? `${snapshot.activeAdapterCount} active` : 'Counters unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.gateway || !snapshot.availability.applications }"><span class="tone-green"><Plug :size="21" /></span><div><small>Published Services</small><strong>{{ countValue(snapshot.availability.gateway && snapshot.availability.applications, snapshot.publishedServices.length) }}</strong><p>{{ snapshot.availability.gateway && snapshot.availability.applications ? 'Gateway and app metadata' : 'Service metadata incomplete' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.counters }"><span class="tone-violet"><Activity :size="21" /></span><div><small>Live Throughput</small><strong>{{ snapshot.availability.counters ? `↓ ${formatBytes(snapshot.totalReceivedPerSecond)}/s` : '—' }}</strong><p>{{ snapshot.availability.counters ? `↑ ${formatBytes(snapshot.totalSentPerSecond)}/s` : 'Counters unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.gateway }"><span class="tone-amber"><Router :size="21" /></span><div><small>Gateway Port</small><strong>{{ snapshot.availability.gateway ? snapshot.gatewayPort || 'Not reported' : '—' }}</strong><p>{{ snapshot.availability.gateway ? 'Local OS ingress' : 'Gateway metadata unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.counters }"><span class="tone-cyan"><ShieldCheck :size="21" /></span><div><small>Counter Health</small><strong>{{ snapshot.availability.counters ? networkHealthy ? 'Good' : 'Review' : 'Unavailable' }}</strong><p>{{ snapshot.availability.counters ? `${snapshot.totalErrors} errors · ${snapshot.totalDrops} drops` : 'No health claim' }}</p></div></article>
      </section>

      <section class="network-main-grid">
        <article class="dashboard-card network-table-card adapters-card">
          <div class="card-heading-row"><div><h2>Network Adapters</h2><p>Physical interface counters reported by the OS.</p></div><span>{{ snapshot.availability.counters ? `${filteredAdapters.length} SHOWN` : 'UNAVAILABLE' }}</span></div>
          <div class="network-table-scroll">
            <table>
              <thead><tr><th>Adapter</th><th>Status</th><th>Traffic</th><th>Packets</th><th>Errors / Drops</th><th>Configuration</th></tr></thead>
              <tbody>
                <tr v-for="adapter in filteredAdapters" :key="adapter.id">
                  <td><strong>{{ adapter.name }}</strong><small>{{ formatBytes(adapter.bytesReceived + adapter.bytesSent) }} transferred</small></td>
                  <td><span class="adapter-state" :class="adapter.state"><i />{{ adapter.state }}</span></td>
                  <td><strong>↓ {{ formatBytes(adapter.receivedPerSecond) }}/s</strong><small>↑ {{ formatBytes(adapter.sentPerSecond) }}/s</small></td>
                  <td>{{ adapter.packetsReceived.toLocaleString() }} ↓<small>{{ adapter.packetsSent.toLocaleString() }} ↑</small></td>
                  <td>{{ adapter.errors }}<small>{{ adapter.drops }} dropped</small></td>
                  <td><button type="button" disabled title="No supported interface configuration API">Unavailable</button></td>
                </tr>
              </tbody>
            </table>
            <p v-if="!snapshot.availability.counters" class="network-empty unavailable">Network counters unavailable. No adapter-state claim can be made.</p>
            <p v-else-if="!filteredAdapters.length" class="network-empty">No adapter matches the current search.</p>
          </div>
        </article>

        <article class="dashboard-card network-traffic-card">
          <div class="card-heading-row"><div><h2>Live Traffic</h2><p>10-second browser-session samples.</p></div><span>{{ snapshot.availability.counters ? `${history.length} / 120` : 'UNAVAILABLE' }}</span></div>
          <div class="network-traffic-legend"><span class="received">Received</span><span class="sent">Sent</span></div>
          <div class="network-traffic-chart" :class="{ unavailable: !snapshot.availability.counters }"><template v-if="snapshot.availability.counters"><AnalyticsLineChart :values="receivedHistory" color="var(--ok)" :maximum="trafficMax" /><AnalyticsLineChart :values="sentHistory" color="var(--ai)" :maximum="trafficMax" /></template><span v-else>Traffic counters unavailable</span></div>
          <dl><div><dt>Received now</dt><dd>{{ snapshot.availability.counters ? `${formatBytes(snapshot.totalReceivedPerSecond)}/s` : 'Unavailable' }}</dd></div><div><dt>Sent now</dt><dd>{{ snapshot.availability.counters ? `${formatBytes(snapshot.totalSentPerSecond)}/s` : 'Unavailable' }}</dd></div></dl>
        </article>
      </section>

      <section class="network-lower-grid">
        <article class="dashboard-card published-services-card">
          <div class="card-heading-row"><div><h2>Published Services</h2><p>Declared gateway and application web ports—not verified firewall exposure.</p></div><span>{{ snapshot.availability.gateway && snapshot.availability.applications ? 'OBSERVED' : 'INCOMPLETE' }}</span></div>
          <div class="network-table-scroll">
            <table>
              <thead><tr><th>Service</th><th>Port / Protocol</th><th>Source</th><th>State</th><th>Open</th></tr></thead>
              <tbody>
                <tr v-for="service in filteredServices" :key="service.id">
                  <td><Server :size="14" /><strong>{{ service.name }}</strong></td>
                  <td>{{ service.port }} / {{ service.protocol }}</td><td>{{ service.source }}</td>
                  <td><span class="adapter-state" :class="service.state"><i />{{ service.state }}</span></td>
                  <td><a v-if="service.launchUrl" :href="service.launchUrl" target="_blank" rel="noopener noreferrer" :aria-label="`Open ${service.name}`"><ExternalLink :size="14" /></a></td>
                </tr>
              </tbody>
            </table>
            <p v-if="!snapshot.availability.gateway || !snapshot.availability.applications" class="network-empty unavailable">Published-service metadata is incomplete. Retry before interpreting service counts.</p>
            <p v-else-if="!filteredServices.length" class="network-empty">No published service matches the current search.</p>
          </div>
        </article>

        <aside class="network-capability-grid">
          <article class="dashboard-card"><div class="card-heading-row"><h2>Connection Health</h2><span>{{ snapshot.availability.counters ? 'LIVE' : 'UNAVAILABLE' }}</span></div><ul><li :class="{ unavailable: !snapshot.availability.counters }"><CircleCheck :size="15" /><span><strong>Active interfaces</strong>{{ snapshot.availability.counters ? `${snapshot.activeAdapterCount} reporting up` : 'Unavailable' }}</span></li><li :class="{ warning: snapshot.availability.counters && snapshot.totalErrors > 0, unavailable: !snapshot.availability.counters }"><Gauge :size="15" /><span><strong>Counter errors</strong>{{ snapshot.availability.counters ? `${snapshot.totalErrors} reported` : 'Unavailable' }}</span></li><li :class="{ warning: snapshot.availability.counters && snapshot.totalDrops > 0, unavailable: !snapshot.availability.counters }"><Activity :size="15" /><span><strong>Packet drops</strong>{{ snapshot.availability.counters ? `${snapshot.totalDrops} reported` : 'Unavailable' }}</span></li></ul></article>
          <article class="dashboard-card"><div class="card-heading-row"><h2>Backend Capabilities</h2><span>GATED</span></div><p>These mockup functions need production service contracts:</p><div class="network-gated-actions"><button type="button" disabled>Configure adapter</button><button type="button" disabled>Open firewall port</button><button type="button" disabled>Configure DNS</button><button type="button" disabled>Create cloud tunnel</button><button type="button" disabled>Manage VPN peers</button></div></article>
        </aside>
      </section>
    </div>
    <div v-else-if="error" class="dashboard-state dashboard-error" role="alert"><AlertTriangle :size="30" /><h1>Network console unavailable</h1><p>{{ error }}</p><button class="secondary-button" type="button" @click="refreshNetwork()">Try again</button></div>
    <div v-else class="dashboard-loading" role="status">Loading live network status…</div>
  </main>
</template>
