import { ApiError, apiRequest } from './http'
import type {
  SecurityAttackFilters,
  SecurityAttackObservation,
  SecurityAttackPrivacy,
  SecurityAttackSensorHealth,
  SecurityAttackSensor,
  SecurityAttackSeverity,
  SecurityAttackTelemetry,
  SecurityAttackWindow,
  SecurityControl,
  SecurityEvent,
  SecurityServiceObservation,
  SecuritySnapshot,
} from '@/types/security'
import { t } from '@/i18n'

interface ApiEnvelope<T> { data: T }
interface UserPayload { username?: string; nickname?: string; role?: string }
interface VersionPayload { current_version?: string; need_update?: boolean }
interface HardwarePayload { arch?: string }
interface UtilizationPayload { sys_disk?: { health?: boolean } }
interface SharePayload { id?: number; anonymous?: boolean }
interface StoredEvent {
  uuid?: string
}
interface AppGridItem {
  name?: string
  title?: Record<string, string>
  port?: string
  scheme?: string
  status?: string
}

export const DEFAULT_SECURITY_ATTACK_FILTERS: SecurityAttackFilters = {
  window: '24h', severity: 'all', sensor: 'all',
}

const attackWindows = new Set(['1h', '6h', '24h', '7d'])
const attackSeverities = new Set(['critical', 'high', 'medium', 'low'])
const attackSensors = new Set(['suricata', 'fail2ban'])
const sensorIds = ['suricata', 'fail2ban', 'geoip'] as const
const sensorStatuses = new Set(['healthy', 'degraded', 'stale', 'unavailable', 'disabled'])
const privacyModes = new Set(['masked', 'hashed', 'full'])
const geoPrecisions = new Set(['city', 'region', 'country'])

function objectValue(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('Expected an object.')
  return value as Record<string, unknown>
}

function requiredString(value: unknown, label: string): string {
  if (typeof value !== 'string' || !value.trim()) throw new Error(t('{label} is missing.', { label }))
  return value.trim()
}

function optionalString(value: unknown): string | undefined {
  return typeof value === 'string' && value.trim() ? value.trim() : undefined
}

function timestamp(value: unknown, label: string): string {
  const text = requiredString(value, label)
  if (!Number.isFinite(Date.parse(text))) throw new Error(t('{label} is invalid.', { label }))
  return text
}

function count(value: unknown, label: string, minimum = 0): number {
  const parsed = typeof value === 'number' ? value : Number(value)
  if (!Number.isInteger(parsed) || parsed < minimum) throw new Error(t('{label} is invalid.', { label }))
  return parsed
}

function isCanonicalIpv4NetworkCidr(label: string): boolean {
  const match = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})\/(\d|[12]\d|3[01])$/.exec(label)
  if (!match) return false
  const octets = match.slice(1, 5).map(Number)
  if (octets.some((octet) => octet > 255)) return false
  const prefix = Number(match[5])
  const address = (((octets[0]! << 24) >>> 0) + (octets[1]! << 16) + (octets[2]! << 8) + octets[3]!) >>> 0
  const hostMask = prefix === 0 ? 0xffff_ffff : (2 ** (32 - prefix) - 1) >>> 0
  return (address & hostMask) === 0
}

function parseIpv6Bytes(address: string): number[] | null {
  // Fail closed for zones, brackets, IPvFuture and embedded-IPv4 forms. The producer
  // currently emits hashes; this parser is only a defensive boundary for future CIDRs.
  if (!/^[0-9a-f:]+$/i.test(address)) return null
  const compressed = address.includes('::')
  if (compressed && address.indexOf('::') !== address.lastIndexOf('::')) return null

  let groups: string[]
  if (compressed) {
    const [left = '', right = ''] = address.split('::')
    const leftGroups = left ? left.split(':') : []
    const rightGroups = right ? right.split(':') : []
    const omitted = 8 - leftGroups.length - rightGroups.length
    if (omitted < 1) return null
    groups = [...leftGroups, ...Array<string>(omitted).fill('0'), ...rightGroups]
  } else {
    groups = address.split(':')
    if (groups.length !== 8) return null
  }
  if (groups.length !== 8 || groups.some((group) => !/^[0-9a-f]{1,4}$/i.test(group))) return null

  const bytes: number[] = []
  for (const group of groups) {
    const word = Number.parseInt(group, 16)
    bytes.push(word >>> 8, word & 0xff)
  }
  return bytes
}

