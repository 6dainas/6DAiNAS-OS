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

      <div class="network-cards">
        <section class="ui-card network-card adapters-card" aria-labelledby="network-adapters-title">
          <div class="ui-card-head"><h2 id="network-adapters-title">Interfaces</h2></div>
          <ul v-if="snapshot.availability.counters && filteredAdapters.length" class="network-rows">
            <li v-for="adapter in filteredAdapters" :key="adapter.id">
              <div class="network-two">
                <strong>{{ adapter.name }}</strong>
                <small>{{ formatBytes(adapter.bytesReceived + adapter.bytesSent) }} transferred<template v-if="adapter.errors || adapter.drops"> · <span class="network-warn">▲ {{ adapter.errors }} {{ adapter.errors === 1 ? 'error' : 'errors' }}, {{ adapter.drops }} dropped</span></template></small>
              </div>
              <span class="network-rate">↓ {{ formatBytes(adapter.receivedPerSecond) }}/s<small>↑ {{ formatBytes(adapter.sentPerSecond) }}/s</small></span>
              <span class="ui-pill" :class="isUp(adapter.state) ? 'ok' : 'muted'">{{ isUp(adapter.state) ? '✓' : '■' }} {{ stateName(adapter.state) }}</span>
            </li>
          </ul>
          <p v-else class="ui-empty">{{ !snapshot.availability.counters ? 'Adapter figures were not reported, so no state is shown.' : 'No adapter matches the search.' }}</p>
        </section>

        <section class="ui-card network-card" aria-labelledby="network-traffic-title">
          <div class="ui-card-head">
            <h2 id="network-traffic-title">Traffic now</h2>
            <span class="network-legend"><span class="received">Received</span><span class="sent">Sent</span></span>
          </div>
          <p class="network-figure"><strong>{{ snapshot.availability.counters ? `↓ ${formatBytes(snapshot.totalReceivedPerSecond)}/s` : '—' }}</strong>{{ snapshot.availability.counters ? ` ↑ ${formatBytes(snapshot.totalSentPerSecond)}/s` : ' not reported' }}</p>
          <div class="network-plot">
            <template v-if="snapshot.availability.counters">
              <AnalyticsLineChart :values="receivedHistory" color="var(--ok)" :maximum="trafficMax" />
              <AnalyticsLineChart :values="sentHistory" color="var(--ai)" :maximum="trafficMax" />
            </template>
            <p v-else>Traffic figures were not reported.</p>
          </div>
          <p class="ui-hint">A sample every 10 seconds, {{ history.length }} of the last 120 kept while this page stays open.</p>
        </section>

        <section class="ui-card network-card published-services-card" aria-labelledby="network-ports-title">
          <div class="ui-card-head"><h2 id="network-ports-title">Open ports</h2></div>
          <ul v-if="filteredServices.length" class="network-rows">
            <li v-for="service in filteredServices" :key="service.id">
              <div class="network-two">
                <strong>{{ service.port }} <small>{{ service.protocol }}</small></strong>
                <small>
                  <a v-if="service.launchUrl" :href="service.launchUrl" target="_blank" rel="noopener noreferrer" :aria-label="`Open ${service.name}`">{{ service.name }} <ExternalLink :size="11" aria-hidden="true" /></a>
                  <template v-else>{{ service.name }}</template>
                </small>
              </div>
              <span class="ui-pill" :class="service.source === 'gateway' ? 'ok' : isUp(service.state) ? 'warn' : 'muted'">{{ service.source === 'gateway' ? '✓ gateway' : isUp(service.state) ? '▲ app, running' : `■ app, ${service.state || 'unknown'}` }}</span>
            </li>
          </ul>
          <p v-else class="ui-empty">{{ snapshot.availability.gateway && snapshot.availability.applications ? 'No port matches the search.' : 'The list of ports is incomplete: a source did not answer.' }}</p>
          <p class="ui-hint">The web ports the gateway and the installed apps declare. Whether your router or a firewall lets them through is not checked here.</p>
        </section>
      </div>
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
