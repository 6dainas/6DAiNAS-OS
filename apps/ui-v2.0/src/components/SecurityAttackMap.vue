<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { CSSProperties } from 'vue'
import { X } from '@lucide/vue'
import type {
  SecurityAttackFilters,
  SecurityAttackObservation,
  SecurityAttackSensorHealth,
  SecurityAttackSeverity,
  SecurityAttackTelemetry,
} from '@/types/security'
import naturalEarthLandMap from '@/assets/maps/natural-earth-50m.svg'
import { projectEquirectangular } from '@/utils/geo-map'

const props = withDefaults(defineProps<{
  telemetry: SecurityAttackTelemetry
  filters: SecurityAttackFilters
  refreshing?: boolean
}>(), { refreshing: false })

const emit = defineEmits<{
  'update:filters': [filters: SecurityAttackFilters]
}>()

/*
 * The attack map of the final design: one card with the map, one card with
 * the sources behind it. Every dot is an approximate location the GeoIP
 * database gave for a hashed source; nothing is drawn for a source it could
 * not place, and no line is drawn to this NAS, whose own place is not known.
 */

const selectedObservationId = ref<string | null>(null)
const severityRank: Record<SecurityAttackSeverity, number> = { low: 0, medium: 1, high: 2, critical: 3 }

interface AttackMarker {
  key: string
  latitude: number
  longitude: number
  location: string
  severity: SecurityAttackSeverity
  count: number
  observations: SecurityAttackObservation[]
}

function locationLabel(observation: SecurityAttackObservation): string {
  const parts = [observation.source.city, observation.source.region, observation.source.country].filter(Boolean)
  return [...new Set(parts)].join(', ') || 'Approximate location unavailable'
}

function formatTime(value?: string): string {
  if (!value || !Number.isFinite(Date.parse(value))) return 'Not reported'
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium', timeStyle: 'short',
  }).format(new Date(value))
}

function markerPosition(latitude: number, longitude: number): CSSProperties {
  const { left, top } = projectEquirectangular(latitude, longitude)
  return { left, top }
}

const markers = computed<AttackMarker[]>(() => {
  const groups = new Map<string, AttackMarker>()
  for (const observation of props.telemetry.observations) {
    const { latitude, longitude } = observation.source
    if (latitude === undefined || longitude === undefined) continue
    const key = `${latitude.toFixed(3)}:${longitude.toFixed(3)}`
    const current = groups.get(key)
    if (current) {
      current.count += observation.count
      current.observations.push(observation)
      if (severityRank[observation.severity] > severityRank[current.severity]) current.severity = observation.severity
      continue
    }
    groups.set(key, {
      key, latitude, longitude, location: locationLabel(observation),
      severity: observation.severity, count: observation.count, observations: [observation],
    })
  }
  return [...groups.values()].sort((left, right) => right.count - left.count)
})

const selectedObservation = computed(() => props.telemetry.observations
  .find((observation) => observation.id === selectedObservationId.value) ?? null)
const selectedMarker = computed(() => markers.value.find((marker) => marker.observations
  .some((observation) => observation.id === selectedObservationId.value)) ?? null)

watch(() => props.telemetry.observations.map((observation) => observation.id).join('|'), () => {
  if (selectedObservationId.value && !selectedObservation.value) selectedObservationId.value = null
})

const feedStatus = computed<'healthy' | 'degraded' | 'stale' | 'unavailable'>(() => {
  if (!props.telemetry.sourceAvailable) return 'unavailable'
  const generated = props.telemetry.generatedAt ? Date.parse(props.telemetry.generatedAt) : Number.NaN
  if (!Number.isFinite(generated) || Date.now() - generated > 120_000
    || props.telemetry.sensors.some((sensor) => sensor.status === 'stale')) return 'stale'
  if (props.telemetry.sensors.some((sensor) => ['degraded', 'unavailable', 'disabled'].includes(sensor.status))) return 'degraded'
  return 'healthy'
})