function isCanonicalIpv6NetworkCidr(label: string): boolean {
  const separator = label.lastIndexOf('/')
  if (separator <= 0) return false
  const address = label.slice(0, separator)
  const prefixText = label.slice(separator + 1)
  if (!/^(?:\d|[1-9]\d|1[01]\d|12[0-7])$/.test(prefixText)) return false
  const bytes = parseIpv6Bytes(address)
  if (!bytes) return false

  const prefix = Number(prefixText)
  const networkBytes = Math.floor(prefix / 8)
  const networkBitsInNextByte = prefix % 8
  if (networkBitsInNextByte > 0) {
    const hostMask = (1 << (8 - networkBitsInNextByte)) - 1
    if ((bytes[networkBytes]! & hostMask) !== 0) return false
  }
  const firstHostByte = networkBytes + (networkBitsInNextByte > 0 ? 1 : 0)
  return bytes.slice(firstHostByte).every((byte) => byte === 0)
}

function safeSourceIp(value: unknown, ipMode: SecurityAttackPrivacy['ipMode']): string {
  const label = requiredString(value, 'source_ip')
  if (ipMode === 'hashed') return /^src-[a-f0-9]{12,64}$/i.test(label) ? label : 'redacted'
  if (ipMode === 'masked') {
    return isCanonicalIpv4NetworkCidr(label) || isCanonicalIpv6NetworkCidr(label) ? label : 'redacted'
  }
  return 'redacted'
}

function parseSource(value: unknown): SecurityAttackObservation['source'] {
  const source = objectValue(value ?? {})
  const latitude = typeof source.latitude === 'number' ? source.latitude : Number(source.latitude)
  const longitude = typeof source.longitude === 'number' ? source.longitude : Number(source.longitude)
  const validCoordinates = Number.isFinite(latitude) && Number.isFinite(longitude)
    && latitude >= -90 && latitude <= 90 && longitude >= -180 && longitude <= 180
  const radius = typeof source.accuracy_radius_km === 'number'
    ? source.accuracy_radius_km : Number(source.accuracy_radius_km)
  return {
    countryCode: optionalString(source.country_code),
    country: optionalString(source.country),
    region: optionalString(source.region),
    city: optionalString(source.city),
    ...(validCoordinates ? { latitude, longitude } : {}),
    ...(Number.isFinite(radius) && radius >= 0 ? { accuracyRadiusKm: radius } : {}),
  }
}

function parseObservation(value: unknown, privacy: SecurityAttackPrivacy): SecurityAttackObservation {
  const item = objectValue(value)
  const sensor = requiredString(item.sensor, 'sensor')
  const severity = requiredString(item.severity, 'severity')
  const action = requiredString(item.action, 'action')
  if (!attackSensors.has(sensor)) throw new Error('Observation sensor is unsupported.')
  if (!attackSeverities.has(severity)) throw new Error('Observation severity is unsupported.')
  if (action !== 'observed' && action !== 'blocked') throw new Error('Observation action is unsupported.')
  const target = objectValue(item.target ?? {})
  return {
    id: requiredString(item.id, 'observation id'),
    observedAt: timestamp(item.observed_at, 'observed_at'),
    sensor: sensor as SecurityAttackSensor,
    severity: severity as SecurityAttackSeverity,
    category: requiredString(item.category, 'category'),
    action,
    sourceIp: safeSourceIp(item.source_ip, privacy.ipMode),
    source: parseSource(item.source),
    target: {
      service: optionalString(target.service),
      port: validPort(target.port),
      protocol: optionalString(target.protocol),
    },
    count: count(item.count, 'observation count', 1),
    evidence: requiredString(item.evidence, 'evidence'),
  }
}

