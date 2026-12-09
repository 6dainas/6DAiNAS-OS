<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { CSSProperties } from 'vue'
import {
  Activity,
  AlertTriangle,
  Ban,
  CheckCircle2,
  Clock3,
  Crosshair,
  Globe2,
  MapPin,
  Radio,
  RefreshCw,
  ShieldAlert,
  WifiOff,
} from '@lucide/vue'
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
  refresh: []
  'update:filters': [filters: SecurityAttackFilters]
}>()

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

const statusLabel = computed(() => props.refreshing ? 'UPDATING' : feedStatus.value.toUpperCase())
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
  <article class="dashboard-card cyber-attack-map-card" aria-labelledby="cyber-attack-map-title">
    <div class="cyber-map-heading">
      <div>
        <h2 id="cyber-attack-map-title"><Globe2 :size="18" /> Cyber Attack Map</h2>
        <p>Read-only remote-source security observations, enriched locally with approximate GeoIP evidence.</p>
      </div>
      <div class="cyber-map-heading-actions">
        <span class="cyber-map-feed-state" :class="feedStatus" role="status" aria-live="polite"><Radio :size="13" />{{ statusLabel }}</span>
        <button type="button" :disabled="refreshing" aria-label="Refresh cyber attack telemetry" @click="emit('refresh')"><RefreshCw :size="15" :class="{ spinning: refreshing }" /></button>
      </div>
    </div>

    <div v-if="telemetry.privacy" class="cyber-map-boundary">
      <ShieldAlert :size="15" />
      <span><strong>Privacy protected:</strong> source addresses are {{ telemetry.privacy.ipMode }}, locations are approximate to {{ telemetry.privacy.geoPrecision }} level, and telemetry retention is {{ telemetry.privacy.retentionHours }} hours. A marker is an approximate remote-source signal, not proof of an attack or attribution.</span>
    </div>
    <div v-else class="cyber-map-boundary unavailable">
      <AlertTriangle :size="15" /><span>{{ telemetry.unavailableReason ?? 'Trusted security telemetry is unavailable.' }} Generic notification events are never plotted.</span>
    </div>

    <p v-if="telemetry.privacy" class="cyber-map-attribution">
      Map geometry: <a href="https://www.naturalearthdata.com" target="_blank" rel="noopener noreferrer">Natural Earth 1:50m</a> (public domain).
      GeoIP enrichment uses the locally installed database; when DB-IP Lite is configured,
      <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">IP Geolocation by DB-IP</a>.
    </p>

    <div class="cyber-map-toolbar" role="group" aria-label="Cyber Attack Map filters">
      <label>Time window<select :value="filters.window" :disabled="refreshing" @change="updateFilter('window', $event)"><option value="1h">Last hour</option><option value="6h">Last 6 hours</option><option value="24h">Last 24 hours</option><option value="7d">Last 7 days</option></select></label>
      <label>Severity<select :value="filters.severity" :disabled="refreshing" @change="updateFilter('severity', $event)"><option value="all">All severities</option><option value="critical">Critical</option><option value="high">High</option><option value="medium">Medium</option><option value="low">Low</option></select></label>
      <label>Sensor<select :value="filters.sensor" :disabled="refreshing" @change="updateFilter('sensor', $event)"><option value="all">All sensors</option><option value="suricata">Suricata IDS</option><option value="fail2ban">Fail2Ban</option></select></label>
      <span class="cyber-map-updated"><Clock3 :size="14" />Generated {{ formatTime(telemetry.generatedAt ?? undefined) }} · polls every 30 seconds</span>
    </div>

    <section class="cyber-map-sensors" aria-label="Security sensor health">
      <article v-for="sensor in telemetry.sensors" :key="sensor.id" :class="sensor.status">
        <span><Activity v-if="sensor.status === 'healthy'" :size="16" /><AlertTriangle v-else-if="['degraded', 'stale'].includes(sensor.status)" :size="16" /><WifiOff v-else :size="16" /></span>
        <div><strong>{{ sensorLabel(sensor) }}</strong><small>{{ sensor.status }}</small><p>{{ sensor.message }}</p><time v-if="sensor.lastSuccessAt" :datetime="sensor.lastSuccessAt">Last successful read {{ formatTime(sensor.lastSuccessAt) }}</time></div>
      </article>
    </section>

    <div class="cyber-map-layout">
      <div class="cyber-map-plot" role="region" :aria-label="telemetry.sourceAvailable ? `${markers.length} approximate Cyber Attack Map marker groups` : 'Cyber Attack Map unavailable'">
        <svg viewBox="0 0 360 180" preserveAspectRatio="xMidYMid meet" data-map-source="Natural Earth 1:50m" aria-hidden="true" focusable="false">
          <defs><pattern id="security-map-grid" width="30" height="30" patternUnits="userSpaceOnUse"><path d="M30 0H0V30" vector-effect="non-scaling-stroke" /></pattern></defs>
          <rect width="360" height="180" fill="url(#security-map-grid)" />
          <path class="cyber-map-axis" d="M180 0V180M0 90H360" vector-effect="non-scaling-stroke" />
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
          @click="selectMarker(marker)"
        ><MapPin :size="15" /><b>{{ marker.count }}</b></button>

        <div v-if="!telemetry.sourceAvailable" class="cyber-map-empty" role="status">
          <WifiOff :size="32" /><strong>Trusted geo-security telemetry unavailable</strong><span>{{ telemetry.unavailableReason }} The map keeps zero markers until the authenticated producer returns validated evidence.</span>
        </div>
        <div v-else-if="!hasMappedObservations" class="cyber-map-empty" role="status">
          <Globe2 :size="32" />
          <strong>{{ hasObservations ? 'Observations are not geolocated' : hasCollectingObservationSensor ? 'No matching observations' : 'Security sensors are not collecting' }}</strong>
          <span>{{ hasObservations ? 'The event list remains available, but local, outbound, and unvalidated source observations are deliberately not plotted.' : hasCollectingObservationSensor ? 'The producer store is reachable and contains no observations for the selected filters.' : 'The producer store is reachable, but no active IDS or ban feed can support a no-events claim.' }}</span>
        </div>
      </div>

      <aside class="cyber-map-evidence" aria-live="polite">
        <div class="cyber-map-facts">
          <span><strong>{{ telemetry.summary?.totalEvents ?? '—' }}</strong>Total observations</span>
          <span><strong>{{ telemetry.summary?.geolocatedEvents ?? '—' }}</strong>Mapped remote observations</span>
          <span><strong>{{ telemetry.summary?.unlocatedEvents ?? '—' }}</strong>Unmapped observations</span>
          <span><strong>{{ telemetry.summary?.uniqueSources ?? '—' }}</strong>Pseudonymous source groups</span>
        </div>

        <div v-if="selectedObservation" class="cyber-map-selection">
          <Crosshair :size="17" />
          <div>
            <strong>{{ selectedObservation.category }} · {{ selectedObservation.severity }}</strong>
            <span>{{ selectedObservation.sourceIp }} · {{ locationLabel(selectedObservation) }}</span>
            <small>{{ selectedObservation.sensor }} · {{ selectedObservation.action }} · {{ selectedObservation.count }} event{{ selectedObservation.count === 1 ? '' : 's' }}</small>
            <small v-if="selectedObservation.target.service || selectedObservation.target.port">Target: {{ selectedObservation.target.service ?? 'service' }}{{ selectedObservation.target.port ? `:${selectedObservation.target.port}` : '' }} {{ selectedObservation.target.protocol ?? '' }}</small>
            <p>{{ selectedObservation.evidence }}</p>
            <time :datetime="selectedObservation.observedAt">{{ formatTime(selectedObservation.observedAt) }}</time>
          </div>
        </div>
        <div v-else class="cyber-map-selection empty"><Crosshair :size="16" /><span>Select a marker or event row to inspect its producer-supplied evidence.</span></div>
      </aside>
    </div>

    <section class="cyber-map-event-alternative" aria-labelledby="cyber-map-event-list-title">
      <div><h3 id="cyber-map-event-list-title">Security observation list</h3><span>{{ telemetry.observations.length }} aggregated records returned</span></div>
      <ul v-if="telemetry.observations.length">
        <li v-for="observation in telemetry.observations" :key="observation.id">
          <button type="button" :class="{ selected: observation.id === selectedObservationId }" :aria-pressed="observation.id === selectedObservationId" @click="selectedObservationId = observation.id">
            <component :is="observation.action === 'blocked' ? Ban : observation.severity === 'low' ? Activity : AlertTriangle" :size="15" />
            <span><strong>{{ observation.category }}</strong><small>{{ observation.sourceIp }} · {{ locationLabel(observation) }}</small></span>
            <em :class="observation.severity">{{ observation.severity }}</em>
            <b>{{ observation.count }}</b>
            <time :datetime="observation.observedAt">{{ formatTime(observation.observedAt) }}</time>
          </button>
        </li>
      </ul>
      <div v-else class="cyber-map-list-empty" role="status"><CheckCircle2 v-if="telemetry.sourceAvailable && hasCollectingObservationSensor" :size="18" /><WifiOff v-else :size="18" /><span>{{ !telemetry.sourceAvailable ? 'The event list is unavailable with the producer.' : hasCollectingObservationSensor ? 'No stored event records match the selected filters.' : 'No active IDS or ban feed is supplying event records.' }}</span></div>
    </section>
  </article>