const FEED_NAME = { healthy: 'Live', degraded: 'Degraded', stale: 'Stale', unavailable: 'Unavailable' } as const
const statusLabel = computed(() => props.refreshing ? 'Updating…' : FEED_NAME[feedStatus.value])
const FEED: Record<'healthy' | 'degraded' | 'stale' | 'unavailable', { mark: string; tone: string }> = {
  healthy: { mark: '●', tone: 'ok' },
  degraded: { mark: '▲', tone: 'warn' },
  stale: { mark: '▲', tone: 'warn' },
  unavailable: { mark: '■', tone: 'muted' },
}
const SEVERITY: Record<SecurityAttackSeverity, { mark: string; tone: string; name: string }> = {
  critical: { mark: '!', tone: 'bad', name: 'Critical' },
  high: { mark: '!', tone: 'bad', name: 'High' },
  medium: { mark: '▲', tone: 'warn', name: 'Medium' },
  low: { mark: 'i', tone: 'muted', name: 'Low' },
}
const WINDOW_NAME: Record<string, string> = { '1h': 'the last hour', '6h': 'the last 6 hours', '24h': 'the last 24 hours', '7d': 'the last 7 days' }

function sensorTone(sensor: SecurityAttackSensorHealth): { mark: string; tone: string } {
  if (sensor.status === 'healthy') return { mark: '✓', tone: 'ok' }
  return ['degraded', 'stale'].includes(sensor.status) ? { mark: '▲', tone: 'warn' } : { mark: '■', tone: 'muted' }
}
const hasObservations = computed(() => props.telemetry.observations.length > 0)
const hasMappedObservations = computed(() => markers.value.length > 0)
const hasCollectingObservationSensor = computed(() => props.telemetry.sensors.some((sensor) =>
  ['suricata', 'fail2ban'].includes(sensor.id) && ['healthy', 'degraded', 'stale'].includes(sensor.status)))

function updateFilter(key: keyof SecurityAttackFilters, event: Event): void {
  const target = event.target as HTMLSelectElement
  emit('update:filters', { ...props.filters, [key]: target.value })
}

function selectMarker(marker: AttackMarker): void {
  selectedObservationId.value = marker.observations[0]?.id ?? null
}

function sensorLabel(sensor: SecurityAttackSensorHealth): string {
  return sensor.id === 'suricata' ? 'Suricata IDS' : sensor.id === 'fail2ban' ? 'Fail2Ban' : 'GeoIP enrichment'
}
</script>