function parsePrivacy(value: unknown): SecurityAttackPrivacy {
  const privacy = objectValue(value)
  const ipMode = requiredString(privacy.ip_mode, 'privacy.ip_mode')
  const geoPrecision = requiredString(privacy.geo_precision, 'privacy.geo_precision')
  if (!privacyModes.has(ipMode) || ipMode === 'full') throw new Error('Raw source-address display is not accepted.')
  if (!geoPrecisions.has(geoPrecision)) throw new Error('GeoIP precision is unsupported.')
  return {
    ipMode: ipMode as SecurityAttackPrivacy['ipMode'],
    geoPrecision: geoPrecision as SecurityAttackPrivacy['geoPrecision'],
    retentionHours: count(privacy.retention_hours, 'privacy.retention_hours', 1),
  }
}

function missingSensor(id: typeof sensorIds[number], message: string): SecurityAttackSensorHealth {
  return { id, status: 'unavailable', message }
}

function parseSensors(value: unknown): SecurityAttackSensorHealth[] {
  if (!Array.isArray(value)) throw new Error('sensors is invalid.')
  const parsed = new Map<string, SecurityAttackSensorHealth>()
  for (const entry of value) {
    const sensor = objectValue(entry)
    const id = requiredString(sensor.id, 'sensor id')
    const status = requiredString(sensor.status, 'sensor status')
    if (!sensorIds.includes(id as typeof sensorIds[number]) || !sensorStatuses.has(status)) continue
    parsed.set(id, {
      id: id as typeof sensorIds[number],
      status: status as SecurityAttackSensorHealth['status'],
      lastEventAt: optionalString(sensor.last_event_at),
      lastSuccessAt: optionalString(sensor.last_success_at),
      message: requiredString(sensor.message, 'sensor message'),
    })
  }
  return sensorIds.map((id) => parsed.get(id) ?? missingSensor(id, 'The producer did not report this sensor.'))
}

function unavailableAttackTelemetry(
  filters: SecurityAttackFilters,
  reason: string,
  storedEventCount: number | null = null,
): SecurityAttackTelemetry {
  return {
    sourceAvailable: false,
    generatedAt: null,
    window: filters.window,
    privacy: null,
    sensors: sensorIds.map((id) => missingSensor(id, reason)),
    summary: null,
    unavailableReason: reason,
    storedEventCount,
    attackEventCount: null,
    geolocatedEventCount: null,
    observations: [],
  }
}

function parseAttackMapPayload(value: unknown, filters: SecurityAttackFilters): SecurityAttackTelemetry {
  const envelope = objectValue(value)
  const payload = objectValue('data' in envelope ? envelope.data : envelope)
  const window = requiredString(payload.window, 'window')
  if (!attackWindows.has(window)) throw new Error('window is unsupported.')
  const summary = objectValue(payload.summary)
  const privacy = parsePrivacy(payload.privacy)
  const observations = Array.isArray(payload.observations)
    ? payload.observations.map((observation) => parseObservation(observation, privacy)) : []
  const telemetry: SecurityAttackTelemetry = {
    sourceAvailable: true,
    generatedAt: timestamp(payload.generated_at, 'generated_at'),
    window: window as SecurityAttackWindow,
    privacy,
    sensors: parseSensors(payload.sensors),
    summary: {
      totalEvents: count(summary.total_events, 'summary.total_events'),
      geolocatedEvents: count(summary.geolocated_events, 'summary.geolocated_events'),
      unlocatedEvents: count(summary.unlocated_events, 'summary.unlocated_events'),
      uniqueSources: count(summary.unique_sources, 'summary.unique_sources'),
    },
    storedEventCount: null,
    attackEventCount: count(summary.total_events, 'summary.total_events'),
    geolocatedEventCount: count(summary.geolocated_events, 'summary.geolocated_events'),
    observations,
  }
  if (telemetry.window !== filters.window) throw new Error('The producer returned a different time window.')
  return telemetry
}