</template>

<style scoped>
.cyber-attack-map-card { display: grid; gap: 12px; min-width: 0; padding: 16px; }
.cyber-map-heading { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; }
.cyber-map-heading h2 { display: flex; align-items: center; gap: 7px; margin: 0; font-size: var(--font-size-section); }
.cyber-map-heading h2 svg { color: var(--accent); }
.cyber-map-heading p { margin: 4px 0 0; color: var(--color-text-muted); font-size: var(--font-size-body-small); line-height: var(--line-height-body); }
.cyber-map-heading-actions { display: flex; align-items: center; gap: 8px; flex: 0 0 auto; }
.cyber-map-heading-actions button { display: grid; width: 36px; height: 36px; padding: 0; border: 1px solid rgba(var(--glass-rgb), 0.18); border-radius: 7px; color: var(--text-soft); background: rgba(var(--glass-rgb), 0.18); cursor: pointer; place-items: center; }
.cyber-map-heading-actions button:disabled { cursor: wait; opacity: .6; }
.cyber-map-feed-state { display: inline-flex; align-items: center; gap: 5px; min-height: 36px; color: var(--ok); font-size: var(--font-size-caption); font-weight: 700; }
.cyber-map-feed-state.degraded { color: var(--warn); }
.cyber-map-feed-state.stale, .cyber-map-feed-state.unavailable { color: var(--bad); }
.cyber-map-boundary { display: flex; align-items: center; gap: 8px; min-height: 38px; padding: 8px 10px; border: 1px solid color-mix(in srgb, var(--ok) 20%, transparent); border-radius: 7px; color: var(--ok); background: color-mix(in srgb, var(--ok) 10%, transparent); font-size: var(--font-size-caption); line-height: var(--line-height-body); }
.cyber-map-boundary.unavailable { border-color: color-mix(in srgb, var(--warn) 20%, transparent); color: var(--warn); background: color-mix(in srgb, var(--warn) 10%, transparent); }
.cyber-map-boundary svg { flex: 0 0 auto; }
.cyber-map-attribution { margin: -5px 0 0; color: var(--color-text-muted); font-size: var(--font-size-caption); }
.cyber-map-attribution a { color: var(--text-soft); }
.cyber-map-attribution a:focus-visible { outline: 2px solid #fff; outline-offset: 2px; }
.cyber-map-toolbar { display: flex; align-items: end; gap: 10px; min-width: 0; }
.cyber-map-toolbar label { display: grid; gap: 4px; min-width: 145px; color: var(--color-text-muted); font-size: var(--font-size-caption); }
.cyber-map-toolbar select { min-width: 0; min-height: 36px; padding: 0 30px 0 9px; border: 1px solid rgba(var(--glass-rgb), 0.18); border-radius: 7px; color: var(--color-text-soft); background: rgba(var(--glass-rgb), 0.12); font: inherit; font-size: var(--font-size-body-small); }
.cyber-map-updated { display: inline-flex; align-items: center; gap: 6px; min-height: 36px; margin-left: auto; color: var(--color-text-muted); font-size: var(--font-size-caption); text-align: right; }
.cyber-map-sensors { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 9px; }
.cyber-map-sensors article { display: grid; grid-template-columns: 28px minmax(0, 1fr); gap: 8px; min-width: 0; min-height: 84px; padding: 10px; border: 1px solid color-mix(in srgb, var(--ok) 17%, transparent); border-radius: 8px; background: color-mix(in srgb, var(--ok) 8%, transparent); }
.cyber-map-sensors article.degraded, .cyber-map-sensors article.stale { border-color: color-mix(in srgb, var(--warn) 24%, transparent); background: color-mix(in srgb, var(--warn) 8%, transparent); }
.cyber-map-sensors article.unavailable, .cyber-map-sensors article.disabled { border-color: rgba(var(--glass-rgb), 0.16); background: rgba(var(--glass-rgb), 0.05); }
.cyber-map-sensors article > span { display: grid; width: 28px; height: 28px; border-radius: 50%; color: var(--ok); background: color-mix(in srgb, var(--ok) 12%, transparent); place-items: center; }
.cyber-map-sensors article.degraded > span, .cyber-map-sensors article.stale > span { color: var(--warn); }
.cyber-map-sensors article.unavailable > span, .cyber-map-sensors article.disabled > span { color: var(--text-muted); }
.cyber-map-sensors strong, .cyber-map-sensors small, .cyber-map-sensors p, .cyber-map-sensors time { display: block; overflow-wrap: anywhere; }
.cyber-map-sensors strong { color: var(--color-text-soft); font-size: var(--font-size-body-small); }
.cyber-map-sensors small { margin-top: 2px; color: var(--ok); font-size: var(--font-size-caption); text-transform: uppercase; }
.cyber-map-sensors .degraded small, .cyber-map-sensors .stale small { color: var(--warn); }
.cyber-map-sensors .unavailable small, .cyber-map-sensors .disabled small { color: var(--text-muted); }
.cyber-map-sensors p, .cyber-map-sensors time { margin: 3px 0 0; color: var(--color-text-muted); font-size: var(--font-size-caption); line-height: 1.35; }
.cyber-map-layout { display: grid; grid-template-columns: minmax(0, 1fr) minmax(260px, 300px); align-items: start; gap: 10px; min-width: 0; }
.cyber-map-plot { position: relative; min-width: 0; overflow: hidden; border: 1px solid rgba(var(--glass-rgb), 0.14); border-radius: 9px; aspect-ratio: 2 / 1; background: radial-gradient(circle at 50% 45%, color-mix(in srgb, var(--accent) 17%, transparent), transparent 60%), var(--field); }
.cyber-map-plot > svg { display: block; width: 100%; height: 100%; }
.cyber-map-plot :deep(pattern path) { fill: none; stroke: color-mix(in srgb, var(--accent) 6%, transparent); stroke-width: 1; }
.cyber-map-axis { fill: none; stroke: color-mix(in srgb, var(--accent) 9%, transparent); stroke-width: .35; }
.cyber-map-marker { position: absolute; z-index: 2; display: grid; grid-template-columns: 14px auto; gap: 2px; min-width: 36px; height: 36px; padding: 0 6px; border: 1px solid color-mix(in srgb, var(--accent) 68%, transparent); border-radius: 18px; color: var(--accent); background: rgba(var(--glass-rgb), 0.12); box-shadow: 0 0 0 5px color-mix(in srgb, var(--accent) 8%, transparent); cursor: pointer; place-items: center; transform: translate(-50%, -50%); }
.cyber-map-marker.medium { color: var(--warn); border-color: currentColor; background: color-mix(in srgb, var(--warn) 75%, transparent); }
.cyber-map-marker.high, .cyber-map-marker.critical { color: var(--bad); border-color: currentColor; background: color-mix(in srgb, var(--bad) 75%, transparent); }
.cyber-map-marker b { font-size: var(--font-size-caption); }
.cyber-map-marker.selected { box-shadow: 0 0 0 3px rgba(0, 0, 0, 1), 0 0 0 6px currentColor; }
.cyber-map-empty { position: absolute; inset: 0; display: grid; max-width: 440px; margin: auto; padding: 22px; color: var(--text-muted); text-align: center; place-content: center; place-items: center; pointer-events: none; }
.cyber-map-empty strong { margin: 8px 0 4px; color: var(--color-text-soft); font-size: var(--font-size-body); }
.cyber-map-empty span { font-size: var(--font-size-body-small); line-height: var(--line-height-body); }
.cyber-map-evidence { display: grid; align-content: start; gap: 10px; min-width: 0; }
.cyber-map-facts { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 7px; }
.cyber-map-facts span { display: grid; gap: 3px; min-width: 0; min-height: 62px; padding: 9px; border: 1px solid rgba(var(--glass-rgb), 0.12); border-radius: 7px; color: var(--color-text-muted); font-size: var(--font-size-caption); }
.cyber-map-facts strong { color: var(--color-text-soft); font-size: var(--font-size-body); }
.cyber-map-selection { display: grid; grid-template-columns: 22px minmax(0, 1fr); gap: 7px; min-width: 0; padding: 10px; border: 1px solid rgba(var(--glass-rgb), 0.14); border-radius: 7px; color: var(--accent); background: rgba(var(--glass-rgb), 0.08); }
.cyber-map-selection strong, .cyber-map-selection span, .cyber-map-selection small, .cyber-map-selection time { display: block; overflow-wrap: anywhere; }
.cyber-map-selection strong { color: var(--color-text-soft); font-size: var(--font-size-body); text-transform: capitalize; }
.cyber-map-selection span, .cyber-map-selection small, .cyber-map-selection time { margin-top: 3px; color: var(--color-text-muted); font-size: var(--font-size-caption); line-height: var(--line-height-body); }
.cyber-map-selection p { margin: 7px 0 0; color: var(--text-soft); font-size: var(--font-size-caption); line-height: var(--line-height-body); }
.cyber-map-selection.empty { color: var(--text-muted); font-size: var(--font-size-caption); }
.cyber-map-event-alternative { display: grid; gap: 8px; min-width: 0; }
.cyber-map-event-alternative > div:first-child { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; }
.cyber-map-event-alternative h3 { margin: 0; color: var(--color-text-soft); font-size: var(--font-size-body); }
.cyber-map-event-alternative > div:first-child span { color: var(--color-text-muted); font-size: var(--font-size-caption); }
.cyber-map-event-alternative ul { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 6px; max-height: 230px; margin: 0; padding: 0; overflow: auto; list-style: none; scrollbar-width: thin; }
.cyber-map-event-alternative li { min-width: 0; }
.cyber-map-event-alternative li button { display: grid; grid-template-columns: 20px minmax(120px, 1fr) auto 28px minmax(110px, auto); align-items: center; gap: 7px; width: 100%; min-height: 50px; padding: 7px 8px; border: 1px solid rgba(var(--glass-rgb), 0.12); border-radius: 7px; color: var(--text-muted); background: rgba(var(--glass-rgb), 0.16); cursor: pointer; text-align: left; }
.cyber-map-event-alternative li button.selected { border-color: var(--accent); background: color-mix(in srgb, var(--accent) 22%, transparent); }
.cyber-map-event-alternative li span { min-width: 0; }
.cyber-map-event-alternative li strong, .cyber-map-event-alternative li small { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cyber-map-event-alternative li strong { color: var(--color-text-soft); font-size: var(--font-size-body-small); }
.cyber-map-event-alternative li small, .cyber-map-event-alternative time { color: var(--color-text-muted); font-size: var(--font-size-caption); }
.cyber-map-event-alternative em { padding: 3px 6px; border-radius: 10px; color: var(--accent); background: color-mix(in srgb, var(--accent) 17%, transparent); font-size: var(--font-size-caption); font-style: normal; text-transform: uppercase; }
.cyber-map-event-alternative em.medium { color: var(--warn); background: color-mix(in srgb, var(--warn) 14%, transparent); }
.cyber-map-event-alternative em.high, .cyber-map-event-alternative em.critical { color: var(--bad); background: color-mix(in srgb, var(--bad) 16%, transparent); }
.cyber-map-event-alternative li b { color: var(--color-text-soft); font-size: var(--font-size-caption); text-align: center; }
.cyber-map-list-empty { display: flex; align-items: center; gap: 7px; min-height: 50px; padding: 10px; border: 1px dashed rgba(var(--glass-rgb), 0.14); border-radius: 7px; color: var(--color-text-muted); font-size: var(--font-size-body-small); }
:is(button, select):focus-visible { outline: 2px solid #fff; outline-offset: 2px; }
@media (max-width: 1180px) { .cyber-map-toolbar { flex-wrap: wrap; } .cyber-map-updated { width: 100%; margin-left: 0; text-align: left; } .cyber-map-event-alternative ul { grid-template-columns: 1fr; } }
@media (max-width: 900px) { .cyber-map-layout { grid-template-columns: 1fr; } .cyber-map-sensors { grid-template-columns: 1fr; } .cyber-map-evidence { grid-template-columns: 1fr; } }
@media (max-width: 620px) { .cyber-map-heading { display: grid; } .cyber-map-heading-actions { justify-content: space-between; } .cyber-map-toolbar label { width: 100%; } .cyber-map-toolbar select { width: 100%; } .cyber-map-facts { grid-template-columns: 1fr 1fr; } .cyber-map-event-alternative li button { grid-template-columns: 20px minmax(0, 1fr) auto 28px; } .cyber-map-event-alternative time { grid-column: 2 / -1; } }
@media (max-width: 420px) { .cyber-map-facts { grid-template-columns: 1fr; } }
</style>
