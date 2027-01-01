<script setup lang="ts">
import { t } from '@/i18n'
import { stateName } from '@/utils/state-name'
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
const POSTURE_NAME = { Guarded: t('Guarded'), Review: t('Review'), 'At risk': t('At risk'), Unavailable: t('Unavailable') }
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
  { id: 'all', name: t('All') },
  { id: 'pass', name: t('Pass') },
  { id: 'warning', name: t('Needs review') },
  { id: 'unavailable', name: t('Not reported') },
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
  pass: { mark: '✓', tone: 'ok', name: t('Pass') },
  warning: { mark: '▲', tone: 'warn', name: t('Needs review') },
  unavailable: { mark: '?', tone: 'muted', name: t('Not reported') },
}
/** Hits by severity in the chosen window, from the records the sensors returned. */
const hits = computed(() => {
  const observations = snapshot.value?.attackTelemetry.observations ?? []
  const sum = (levels: string[]) => observations.filter((observation) => levels.includes(observation.severity)).reduce((total, observation) => total + observation.count, 0)
  return { high: sum(['critical', 'high']), medium: sum(['medium']) }
})
const WINDOW_NAME: Record<string, string> = { '1h': t('last hour'), '6h': t('last 6 hours'), '24h': t('last 24 hours'), '7d': t('last 7 days') }

const summary = computed(() => {
  const current = snapshot.value
  if (!current) return ''
  const telemetry = current.attackTelemetry
  if (!telemetry.sourceAvailable) return t('The security feed is not reporting')
  if (!securitySensorsCollecting.value) return t('Suricata and Fail2Ban are not collecting')
  return t('Suricata and Fail2Ban · {window}', { window: WINDOW_NAME[telemetry.window] ?? telemetry.window })
})

function isUp(state: string): boolean {
  return ['up', 'running', 'active'].includes(state.toLocaleLowerCase())
}

onMounted(startSecurityPolling)
onBeforeUnmount(stopSecurityPolling)
</script>