<template>
  <div class="attack">
    <section class="ui-card attack-card" aria-labelledby="cyber-attack-map-title">
      <div class="ui-card-head">
        <h2 id="cyber-attack-map-title">Attack map</h2>
        <div class="attack-head-actions">
          <span class="ui-pill cyber-map-feed-state" :class="[feedStatus, FEED[feedStatus].tone]" role="status" aria-live="polite">{{ FEED[feedStatus].mark }} {{ statusLabel }}</span>
          <label class="attack-select"><span class="sr-only">Time window</span>
            <select :value="filters.window" :disabled="refreshing" aria-label="Time window" @change="updateFilter('window', $event)"><option value="1h">Last hour</option><option value="6h">Last 6 hours</option><option value="24h">Last 24 hours</option><option value="7d">Last 7 days</option></select>
          </label>
        </div>
      </div>

      <div class="cyber-map-plot" role="region" :aria-label="telemetry.sourceAvailable ? `${markers.length} approximate Cyber Attack Map marker groups` : 'Cyber Attack Map unavailable'">
        <svg viewBox="0 0 360 180" preserveAspectRatio="xMidYMid meet" data-map-source="Natural Earth 1:50m" aria-hidden="true" focusable="false">
          <image class="cyber-map-land" :href="naturalEarthLandMap" width="360" height="180" preserveAspectRatio="none" />
        </svg>

        <button
          v-for="marker in markers"
          :key="marker.key"
          type="button"
          class="cyber-map-marker"
          :class="[marker.severity, { selected: selectedMarker?.key === marker.key }]"
          :style="markerPosition(marker.latitude, marker.longitude)"
          :aria-label="`${marker.count} observations near ${marker.location}, highest severity ${marker.severity}`"
          :aria-pressed="selectedMarker?.key === marker.key"
          :title="`${marker.count} near ${marker.location}`"
          @click="selectMarker(marker)"
        ><b>{{ marker.count }}</b></button>

        <div v-if="!telemetry.sourceAvailable" class="cyber-map-empty" role="status">
          <strong>Trusted geo-security telemetry unavailable</strong><span>{{ telemetry.unavailableReason }} The map keeps zero markers until the authenticated producer returns validated evidence.</span>
        </div>
        <div v-else-if="!hasMappedObservations" class="cyber-map-empty" role="status">
          <strong>{{ hasObservations ? 'Observations are not geolocated' : hasCollectingObservationSensor ? 'No matching observations' : 'Security sensors are not collecting' }}</strong>
          <span>{{ hasObservations ? 'The event list remains available, but local, outbound, and unvalidated source observations are deliberately not plotted.' : hasCollectingObservationSensor ? 'The producer store is reachable and contains no observations for the selected filters.' : 'The producer store is reachable, but no active IDS or ban feed can support a no-events claim.' }}</span>
        </div>
      </div>

      <div class="attack-under">
        <div class="attack-sensors" aria-label="Security sensor health">
          <span v-for="sensor in telemetry.sensors" :key="sensor.id" class="ui-pill" :class="[sensorTone(sensor).tone, sensor.status]" :title="`${sensor.message}${sensor.lastSuccessAt ? ` Last successful read ${formatTime(sensor.lastSuccessAt)}.` : ''}`">{{ sensorTone(sensor).mark }} {{ sensorLabel(sensor) }}</span>
        </div>
        <p v-if="telemetry.summary" class="attack-facts"><span>{{ telemetry.summary.totalEvents }} observations</span><span>Mapped remote observations {{ telemetry.summary.geolocatedEvents }}</span><span>Unmapped {{ telemetry.summary.unlocatedEvents }}</span><span>Pseudonymous source groups {{ telemetry.summary.uniqueSources }}</span></p>
      </div>

      <!-- A sensor that is not healthy says why in words, not only in a tooltip. -->
      <p v-for="sensor in telemetry.sensors.filter((item) => item.status !== 'healthy')" :key="`note-${sensor.id}`" class="attack-sensor-note">{{ sensorTone(sensor).mark }} {{ sensorLabel(sensor) }} is {{ sensor.status }}: {{ sensor.message }}</p>

      <div v-if="selectedObservation" class="attack-selection" aria-live="polite">
        <span class="note-mark" :class="SEVERITY[selectedObservation.severity].tone" aria-hidden="true">{{ SEVERITY[selectedObservation.severity].mark }}</span>
        <div>
          <strong>{{ selectedObservation.category }} · {{ selectedObservation.severity }}</strong>
          <span>{{ selectedObservation.sourceIp }} · {{ locationLabel(selectedObservation) }}</span>
          <small>{{ selectedObservation.sensor }} · {{ selectedObservation.action }} · {{ selectedObservation.count }} event{{ selectedObservation.count === 1 ? '' : 's' }}<template v-if="selectedObservation.target.service || selectedObservation.target.port"> · Target: {{ selectedObservation.target.service ?? 'service' }}{{ selectedObservation.target.port ? `:${selectedObservation.target.port}` : '' }} {{ selectedObservation.target.protocol ?? '' }}</template> · <time :datetime="selectedObservation.observedAt">{{ formatTime(selectedObservation.observedAt) }}</time></small>
          <p>{{ selectedObservation.evidence }}</p>
        </div>
        <button class="ui-icon-button" type="button" aria-label="Close the details" @click="selectedObservationId = null"><X :size="14" aria-hidden="true" /></button>
      </div>

    </section>

    <section class="ui-card attack-card cyber-map-event-alternative" aria-labelledby="cyber-map-event-list-title">
      <div class="ui-card-head">
        <h2 id="cyber-map-event-list-title">Sources</h2>
        <div class="attack-head-actions" role="group" aria-label="Cyber Attack Map filters">
          <span class="ui-pill muted">{{ telemetry.observations.length }} in {{ WINDOW_NAME[filters.window] ?? filters.window }}</span>
          <label class="attack-select"><span class="sr-only">Severity</span>
            <select :value="filters.severity" :disabled="refreshing" aria-label="Severity" @change="updateFilter('severity', $event)"><option value="all">All severities</option><option value="critical">Critical</option><option value="high">High</option><option value="medium">Medium</option><option value="low">Low</option></select>
          </label>
          <label class="attack-select"><span class="sr-only">Sensor</span>
            <select :value="filters.sensor" :disabled="refreshing" aria-label="Sensor" @change="updateFilter('sensor', $event)"><option value="all">All sensors</option><option value="suricata">Suricata IDS</option><option value="fail2ban">Fail2Ban</option></select>
          </label>
        </div>
      </div>
      <table v-if="telemetry.observations.length" class="ui-table attack-table">
        <thead><tr><th scope="col">Source</th><th scope="col">Signature</th><th scope="col">Severity</th><th scope="col">Hits</th><th scope="col">Action</th></tr></thead>
        <tbody>
          <tr v-for="observation in telemetry.observations" :key="observation.id" :class="{ selected: observation.id === selectedObservationId }">
            <th scope="row" data-label="Source">
              <button type="button" class="attack-source" :aria-pressed="observation.id === selectedObservationId" @click="selectedObservationId = observation.id"><strong>{{ observation.sourceIp }}</strong><small>{{ locationLabel(observation) }}</small></button>
            </th>
            <td data-label="Signature"><span class="attack-two"><span>{{ observation.category }}</span><small><time :datetime="observation.observedAt">{{ formatTime(observation.observedAt) }}</time></small></span></td>
            <td data-label="Severity"><span class="ui-pill" :class="SEVERITY[observation.severity].tone">{{ SEVERITY[observation.severity].mark }} {{ SEVERITY[observation.severity].name }}</span></td>
            <td data-label="Hits"><b>{{ observation.count }}</b></td>
            <td data-label="Action"><span class="ui-pill" :class="observation.action === 'blocked' ? 'ok' : 'muted'">{{ observation.action === 'blocked' ? '✓ Blocked' : 'Observed' }}</span></td>
          </tr>
        </tbody>
      </table>
      <p v-else class="ui-empty cyber-map-list-empty" role="status">{{ !telemetry.sourceAvailable ? 'The event list is unavailable with the producer.' : hasCollectingObservationSensor ? 'No stored event records match the selected filters.' : 'No active IDS or ban feed is supplying event records.' }}</p>
      <p class="ui-hint">A source is a privacy label, not an address. Blocked means Fail2Ban banned it; this page cannot block one itself.</p>
    </section>

    <div class="attack-notes">
    <p v-if="telemetry.privacy" class="ui-hint cyber-map-boundary"><strong>Privacy protected:</strong> source addresses are {{ telemetry.privacy.ipMode }}, locations are approximate to {{ telemetry.privacy.geoPrecision }} level, and telemetry retention is {{ telemetry.privacy.retentionHours }} hours. A marker is an approximate remote-source signal, not proof of an attack or attribution.</p>
    <p v-else class="ui-hint cyber-map-boundary unavailable">{{ telemetry.unavailableReason ?? 'Trusted security telemetry is unavailable.' }} Generic notification events are never plotted.</p>
    <p v-if="telemetry.privacy" class="ui-hint cyber-map-attribution">
        Map geometry: <a href="https://www.naturalearthdata.com" target="_blank" rel="noopener noreferrer">Natural Earth 1:50m</a> (public domain).
        GeoIP enrichment uses the locally installed database; when DB-IP Lite is configured,
        <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">IP Geolocation by DB-IP</a>.
        Generated {{ formatTime(telemetry.generatedAt ?? undefined) }} · polls every 30 seconds.
      </p>
    </div>
  </div>
