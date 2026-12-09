<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { AlertTriangle, ExternalLink, RefreshCw } from '@lucide/vue'
import AnalyticsLineChart from '@/components/AnalyticsLineChart.vue'
import { useNetwork } from '@/composables/use-network'

/*
 * Network, UI 2.0 final design. Read only: what the adapters carry, what
 * the session has seen, and which web ports the gateway and the apps
 * declare. Nothing here changes the network, because the NAS has no
 * service for that yet, so the page offers no button that would.
 */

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
const summary = computed(() => {
  const current = snapshot.value
  if (!current) return ''
  if (!current.availability.counters) return 'Adapter figures were not reported'
  const parts = [
    `${current.activeAdapterCount} of ${current.adapters.length} ${current.adapters.length === 1 ? 'adapter' : 'adapters'} up`,
    `↓ ${formatBytes(current.totalReceivedPerSecond)}/s`,
    `↑ ${formatBytes(current.totalSentPerSecond)}/s`,
  ]
  if (current.totalErrors) parts.push(`${current.totalErrors} ${current.totalErrors === 1 ? 'error' : 'errors'}`)
  return parts.join(' · ')
})

function isUp(state: string): boolean {
  return ['up', 'running', 'active'].includes(state.toLocaleLowerCase())
}

function stateName(state: string): string {
  return state ? state.charAt(0).toLocaleUpperCase() + state.slice(1) : 'Unknown'
}

onMounted(startNetworkPolling)
onBeforeUnmount(stopNetworkPolling)
</script>

<template>
  <main class="dashboard-page">
    <div v-if="snapshot" class="network-v2">
      <header class="ui-title">
        <div>
          <h1>Network</h1>
          <p>{{ summary }}</p>
        </div>
        <div class="ui-title-actions">
          <span class="ui-pill muted" title="Adapters, firewall, DNS and VPN cannot be changed from here yet">Read only</span>
          <button class="ui-button" type="button" :disabled="refreshing" @click="refreshNetwork(true)"><RefreshCw :size="14" :class="{ spinning: refreshing }" aria-hidden="true" /> Refresh</button>
        </div>
      </header>

      <p v-for="warning in snapshot.warnings" :key="warning" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ warning }}</p>

      <div class="network-columns">
        <section class="ui-card network-card adapters-card" aria-labelledby="network-adapters-title">
          <div class="ui-card-head"><h2 id="network-adapters-title">Interfaces</h2><span v-if="snapshot.availability.counters" class="ui-pill muted">{{ filteredAdapters.length }} shown</span></div>
          <table v-if="snapshot.availability.counters && filteredAdapters.length" class="ui-table">
            <thead><tr><th scope="col">Adapter</th><th scope="col">State</th><th scope="col">Now</th><th scope="col">Packets</th><th scope="col">Errors / drops</th></tr></thead>
            <tbody>
              <tr v-for="adapter in filteredAdapters" :key="adapter.id">
                <th scope="row" data-label="Adapter"><span class="network-two"><strong>{{ adapter.name }}</strong><small>{{ formatBytes(adapter.bytesReceived + adapter.bytesSent) }} transferred</small></span></th>
                <td data-label="State"><span class="ui-pill" :class="isUp(adapter.state) ? 'ok' : 'muted'">{{ isUp(adapter.state) ? '✓' : '■' }} {{ stateName(adapter.state) }}</span></td>
                <td data-label="Now"><span class="network-two"><strong>↓ {{ formatBytes(adapter.receivedPerSecond) }}/s</strong><small>↑ {{ formatBytes(adapter.sentPerSecond) }}/s</small></span></td>
                <td data-label="Packets"><span class="network-two"><span>{{ adapter.packetsReceived.toLocaleString() }} ↓</span><small>{{ adapter.packetsSent.toLocaleString() }} ↑</small></span></td>
                <td data-label="Errors / drops"><span class="ui-pill" :class="adapter.errors || adapter.drops ? 'warn' : 'muted'">{{ adapter.errors || adapter.drops ? '▲ ' : '' }}{{ adapter.errors }} / {{ adapter.drops }}</span></td>
              </tr>
            </tbody>
          </table>
          <p v-else class="ui-empty">{{ !snapshot.availability.counters ? 'Adapter figures were not reported, so no state is shown.' : 'No adapter matches the search.' }}</p>
        </section>

        <section class="ui-card network-card" aria-labelledby="network-traffic-title">
          <div class="ui-card-head">
            <h2 id="network-traffic-title">Traffic this session</h2>
            <span class="network-legend"><span class="received">Received</span><span class="sent">Sent</span></span>
          </div>
          <div class="network-plot">
            <template v-if="snapshot.availability.counters">
              <AnalyticsLineChart :values="receivedHistory" color="var(--ok)" :maximum="trafficMax" />
              <AnalyticsLineChart :values="sentHistory" color="var(--ai)" :maximum="trafficMax" />
            </template>
            <p v-else>Traffic figures were not reported.</p>
          </div>
          <dl class="network-now">
            <div><dt>Received now</dt><dd>{{ snapshot.availability.counters ? `${formatBytes(snapshot.totalReceivedPerSecond)}/s` : '—' }}</dd></div>
            <div><dt>Sent now</dt><dd>{{ snapshot.availability.counters ? `${formatBytes(snapshot.totalSentPerSecond)}/s` : '—' }}</dd></div>
          </dl>
          <p class="ui-hint">A sample every 10 seconds, {{ history.length }} of the last 120 kept while this page stays open.</p>
        </section>
      </div>

      <section class="ui-card network-card published-services-card" aria-labelledby="network-ports-title">
        <div class="ui-card-head"><h2 id="network-ports-title">Open ports</h2><span v-if="snapshot.availability.gateway" class="ui-pill muted">Gateway on {{ snapshot.gatewayPort || 'a port not reported' }}</span></div>
        <table v-if="filteredServices.length" class="ui-table">
          <thead><tr><th scope="col">Service</th><th scope="col">Port</th><th scope="col">From</th><th scope="col">State</th><th scope="col"><span class="sr-only">Open</span></th></tr></thead>
          <tbody>
            <tr v-for="service in filteredServices" :key="service.id">
              <th scope="row" data-label="Service"><strong>{{ service.name }}</strong></th>
              <td data-label="Port">{{ service.port }} · {{ service.protocol }}</td>
              <td data-label="From">{{ service.source === 'gateway' ? '6DAiNAS-OS' : 'App' }}</td>
              <td data-label="State"><span class="ui-pill" :class="isUp(service.state) ? 'ok' : 'muted'">{{ isUp(service.state) ? '✓' : '■' }} {{ stateName(service.state) }}</span></td>
              <td data-label="Open"><a v-if="service.launchUrl" class="ui-button" :href="service.launchUrl" target="_blank" rel="noopener noreferrer" :aria-label="`Open ${service.name}`"><ExternalLink :size="14" aria-hidden="true" /> Open</a></td>
            </tr>
          </tbody>
        </table>
        <p v-else class="ui-empty">{{ snapshot.availability.gateway && snapshot.availability.applications ? 'No port matches the search.' : 'The list of ports is incomplete: a source did not answer.' }}</p>
        <p class="ui-hint">These are the web ports the gateway and the installed apps declare. Whether your router or a firewall lets them through is not checked here.</p>
      </section>
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>Network did not load</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="refreshNetwork()">Try again</button>
    </div>
    <div v-else class="ui-state" role="status">Loading the network…</div>
  </main>
</template>
