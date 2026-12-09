<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { AlertTriangle, KeyRound, Network, RefreshCw } from '@lucide/vue'
import { useSecurity } from '@/composables/use-security'
import SecurityAttackMap from '@/components/SecurityAttackMap.vue'
import type { SecurityControlState } from '@/types/security'

/*
 * Security, UI 2.0 final design. Everything here is an observation: what
 * Suricata and Fail2Ban recorded on this NAS, and what the OS reports about
 * itself. The page changes nothing, and it says where the evidence stops:
 * locations are approximate, sources are hashed, and a declared port is not
 * a firewall check.
 */

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const {
  snapshot, refreshing, error, attackFilters, setSecurityAttackFilters,
  refreshSecurity, startSecurityPolling, stopSecurityPolling,
} = useSecurity()
const controlFilter = ref<'all' | SecurityControlState>('all')
/** The first tab is the design's page: the map and its sources. What the OS reports about itself is the second. */
const tab = ref<'attacks' | 'checks'>('attacks')

const query = computed(() => props.searchQuery.trim().toLocaleLowerCase())
const filteredControls = computed(() => (snapshot.value?.controls ?? []).filter((control) => {
  const matchesFilter = controlFilter.value === 'all' || control.state === controlFilter.value
  const matchesQuery = !query.value || `${control.label} ${control.description} ${control.evidence}`.toLocaleLowerCase().includes(query.value)
  return matchesFilter && matchesQuery
}))
const filteredServices = computed(() => (snapshot.value?.services ?? []).filter((service) =>
  !query.value || `${service.name} ${service.port} ${service.protocol} ${service.state}`.toLocaleLowerCase().includes(query.value)))
const securitySensorsCollecting = computed(() => snapshot.value?.attackTelemetry.sensors.some((sensor) =>
  ['suricata', 'fail2ban'].includes(sensor.id) && ['healthy', 'degraded', 'stale'].includes(sensor.status)) ?? false)

const controlFilters: Array<{ id: 'all' | SecurityControlState; name: string }> = [
  { id: 'all', name: 'All' },
  { id: 'pass', name: 'Pass' },
  { id: 'warning', name: 'Needs review' },
  { id: 'unavailable', name: 'Not reported' },
]
const controlCounts = computed(() => {
  const controls = snapshot.value?.controls ?? []
  return {
    all: controls.length,
    pass: controls.filter((control) => control.state === 'pass').length,
    warning: controls.filter((control) => control.state === 'warning').length,
    unavailable: controls.filter((control) => control.state === 'unavailable').length,
  }
})
const CONTROL_MARK: Record<SecurityControlState, { mark: string; tone: string; name: string }> = {
  pass: { mark: '✓', tone: 'ok', name: 'Pass' },
  warning: { mark: '▲', tone: 'warn', name: 'Needs review' },
  unavailable: { mark: '?', tone: 'muted', name: 'Not reported' },
}
/** Hits by severity in the chosen window, from the records the sensors returned. */
const hits = computed(() => {
  const observations = snapshot.value?.attackTelemetry.observations ?? []
  const sum = (levels: string[]) => observations.filter((observation) => levels.includes(observation.severity)).reduce((total, observation) => total + observation.count, 0)
  return { high: sum(['critical', 'high']), medium: sum(['medium']) }
})
const WINDOW_NAME: Record<string, string> = { '1h': 'last hour', '6h': 'last 6 hours', '24h': 'last 24 hours', '7d': 'last 7 days' }

const summary = computed(() => {
  const current = snapshot.value
  if (!current) return ''
  const telemetry = current.attackTelemetry
  if (!telemetry.sourceAvailable) return 'The security feed is not reporting'
  if (!securitySensorsCollecting.value) return 'Suricata and Fail2Ban are not collecting'
  return `Suricata and Fail2Ban · ${WINDOW_NAME[telemetry.window] ?? telemetry.window}`
})