</template>

<style scoped>
.attack { display: flex; flex-direction: column; gap: 12px; }
.attack-card { display: flex; flex-direction: column; gap: 10px; padding: 16px; min-width: 0; }
.attack-card .ui-card-head { flex-wrap: wrap; margin-bottom: 0; }
.attack-card .ui-hint { margin: 0; }
.attack-head-actions { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 8px; }
.attack-select select { height: var(--control-height-compact); padding: 0 8px; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--field); color: var(--text); font: inherit; font-size: var(--font-size-body-small); }
.attack-select select:focus-visible { outline: none; box-shadow: var(--focus-ring); }
.attack-select option { background: var(--popover); color: var(--text); }

.cyber-map-plot { position: relative; width: min(100%, 540px); aspect-ratio: 2 / 1; margin: 0 auto; }
.cyber-map-plot svg { display: block; width: 100%; height: 100%; }
.cyber-map-marker { position: absolute; display: grid; place-items: center; min-width: 22px; height: 22px; padding: 0 5px; transform: translate(-50%, -50%); border: 2px solid var(--canvas); border-radius: 999px; background: var(--text-muted); color: var(--canvas); font: inherit; font-size: 11px; font-weight: 700; line-height: 1; cursor: pointer; }
.cyber-map-marker.critical, .cyber-map-marker.high { background: var(--bad); color: var(--bad-ink); }
.cyber-map-marker.medium { background: var(--warn); color: #1a1205; }
.cyber-map-marker.selected { outline: 2px solid var(--text); outline-offset: 2px; }
.cyber-map-marker:focus-visible { outline: none; box-shadow: var(--focus-ring); }
.cyber-map-empty { position: absolute; inset: 0; display: grid; align-content: center; justify-items: center; gap: 4px; padding: 16px; color: var(--text-muted); font-size: var(--font-size-body-small); text-align: center; }
.cyber-map-empty strong { color: var(--text-soft); font-size: var(--font-size-body); }
.cyber-map-empty span { max-width: 52ch; }

.attack-under { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; }
.attack-sensors { display: flex; flex-wrap: wrap; gap: 6px; }
.attack-sensor-note { margin: 0; color: var(--warn); font-size: var(--font-size-body-small); }
.attack-facts { display: flex; flex-wrap: wrap; gap: 4px 14px; margin: 0; color: var(--text-muted); font-size: var(--font-size-body-small); font-variant-numeric: tabular-nums; }
.attack-selection { display: flex; align-items: flex-start; gap: 11px; padding: 11px 12px; border: 1px solid var(--line-strong); border-radius: var(--radius-md); background: rgba(var(--glass-rgb), 0.06); }
.attack-selection > div { flex: 1; display: grid; gap: 2px; min-width: 0; }
.attack-selection strong { color: var(--text); font-size: var(--font-size-body); overflow-wrap: anywhere; }
.attack-selection span, .attack-selection p { margin: 0; color: var(--text-soft); font-size: var(--font-size-body-small); overflow-wrap: anywhere; }
.attack-selection small { color: var(--text-muted); font-size: var(--font-size-caption); }
.attack-selection .ui-icon-button { width: 26px; height: 26px; }
.attack-notes { display: grid; gap: 4px; }
.attack-notes .ui-hint { margin: 0; max-width: 120ch; font-size: var(--font-size-caption); }
.cyber-map-attribution a { color: inherit; }

.attack-table { margin: 0 -4px; width: calc(100% + 8px); }
.attack-table tr.selected th, .attack-table tr.selected td { background: rgba(var(--glass-rgb), 0.08); }
.attack-source { display: grid; gap: 1px; padding: 0; border: 0; background: transparent; color: inherit; font: inherit; text-align: left; cursor: pointer; }
.attack-source strong { color: var(--text); font-family: ui-monospace, SFMono-Regular, Consolas, monospace; font-size: 12px; font-weight: 600; overflow-wrap: anywhere; }
.attack-source:hover strong { text-decoration: underline; }
.attack-source:focus-visible { outline: none; border-radius: 4px; box-shadow: var(--focus-ring); }
.attack-source small, .attack-two small { color: var(--text-muted); font-size: var(--font-size-caption); }
.attack-two { display: inline-grid; gap: 1px; }
@media (max-width: 760px) {
  .attack-source { text-align: right; justify-items: end; }
  .attack-two { justify-items: end; }
}
</style>