function numeric(value: unknown): number {
  const number = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(number) ? number : 0
}

function validPort(value: unknown): number | undefined {
  const port = Math.round(numeric(value))
  return port >= 1 && port <= 65_535 ? port : undefined
}

function localizedTitle(item: AppGridItem): string {
  const title = item.title ?? {}
  return title.en_us || title.en_US || Object.values(title).find(Boolean) || item.name || t('Application')
}

function unwrap<T>(result: PromiseSettledResult<T>, label: string, warnings: string[], fallback: T): T {
  if (result.status === 'fulfilled') return result.value
  if (result.reason instanceof ApiError && result.reason.status === 401) throw result.reason
  warnings.push(t('{label} is temporarily unavailable.', { label }))
  return fallback
}

function sambaState(result: PromiseSettledResult<unknown>, warnings: string[]): boolean | undefined {
  if (result.status === 'fulfilled') return true
  if (result.reason instanceof ApiError && result.reason.status === 401) throw result.reason
  const message = result.reason instanceof ApiError
    && result.reason.payload && typeof result.reason.payload === 'object' && 'message' in result.reason.payload
    ? String(result.reason.payload.message) : ''
  if (/not running/i.test(message)) return false
  warnings.push(t('SMB runtime status is temporarily unavailable.'))
  return undefined
}

export class LiveSecurityService {
  async getAttackMap(filters: SecurityAttackFilters = DEFAULT_SECURITY_ATTACK_FILTERS): Promise<SecurityAttackTelemetry> {
    const query = new URLSearchParams({
      window: filters.window,
      severity: filters.severity,
      sensor: filters.sensor,
      limit: '500',
    })
    const response = await apiRequest<unknown>(`/v1/security/attack-map?${query.toString()}`)
    return parseAttackMapPayload(response, filters)
  }