function isUp(state: string): boolean {
  return ['up', 'running', 'active'].includes(state.toLocaleLowerCase())
}

function stateName(state: string): string {
  return state ? state.charAt(0).toLocaleUpperCase() + state.slice(1) : 'Unknown'
}

onMounted(startSecurityPolling)
onBeforeUnmount(stopSecurityPolling)
</script>

<template>
  <main class="dashboard-page">
    <div v-if="snapshot" class="security-v2">
      <header class="ui-title">
        <div>
          <h1>Security</h1>
          <p>{{ summary }}</p>
        </div>
        <div class="ui-title-actions">
          <span v-if="hits.high" class="ui-pill bad">! {{ hits.high }} high</span>
          <span v-if="hits.medium" class="ui-pill warn">▲ {{ hits.medium }} medium</span>
          <span class="ui-pill muted" title="This page observes. It does not block, ban or change the firewall.">Read only</span>
          <button class="ui-button" type="button" :disabled="refreshing" @click="refreshSecurity(true)"><RefreshCw :size="14" :class="{ spinning: refreshing }" aria-hidden="true" /> Refresh</button>
        </div>
      </header>

      <p v-if="error" class="ui-banner warn security-refresh-error" role="alert"><AlertTriangle :size="15" aria-hidden="true" /><span><strong>Latest refresh failed:</strong> {{ error }} Showing the last successful snapshot from {{ snapshot.refreshedAt }}.</span></p>
      <p v-for="warning in snapshot.warnings" :key="warning" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ warning }}</p>

      <div class="ui-tabs" role="tablist" aria-label="Security">
        <button id="security-tab-attacks" type="button" role="tab" :aria-selected="tab === 'attacks'" aria-controls="security-panel-attacks" @click="tab = 'attacks'">Attacks</button>
        <button id="security-tab-checks" type="button" role="tab" :aria-selected="tab === 'checks'" aria-controls="security-panel-checks" @click="tab = 'checks'">Checks{{ controlCounts.warning ? ` · ${controlCounts.warning} to review` : '' }}</button>
      </div>

      <section v-show="tab === 'attacks'" id="security-panel-attacks" class="security-panel" role="tabpanel" aria-labelledby="security-tab-attacks">
        <SecurityAttackMap
          :telemetry="snapshot.attackTelemetry"
          :filters="attackFilters"
          :refreshing="refreshing"
          @update:filters="setSecurityAttackFilters"
        />
        <p class="ui-hint security-boundary">What this NAS observed, through Suricata and Fail2Ban. Approximate GeoIP locations and privacy-protected source labels are evidence-limited observations: not attribution, a firewall audit or a penetration test.</p>
      </section>

      <section v-show="tab === 'checks'" id="security-panel-checks" class="security-panel" role="tabpanel" aria-labelledby="security-tab-checks">

      <div class="security-columns">
        <section class="ui-card security-card security-controls-card" aria-labelledby="security-controls-title">
          <div class="ui-card-head"><h2 id="security-controls-title">Checks</h2><span class="ui-pill muted">{{ filteredControls.length }} shown</span></div>
          <div class="ui-chips" role="group" aria-label="Filter checks">
            <button v-for="filter in controlFilters" :key="filter.id" type="button" :aria-pressed="controlFilter === filter.id" @click="controlFilter = filter.id">{{ filter.name }} {{ controlCounts[filter.id] }}</button>
          </div>
          <ul v-if="filteredControls.length" class="security-list">
            <li v-for="control in filteredControls" :key="control.id" :class="control.state">
              <span class="note-mark" :class="CONTROL_MARK[control.state].tone" :title="CONTROL_MARK[control.state].name" aria-hidden="true">{{ CONTROL_MARK[control.state].mark }}</span>
              <div><strong>{{ control.label }}</strong><p>{{ control.description }}</p><small>{{ CONTROL_MARK[control.state].name }} · {{ control.evidence }}</small></div>
            </li>
          </ul>
          <p v-else class="ui-empty">No check matches the current filter.</p>
        </section>
      </div>

      <div class="security-columns">
        <section class="ui-card security-card security-score-card" aria-labelledby="security-score-title">
          <div class="ui-card-head"><h2 id="security-score-title">Posture</h2><span class="ui-pill" :class="snapshot.posture === 'Guarded' ? 'ok' : snapshot.posture === 'Unavailable' ? 'muted' : 'warn'">{{ snapshot.posture }}</span></div>
          <p class="security-figure"><strong>{{ snapshot.score ?? '—' }}</strong>{{ snapshot.score === null ? ' not enough evidence for a score' : ' of 100' }}</p>
          <div v-if="snapshot.score !== null" class="ui-meter" :class="{ warn: snapshot.score < 70 }" role="img" :aria-label="`Score ${snapshot.score} of 100`"><i :style="{ width: `${snapshot.score}%` }" /></div>
          <dl class="security-facts">
            <div><dt>Signed-in user</dt><dd>{{ snapshot.availability.identity ? snapshot.userName : 'Not reported' }}</dd></div>
            <div><dt>Role</dt><dd>{{ snapshot.availability.identity ? snapshot.userRole : 'Not reported' }}</dd></div>
            <div><dt>OS version</dt><dd>{{ snapshot.availability.version ? snapshot.version : 'Not reported' }}</dd></div>
            <div><dt>Processor</dt><dd>{{ snapshot.availability.hardware ? snapshot.architecture : 'Not reported' }}</dd></div>
          </dl>
          <p class="ui-hint">The score is computed from {{ snapshot.observableControlCount }} checks this NAS can observe; {{ snapshot.unavailableControlCount }} more are not reported and do not count. Signing in with a browser token lowers it until gateway sessions use HttpOnly cookies.</p>
          <div class="security-links">
            <a class="ui-button" href="/ui-v2/#/settings"><KeyRound :size="14" aria-hidden="true" /> Change password</a>
            <a class="ui-button" href="/ui-v2/#/network"><Network :size="14" aria-hidden="true" /> Open Network</a>
          </div>
        </section>

        <section class="ui-card security-card security-services-card" aria-labelledby="security-services-title">
          <div class="ui-card-head"><h2 id="security-services-title">Declared ports</h2><span class="ui-pill muted">Not firewall-verified exposure</span></div>
          <table v-if="filteredServices.length" class="ui-table">
            <thead><tr><th scope="col">Service</th><th scope="col">Port</th><th scope="col">From</th><th scope="col">App state</th><th scope="col">Firewall</th></tr></thead>
            <tbody>
              <tr v-for="service in filteredServices" :key="service.id">
                <th scope="row" data-label="Service"><strong>{{ service.name }}</strong></th>
                <td data-label="Port">{{ service.port }} · {{ service.protocol }}</td>
                <td data-label="From">{{ service.source === 'gateway' ? '6DAiNAS-OS' : 'App' }}</td>
                <td data-label="App state"><span class="ui-pill" :class="isUp(service.state) ? 'ok' : 'muted'">{{ isUp(service.state) ? '✓' : '■' }} {{ stateName(service.state) }}</span></td>
                <td data-label="Firewall"><span class="ui-pill muted">Unverified</span></td>
              </tr>
            </tbody>
          </table>
          <p v-else class="ui-empty">{{ snapshot.availability.gateway && snapshot.availability.applications ? 'No declared port matches the search.' : 'The list of declared ports is incomplete: a source did not answer.' }}</p>
          <p class="ui-hint">What the gateway and the apps declare. Whether the LAN or the internet can reach them has not been verified.</p>
        </section>
      </div>
      </section>
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>Security did not load</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="refreshSecurity()">Try again</button>
    </div>
    <div v-else class="ui-state" role="status">Loading what this NAS observed…</div>
  </main>
</template>