<template>
  <main class="dashboard-page">
    <div v-if="snapshot" class="security-v2">
      <header class="ui-title">
        <div>
          <h1>{{ t('Security') }}</h1>
          <p>{{ summary }}</p>
        </div>
        <div class="ui-title-actions">
          <span v-if="hits.high" class="ui-pill bad">{{ t('! {high} high', { high: hits.high }) }}</span>
          <span v-if="hits.medium" class="ui-pill warn">{{ t('▲ {medium} medium', { medium: hits.medium }) }}</span>
          <span class="ui-pill muted" :title="t('This page observes. It does not block, ban or change the firewall.')">{{ t('Read only') }}</span>
          <button class="ui-button" type="button" :disabled="refreshing" @click="refreshSecurity(true)"><RefreshCw :size="14" :class="{ spinning: refreshing }" aria-hidden="true" /> {{ t('Refresh') }}</button>
        </div>
      </header>

      <p v-if="error" class="ui-banner warn security-refresh-error" role="alert"><AlertTriangle :size="15" aria-hidden="true" /><span><strong>{{ t('Latest refresh failed:') }}</strong> {{ t('{error} Showing the last successful snapshot from {refreshedAt}.', { error, refreshedAt: snapshot.refreshedAt }) }}</span></p>
      <p v-for="warning in snapshot.warnings" :key="warning" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ warning }}</p>

      <div class="ui-tabs" role="tablist" :aria-label="t('Security')">
        <button id="security-tab-attacks" type="button" role="tab" :aria-selected="tab === 'attacks'" aria-controls="security-panel-attacks" @click="tab = 'attacks'">{{ t('Attacks') }}</button>
        <button id="security-tab-checks" type="button" role="tab" :aria-selected="tab === 'checks'" aria-controls="security-panel-checks" @click="tab = 'checks'">{{ t('Checks') }}{{ controlCounts.warning ? ` · ${t('{count} to review', { count: controlCounts.warning })}` : '' }}</button>
      </div>

      <section v-show="tab === 'attacks'" id="security-panel-attacks" class="security-panel" role="tabpanel" aria-labelledby="security-tab-attacks">
        <SecurityAttackMap
          :telemetry="snapshot.attackTelemetry"
          :filters="attackFilters"
          :refreshing="refreshing"
          @update:filters="setSecurityAttackFilters"
        />
        <p class="ui-hint security-boundary">{{ t('What this NAS observed, through Suricata and Fail2Ban. Approximate GeoIP locations and privacy-protected source labels are evidence-limited observations: not attribution, a firewall audit or a penetration test.') }}</p>
      </section>

      <section v-show="tab === 'checks'" id="security-panel-checks" class="security-panel" role="tabpanel" aria-labelledby="security-tab-checks">

      <div class="security-columns">
        <section class="ui-card security-card security-controls-card" aria-labelledby="security-controls-title">
          <div class="ui-card-head"><h2 id="security-controls-title">{{ t('Checks') }}</h2><span class="ui-pill muted">{{ t('{count} shown', { count: filteredControls.length }) }}</span></div>
          <div class="ui-chips" role="group" :aria-label="t('Filter checks')">
            <button v-for="filter in controlFilters" :key="filter.id" type="button" :aria-pressed="controlFilter === filter.id" @click="controlFilter = filter.id">{{ filter.name }} {{ controlCounts[filter.id] }}</button>
          </div>
          <ul v-if="filteredControls.length" class="security-list">
            <li v-for="control in filteredControls" :key="control.id" :class="control.state">
              <span class="note-mark" :class="CONTROL_MARK[control.state].tone" :title="CONTROL_MARK[control.state].name" aria-hidden="true">{{ CONTROL_MARK[control.state].mark }}</span>
              <div><strong>{{ control.label }}</strong><p>{{ control.description }}</p><small>{{ CONTROL_MARK[control.state].name }} · {{ control.evidence }}</small></div>
            </li>
          </ul>
          <p v-else class="ui-empty">{{ t('No check matches the current filter.') }}</p>
        </section>
      </div>

      <div class="security-columns">
        <section class="ui-card security-card security-score-card" aria-labelledby="security-score-title">
          <div class="ui-card-head"><h2 id="security-score-title">{{ t('Posture') }}</h2><span class="ui-pill" :class="snapshot.posture === 'Guarded' ? 'ok' : snapshot.posture === 'Unavailable' ? 'muted' : 'warn'">{{ POSTURE_NAME[snapshot.posture] }}</span></div>
          <p class="security-figure"><strong>{{ snapshot.score ?? '—' }}</strong>{{ snapshot.score === null ? ` ${t('not enough evidence for a score')}` : ` ${t('of 100')}` }}</p>
          <div v-if="snapshot.score !== null" class="ui-meter" :class="{ warn: snapshot.score < 70 }" role="img" :aria-label="t('Score {score} of 100', { score: snapshot.score })"><i :style="{ width: `${snapshot.score}%` }" /></div>
          <dl class="security-facts">
            <div><dt>{{ t('Signed-in user') }}</dt><dd>{{ snapshot.availability.identity ? snapshot.userName : t('Not reported') }}</dd></div>
            <div><dt>{{ t('Role') }}</dt><dd>{{ snapshot.availability.identity ? snapshot.userRole : t('Not reported') }}</dd></div>
            <div><dt>{{ t('OS version') }}</dt><dd>{{ snapshot.availability.version ? snapshot.version : t('Not reported') }}</dd></div>
            <div><dt>{{ t('Processor') }}</dt><dd>{{ snapshot.availability.hardware ? snapshot.architecture : t('Not reported') }}</dd></div>
          </dl>
          <p class="ui-hint">{{ t('The score is computed from {observableControlCount} checks this NAS can observe; {unavailableControlCount} more are not reported and do not count. Signing in with a browser token lowers it until gateway sessions use HttpOnly cookies.', { observableControlCount: snapshot.observableControlCount, unavailableControlCount: snapshot.unavailableControlCount }) }}</p>
          <div class="security-links">
            <a class="ui-button" href="/ui-v2/#/settings"><KeyRound :size="14" aria-hidden="true" /> {{ t('Change password') }}</a>
            <a class="ui-button" href="/ui-v2/#/network"><Network :size="14" aria-hidden="true" /> {{ t('Open Network') }}</a>
          </div>
        </section>

        <section class="ui-card security-card security-services-card" aria-labelledby="security-services-title">
          <div class="ui-card-head"><h2 id="security-services-title">{{ t('Declared ports') }}</h2><span class="ui-pill muted">{{ t('Not firewall-verified exposure') }}</span></div>
          <table v-if="filteredServices.length" class="ui-table">
            <thead><tr><th scope="col">{{ t('Service') }}</th><th scope="col">{{ t('Port') }}</th><th scope="col">{{ t('From') }}</th><th scope="col">{{ t('App state') }}</th><th scope="col">{{ t('Firewall') }}</th></tr></thead>
            <tbody>
              <tr v-for="service in filteredServices" :key="service.id">
                <th scope="row" :data-label="t('Service')"><strong>{{ service.name }}</strong></th>
                <td :data-label="t('Port')">{{ service.port }} · {{ service.protocol }}</td>
                <td :data-label="t('From')">{{ service.source === 'gateway' ? '6DAiNAS-OS' : t('App') }}</td>
                <td :data-label="t('App state')"><span class="ui-pill" :class="isUp(service.state) ? 'ok' : 'muted'">{{ isUp(service.state) ? '✓' : '■' }} {{ stateName(service.state) }}</span></td>
                <td :data-label="t('Firewall')"><span class="ui-pill muted">{{ t('Unverified') }}</span></td>
              </tr>
            </tbody>
          </table>
          <p v-else class="ui-empty">{{ snapshot.availability.gateway && snapshot.availability.applications ? t('No declared port matches the search.') : t('The list of declared ports is incomplete: a source did not answer.') }}</p>
          <p class="ui-hint">{{ t('What the gateway and the apps declare. Whether the LAN or the internet can reach them has not been verified.') }}</p>
        </section>
      </div>
      </section>
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>{{ t('Security did not load') }}</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="refreshSecurity()">{{ t('Try again') }}</button>
    </div>
    <div v-else class="ui-state" role="status">{{ t('Loading what this NAS observed…') }}</div>
  </main>
</template>