  async getSnapshot(filters: SecurityAttackFilters = DEFAULT_SECURITY_ATTACK_FILTERS): Promise<SecuritySnapshot> {
    const results = await Promise.allSettled([
      apiRequest<ApiEnvelope<UserPayload>>('/v1/users/current'),
      apiRequest<ApiEnvelope<VersionPayload>>('/v1/sys/version'),
      apiRequest<ApiEnvelope<HardwarePayload>>('/v1/sys/hardware'),
      apiRequest<ApiEnvelope<UtilizationPayload>>('/v1/sys/utilization'),
      apiRequest<StoredEvent[]>('/v2/users/events'),
      apiRequest<ApiEnvelope<SharePayload[]>>('/v1/samba/shares'),
      apiRequest('/v1/samba/shares/status'),
      apiRequest<ApiEnvelope<string | number>>('/v1/gateway/port'),
      apiRequest<{ data?: AppGridItem[] }>('/v2/app_management/web/appgrid'),
      this.getAttackMap(filters),
    ] as const)
    const availability: SecuritySnapshot['availability'] = {
      identity: results[0].status === 'fulfilled',
      version: results[1].status === 'fulfilled',
      hardware: results[2].status === 'fulfilled',
      diskHealth: results[3].status === 'fulfilled',
      eventStore: results[4].status === 'fulfilled',
      events: results[9].status === 'fulfilled',
      shares: results[5].status === 'fulfilled',
      sambaRuntime: results[6].status === 'fulfilled'
        || results[6].status === 'rejected' && results[6].reason instanceof ApiError
          && /not running/i.test(String(results[6].reason.message)),
      gateway: results[7].status === 'fulfilled',
      applications: results[8].status === 'fulfilled',
    }
    const warnings: string[] = []
    const user = unwrap(results[0], t('User identity'), warnings, { data: {} }).data
    const version = unwrap(results[1], t('Version posture'), warnings, { data: {} }).data
    const hardware = unwrap(results[2], t('Hardware identity'), warnings, { data: {} }).data
    const utilization = unwrap(results[3], t('Disk-health status'), warnings, { data: {} }).data
    const storedEvents = unwrap(results[4], t('Generic stored events'), warnings, [])
    const shares = unwrap(results[5], t('SMB share configuration'), warnings, { data: [] }).data ?? []
    const sambaRunning = sambaState(results[6], warnings)
    const gatewayPort = validPort(unwrap(results[7], t('Gateway ingress'), warnings, { data: 0 }).data)
    const apps = unwrap(results[8], t('Application service declarations'), warnings, { data: [] }).data ?? []

    let attackTelemetry: SecurityAttackTelemetry
    if (results[9].status === 'fulfilled') {
      attackTelemetry = { ...results[9].value, storedEventCount: availability.eventStore ? storedEvents.length : null }
    } else {
      if (results[9].reason instanceof ApiError && results[9].reason.status === 401) throw results[9].reason
      const reason = results[9].reason instanceof ApiError && results[9].reason.status === 404
        ? t('The IDS/Fail2Ban GeoIP producer is not installed or enabled.')
        : results[9].reason instanceof ApiError && results[9].reason.status === 503
          ? t('The security telemetry producer is temporarily unavailable.')
          : results[9].reason instanceof Error && results[9].reason.message
            ? t('Security telemetry was rejected: {message}', { message: results[9].reason.message })
            : t('Security telemetry is temporarily unavailable.')
      warnings.push(reason)
      attackTelemetry = unavailableAttackTelemetry(
        filters,
        reason,
        availability.eventStore ? storedEvents.length : null,
      )
      availability.events = false
    }

    // `/v2/users/events` currently persists local-storage notifications only. It is not a
    // security-event or IDS contract, so none of its records may be presented as attacks.
    const events: SecurityEvent[] = attackTelemetry.observations.slice(0, 12).map((observation) => ({
      id: observation.id,
      title: `${observation.action === 'blocked' ? t('Blocked') : t('Observed')} ${observation.category}`,
      message: `${observation.sourceIp} · ${observation.evidence}`,
      severity: observation.severity === 'critical' || observation.severity === 'high'
        ? 'critical' : observation.severity === 'medium' ? 'warning' : 'info',
      source: observation.sensor === 'suricata' ? 'Suricata IDS' : 'Fail2Ban',
      timestamp: observation.observedAt,
    }))
    const anonymousShareCount = shares.filter((share) => share.anonymous === true).length
    const services: SecurityServiceObservation[] = []
    if (gatewayPort) services.push({
      id: 'gateway', name: t('6DAiNAS-OS Gateway'), port: gatewayPort,
      protocol: 'HTTP', state: 'running', source: 'gateway',
    })
    for (const app of apps) {
      const port = validPort(app.port)
      if (!port || !app.name) continue
      services.push({
        id: `${app.name}-${port}`, name: localizedTitle(app), port,
        protocol: app.scheme === 'https' ? 'HTTPS' : 'HTTP', state: app.status || 'unknown', source: 'application',
      })
    }
    const uniqueServices = [...new Map(services.map((service) => [`${service.port}-${service.protocol}`, service])).values()]
      .sort((left, right) => left.port - right.port)

    const controls: SecurityControl[] = [
      {
        id: 'authenticated-session', label: t('Authenticated gateway session'),
        description: t('The current page is operating inside an authenticated local gateway session.'),
        state: availability.identity && (user.username || user.nickname) ? 'pass' : 'unavailable',
        evidence: !availability.identity ? t('User identity could not be loaded.')
          : user.role ? t('Current role: {role}', { role: user.role }) : t('User identity metadata is limited.'),
      },
      {
        id: 'system-version', label: t('System update posture'),
        description: t('Checks the current OS release metadata for an available update.'),
        state: version.need_update === undefined ? 'unavailable' : version.need_update ? 'warning' : 'pass',
        evidence: version.current_version
          ? version.need_update ? t('{version} reports an available update.', { version: version.current_version }) : t('{version} reports no pending update.', { version: version.current_version })
          : t('Version state was not reported.'),
      },
      {
        id: 'disk-health', label: t('System disk health'),
        description: t('Uses the current system-disk health signal exposed by the core service.'),
        state: utilization.sys_disk?.health === undefined ? 'unavailable' : utilization.sys_disk.health ? 'pass' : 'warning',
        evidence: utilization.sys_disk?.health === undefined ? t('Disk health was not reported.')
          : utilization.sys_disk.health ? t('The current health signal is healthy.') : t('The current health signal requires attention.'),
      },
      {
        id: 'anonymous-smb', label: t('Anonymous SMB access'),
        description: t('Counts share configurations that permit anonymous access without exposing their filesystem paths.'),
        state: !availability.shares ? 'unavailable' : anonymousShareCount > 0 ? 'warning' : 'pass',
        evidence: !availability.shares ? t('SMB share configuration could not be loaded.') : anonymousShareCount
          ? `${anonymousShareCount === 1 ? t('1 anonymous share configuration.') : t('{count} anonymous share configurations.', { count: anonymousShareCount })} ${sambaRunning === true ? t('SMB is running.') : sambaRunning === false ? t('SMB is stopped.') : t('The state of SMB is unknown.')}`
          : t('No anonymous share configurations were observed.'),
      },
      {
        id: 'browser-token', label: t('Browser token compatibility mode'),
        description: t('The current backend returns bearer and refresh tokens to browser storage for UI 1.x compatibility.'),
        state: 'warning', evidence: t('HttpOnly, SameSite gateway sessions are recommended before general availability.'),
      },
      {
        id: 'firewall-telemetry', label: t('Firewall telemetry'),
        description: t('Declared application ports do not prove LAN or WAN firewall exposure.'),
        state: 'unavailable', evidence: t('No supported firewall-rules or packet-filter telemetry API exists.'),
      },
      {
        id: 'intrusion-prevention', label: t('Intrusion prevention telemetry'),
        description: t('Reads Suricata and Fail2Ban observations from the authenticated local producer; GeoIP is approximate.'),
        state: !attackTelemetry.sourceAvailable ? 'unavailable'
          : attackTelemetry.sensors.some((sensor) => ['degraded', 'stale', 'unavailable', 'disabled'].includes(sensor.status))
            ? 'warning' : 'pass',
        evidence: !attackTelemetry.sourceAvailable
          ? attackTelemetry.unavailableReason ?? t('The producer did not return trusted security telemetry.')
          : attackTelemetry.sensors.map((sensor) => `${sensor.id}: ${sensor.status}`).join(' · '),
      },
    ]

    const scoreInputsAvailable = availability.version && availability.diskHealth
      && availability.shares && availability.sambaRuntime
    const sharePenalty = anonymousShareCount * (sambaRunning === true ? 10 : 3)
    const score = scoreInputsAvailable ? Math.max(0, 100
      - (version.need_update ? 15 : 0)
      - (utilization.sys_disk?.health === false ? 25 : 0)
      - Math.min(30, sharePenalty)
      - 8) : null

    return {
      source: 'live-observation', refreshedAt: new Date().toISOString(), warnings, score,
      posture: score === null ? 'Unavailable' : score >= 90 ? 'Guarded' : score >= 70 ? 'Review' : 'At risk', controls, events,
      attackTelemetry,
      services: uniqueServices, userName: user.nickname || user.username || t('Administrator'),
      userRole: user.role || t('Not reported'), version: version.current_version || t('Unknown'),
      architecture: hardware.arch || t('Unknown'), updateAvailable: version.need_update,
      systemDiskHealthy: utilization.sys_disk?.health, anonymousShareCount, sambaRunning,
      observableControlCount: controls.filter((control) => control.state !== 'unavailable').length,
      unavailableControlCount: controls.filter((control) => control.state === 'unavailable').length, availability,
    }
  }
}

export const securityService = new LiveSecurityService()
