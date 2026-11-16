export type SecurityControlState = 'pass' | 'warning' | 'unavailable'
export type SecurityEventSeverity = 'critical' | 'warning' | 'info'
export type SecurityAttackWindow = '1h' | '6h' | '24h' | '7d'
export type SecurityAttackSeverity = 'critical' | 'high' | 'medium' | 'low'
export type SecurityAttackSeverityFilter = 'all' | SecurityAttackSeverity
export type SecurityAttackSensor = 'suricata' | 'fail2ban'
export type SecurityAttackSensorFilter = 'all' | SecurityAttackSensor
export type SecuritySensorId = SecurityAttackSensor | 'geoip'
export type SecuritySensorStatus = 'healthy' | 'degraded' | 'stale' | 'unavailable' | 'disabled'

export interface SecurityAttackFilters {
  window: SecurityAttackWindow
  severity: SecurityAttackSeverityFilter
  sensor: SecurityAttackSensorFilter
}

export interface SecurityAttackPrivacy {
  ipMode: 'masked' | 'hashed' | 'full'
  geoPrecision: 'city' | 'region' | 'country'
  retentionHours: number
}

export interface SecurityAttackSensorHealth {
  id: SecuritySensorId
  status: SecuritySensorStatus
  lastEventAt?: string
  lastSuccessAt?: string
  message: string
}

export interface SecurityAttackSourceLocation {
  countryCode?: string
  country?: string
  region?: string
  city?: string
  latitude?: number
  longitude?: number
  accuracyRadiusKm?: number
}

export interface SecurityAttackTarget {
  service?: string
  port?: number
  protocol?: string
}

export interface SecurityAttackObservation {
  id: string
  observedAt: string
  sensor: SecurityAttackSensor
  severity: SecurityAttackSeverity
  category: string
  action: 'observed' | 'blocked'
  /** Always a producer-issued privacy label (normally an HMAC `src-…` token). Raw addresses are not accepted. */
  sourceIp: string
  source: SecurityAttackSourceLocation
  target: SecurityAttackTarget
  count: number
  evidence: string
}

export interface SecurityAttackSummary {
  totalEvents: number
  geolocatedEvents: number
  unlocatedEvents: number
  uniqueSources: number
}

export interface SecurityControl {
  id: string
  label: string
  description: string
  state: SecurityControlState
  evidence: string
}

export interface SecurityEvent {
  id: string
  title: string
  message: string
  severity: SecurityEventSeverity
  source: string
  timestamp: string
}

export interface SecurityAttackTelemetry {
  sourceAvailable: boolean
  generatedAt: string | null
  window: SecurityAttackWindow
  privacy: SecurityAttackPrivacy | null
  sensors: SecurityAttackSensorHealth[]
  summary: SecurityAttackSummary | null
  unavailableReason?: string
  storedEventCount: number | null
  attackEventCount: number | null
  geolocatedEventCount: number | null
  observations: SecurityAttackObservation[]
}

export interface SecurityServiceObservation {
  id: string
  name: string
  port: number
  protocol: string
  state: string
  source: 'gateway' | 'application'
}

export interface SecuritySnapshot {
  source: 'live-observation'
  refreshedAt: string
  warnings: string[]
  score: number | null
  posture: 'Guarded' | 'Review' | 'At risk' | 'Unavailable'
  controls: SecurityControl[]
  events: SecurityEvent[]
  attackTelemetry: SecurityAttackTelemetry
  services: SecurityServiceObservation[]
  userName: string
  userRole: string
  version: string
  architecture: string
  updateAvailable?: boolean
  systemDiskHealthy?: boolean
  anonymousShareCount: number
  sambaRunning?: boolean
  observableControlCount: number
  unavailableControlCount: number
  availability: {
    identity: boolean
    version: boolean
    hardware: boolean
    diskHealth: boolean
    eventStore: boolean
    events: boolean
    shares: boolean
    sambaRuntime: boolean
    gateway: boolean
    applications: boolean
  }
}
