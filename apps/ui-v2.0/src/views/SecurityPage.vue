<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  AlertTriangle,
  Ban,
  CheckCircle2,
  CircleHelp,
  Eye,
  KeyRound,
  LockKeyhole,
  Network,
  RefreshCw,
  Server,
  Shield,
  ShieldAlert,
  UserRoundCheck,
} from '@lucide/vue'
import { useSecurity } from '@/composables/use-security'
import SecurityAttackMap from '@/components/SecurityAttackMap.vue'
import type { SecurityControlState } from '@/types/security'

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const {
  snapshot, refreshing, error, attackFilters, setSecurityAttackFilters,
  refreshSecurity, startSecurityPolling, stopSecurityPolling,
} = useSecurity()
const controlFilter = ref<'all' | SecurityControlState>('all')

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

function countValue(available: boolean, value: number): string | number {
  return available ? value : '—'
}

onMounted(startSecurityPolling)
onBeforeUnmount(stopSecurityPolling)
</script>

<template>
  <main class="dashboard-page security-page">
    <div v-if="snapshot" class="security-content">
      <header class="security-heading">
        <div><p>OBSERVATION MODE</p><h1><Shield :size="24" /> 6D AI Security</h1><span>Evidence-backed posture from the security signals this OS currently exposes.</span></div>
        <button type="button" :disabled="refreshing" @click="refreshSecurity(true)"><RefreshCw :size="15" :class="{ spinning: refreshing }" /> Refresh</button>
      </header>

      <div class="security-boundary"><Eye :size="15" /><span>This read-only page combines authenticated OS observations with the local Suricata/Fail2Ban security producer. Approximate GeoIP locations and privacy-protected source labels are evidence-limited observations—not attribution, a firewall audit or a penetration test.</span></div>
      <div v-if="error" class="apps-notice warning security-refresh-error" role="alert"><AlertTriangle :size="15" /><span><strong>Latest refresh failed:</strong> {{ error }} Showing the last successful snapshot from {{ snapshot.refreshedAt }}.</span></div>
      <div v-if="snapshot.warnings.length" class="apps-notice warning"><AlertTriangle :size="15" /> {{ snapshot.warnings.join(' ') }}</div>

      <section class="security-summary-grid" aria-label="Security posture summary">
        <article class="dashboard-card" :class="{ unavailable: snapshot.score === null }"><span class="tone-green"><Shield :size="21" /></span><div><small>Observable Score</small><strong>{{ snapshot.score === null ? '—' : `${snapshot.score}/100` }}</strong><p>{{ snapshot.score === null ? 'Required evidence unavailable' : `${snapshot.posture} · local evidence only` }}</p></div></article>
        <article class="dashboard-card"><span class="tone-blue"><CheckCircle2 :size="21" /></span><div><small>Observed Controls</small><strong>{{ snapshot.observableControlCount }}</strong><p>Pass or needs review</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.attackTelemetry.sourceAvailable || !securitySensorsCollecting }"><span class="tone-red"><ShieldAlert :size="21" /></span><div><small>Security Events</small><strong>{{ snapshot.attackTelemetry.summary?.totalEvents ?? '—' }}</strong><p>{{ !snapshot.attackTelemetry.sourceAvailable ? 'Dedicated security feed unavailable' : securitySensorsCollecting ? `${snapshot.attackTelemetry.window} stored producer observations` : 'No active IDS or ban feed' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.gateway || !snapshot.availability.applications }"><span class="tone-amber"><Network :size="21" /></span><div><small>Declared Services</small><strong>{{ countValue(snapshot.availability.gateway && snapshot.availability.applications, snapshot.services.length) }}</strong><p>{{ snapshot.availability.gateway && snapshot.availability.applications ? 'Not firewall-verified exposure' : 'Service metadata incomplete' }}</p></div></article>
        <article class="dashboard-card"><span class="tone-violet"><CircleHelp :size="21" /></span><div><small>Visibility Gaps</small><strong>{{ snapshot.unavailableControlCount }}</strong><p>Missing backend telemetry</p></div></article>
      </section>

      <SecurityAttackMap
        :telemetry="snapshot.attackTelemetry"
        :filters="attackFilters"
        :refreshing="refreshing"
        @update:filters="setSecurityAttackFilters"
        @refresh="refreshSecurity(true)"
      />

      <section class="security-top-grid">
        <article class="dashboard-card security-score-card">
          <div class="card-heading-row"><div><h2>Security Posture</h2><p>Deterministic score from observable controls.</p></div><span>LOCAL</span></div>
          <div class="security-score-ring" :class="{ unavailable: snapshot.score === null }" :style="{ '--score': `${snapshot.score ?? 0}%` }"><strong>{{ snapshot.score ?? '—' }}</strong><span>{{ snapshot.posture }}</span></div>
          <dl>
            <div><dt>Signed-in user</dt><dd>{{ snapshot.availability.identity ? snapshot.userName : 'Unavailable' }}</dd></div>
            <div><dt>Reported role</dt><dd>{{ snapshot.availability.identity ? snapshot.userRole : 'Unavailable' }}</dd></div>
            <div><dt>OS version</dt><dd>{{ snapshot.availability.version ? snapshot.version : 'Unavailable' }}</dd></div>
            <div><dt>Architecture</dt><dd>{{ snapshot.availability.hardware ? snapshot.architecture : 'Unavailable' }}</dd></div>
          </dl>
          <p>Browser-token compatibility mode applies an explicit score penalty until HttpOnly gateway sessions are available.</p>
        </article>

        <article class="dashboard-card security-controls-card">
          <div class="card-heading-row"><div><h2>Observed Controls</h2><p>Current evidence and capability gaps.</p></div><span>{{ filteredControls.length }} SHOWN</span></div>
          <div class="security-control-filters" role="group" aria-label="Filter security controls">
            <button v-for="filter in ['all', 'pass', 'warning', 'unavailable'] as const" :key="filter" type="button" :class="{ active: controlFilter === filter }" @click="controlFilter = filter">{{ filter }}</button>
          </div>
          <ul>
            <li v-for="control in filteredControls" :key="control.id" :class="control.state">
              <span><CheckCircle2 v-if="control.state === 'pass'" :size="16" /><AlertTriangle v-else-if="control.state === 'warning'" :size="16" /><CircleHelp v-else :size="16" /></span>
              <div><strong>{{ control.label }}</strong><p>{{ control.description }}</p><small>{{ control.evidence }}</small></div>
            </li>
          </ul>
          <p v-if="!filteredControls.length" class="security-empty">No control matches the current filter.</p>
        </article>

        <article class="dashboard-card security-events-card">
          <div class="card-heading-row"><div><h2>Latest Security Events</h2><p>Privacy-protected, aggregated observations from the selected IDS feed.</p></div><span>{{ snapshot.attackTelemetry.sourceAvailable ? `${snapshot.events.length} SHOWN` : 'UNAVAILABLE' }}</span></div>
          <ul v-if="snapshot.attackTelemetry.sourceAvailable && snapshot.events.length">
            <li v-for="event in snapshot.events" :key="event.id" :class="event.severity">
              <ShieldAlert v-if="event.severity === 'critical'" :size="15" /><AlertTriangle v-else :size="15" />
              <div><strong>{{ event.title }}</strong><p>{{ event.message }}</p><small>{{ event.source }} · {{ event.timestamp }}</small></div>
            </li>
          </ul>
          <div v-else-if="snapshot.attackTelemetry.sourceAvailable && securitySensorsCollecting" class="security-empty"><Shield :size="25" /><strong>No matching observations</strong><span>The security producer store is reachable and contains no observations for the selected filters.</span></div>
          <div v-else-if="snapshot.attackTelemetry.sourceAvailable" class="security-empty unavailable"><Shield :size="25" /><strong>Security sensors are not collecting</strong><span>The producer store is reachable, but no active IDS or ban feed can support a no-events claim.</span></div>
          <div v-else class="security-empty unavailable"><Shield :size="25" /><strong>Security events unavailable</strong><span>{{ snapshot.attackTelemetry.unavailableReason }} Generic notification events are never substituted for IDS evidence.</span></div>
        </article>
      </section>

      <section class="security-lower-grid">
        <article class="dashboard-card security-services-card">
          <div class="card-heading-row"><div><h2>Declared Service Surface</h2><p>Gateway and app metadata; LAN/WAN exposure has not been verified.</p></div><span>{{ snapshot.availability.gateway && snapshot.availability.applications ? 'OBSERVED' : 'INCOMPLETE' }}</span></div>
          <div class="security-table-scroll">
            <table>
              <thead><tr><th>Service</th><th>Port / Protocol</th><th>Source</th><th>Application state</th><th>Firewall state</th></tr></thead>
              <tbody><tr v-for="service in filteredServices" :key="service.id"><td><Server :size="14" /><strong>{{ service.name }}</strong></td><td>{{ service.port }} / {{ service.protocol }}</td><td>{{ service.source }}</td><td><span class="security-service-state" :class="service.state"><i />{{ service.state }}</span></td><td><span class="unverified">Unverified</span></td></tr></tbody>
            </table>
            <p v-if="!snapshot.availability.gateway || !snapshot.availability.applications" class="security-empty unavailable">Declared service metadata is incomplete. Retry before interpreting the service surface.</p>
            <p v-else-if="!filteredServices.length" class="security-empty">No declared service matches the current search.</p>
          </div>
        </article>

        <aside class="security-action-grid">
          <article class="dashboard-card"><div class="card-heading-row"><h2>Actionable Configuration</h2><span>SUPPORTED</span></div><a href="/ui-v2/#/settings"><KeyRound :size="15" /><span><strong>Change administrator password</strong>Uses the authenticated password-reset contract.</span></a><a href="/ui-v2/#/network"><Network :size="15" /><span><strong>Review declared network services</strong>Inspect gateway and application port declarations.</span></a></article>
          <article class="dashboard-card"><div class="card-heading-row"><h2>Security Operations</h2><span>GATED</span></div><p>These mockup operations remain unavailable without narrowly authorized, auditable backend APIs.</p><div><button type="button" disabled><Ban :size="14" /> Manage banned IPs</button><button type="button" disabled><LockKeyhole :size="14" /> Harden SSH</button><button type="button" disabled><ShieldAlert :size="14" /> Create firewall rule</button><button type="button" disabled><UserRoundCheck :size="14" /> Revoke sessions</button></div></article>
        </aside>
      </section>
    </div>
    <div v-else-if="error" class="dashboard-state dashboard-error" role="alert"><AlertTriangle :size="30" /><h1>Security posture unavailable</h1><p>{{ error }}</p><button class="secondary-button" type="button" @click="refreshSecurity()">Try again</button></div>
    <div v-else class="dashboard-loading" role="status">Loading observable security posture…</div>
  </main>
</template>
