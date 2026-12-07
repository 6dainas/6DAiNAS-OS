import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number, public payload?: unknown) { super(message) }
  },
}))

import { ApiError } from './http'
import { LiveSecurityService } from './security'

describe('LiveSecurityService', () => {
  beforeEach(() => {
    apiRequestMock.mockReset()
    apiRequestMock.mockImplementation((path: string) => {
      if (path.startsWith('/v1/security/attack-map?')) {
        const now = new Date().toISOString()
        return Promise.resolve({ data: {
          generated_at: now,
          window: '24h',
          privacy: { ip_mode: 'hashed', geo_precision: 'city', retention_hours: 168 },
          sensors: [
            { id: 'suricata', status: 'healthy', last_success_at: now, message: 'EVE feed active.' },
            { id: 'fail2ban', status: 'disabled', last_success_at: now, message: 'No enabled jails.' },
            { id: 'geoip', status: 'healthy', last_success_at: now, message: 'Local database loaded.' },
          ],
          summary: { total_events: 3, geolocated_events: 3, unlocated_events: 0, unique_sources: 1 },
          observations: [{
            id: 'ids-1', observed_at: now, sensor: 'suricata', severity: 'high', category: 'SSH scan',
            action: 'observed', source_ip: 'src-a1b2c3d4e5f6',
            source: { country_code: 'EX', country: 'Exampleland', city: 'Example City', latitude: 12.5, longitude: 77.5, accuracy_radius_km: 25 },
            target: { service: 'ssh', port: 22, protocol: 'tcp' }, count: 3, evidence: 'Suricata signature 2001219.',
          }],
        } })
      }
      const responses: Record<string, unknown> = {
        '/v1/users/current': { data: { username: 'admin', role: 'administrator' } },
        '/v1/sys/version': { data: { current_version: '2.0.0', need_update: false } },
        '/v1/sys/hardware': { data: { arch: 'amd64' } },
        '/v1/sys/utilization': { data: { sys_disk: { health: true } } },
        '/v2/users/events': [{
          uuid: 'login-event', source_id: 'user-service', name: 'security:login-failed', timestamp: 1_786_500_000_000,
          properties: '{"message":"A local login failed.","geo":{"latitude":51.5,"longitude":-0.1}}',
        }, { uuid: 'storage-event', source_id: 'storage', name: 'disk:mounted', properties: '{}' }],
        '/v1/samba/shares': { data: [{ id: 1, anonymous: true, path: '/secret/share' }] },
        '/v1/gateway/port': { data: '80' },
        '/v2/app_management/web/appgrid': { data: [{ name: 'media', title: { en_us: 'Media Vault' }, status: 'running', port: '8096' }] },
      }
      if (path === '/v1/samba/shares/status') {
        return Promise.reject(new ApiError('Service is not running', 500, { message: 'Service is not running' }))
      }
      return Promise.resolve(responses[path])
    })
  })

  it('builds an evidence-limited posture without leaking share paths', async () => {
    const snapshot = await new LiveSecurityService().getSnapshot()

    expect(snapshot.userName).toBe('admin')
    expect(snapshot.sambaRunning).toBe(false)
    expect(snapshot.anonymousShareCount).toBe(1)
    expect(snapshot.controls).toEqual(expect.arrayContaining([
      expect.objectContaining({ id: 'anonymous-smb', state: 'warning' }),
      expect.objectContaining({ id: 'firewall-telemetry', state: 'unavailable' }),
      expect.objectContaining({ id: 'intrusion-prevention', state: 'warning', evidence: expect.stringContaining('fail2ban: disabled') }),
    ]))
    expect(snapshot.attackTelemetry).toEqual(expect.objectContaining({
      sourceAvailable: true,
      storedEventCount: 2,
      attackEventCount: 3,
      geolocatedEventCount: 3,
      summary: { totalEvents: 3, geolocatedEvents: 3, unlocatedEvents: 0, uniqueSources: 1 },
    }))
    expect(snapshot.attackTelemetry.observations).toEqual([
      expect.objectContaining({ id: 'ids-1', sourceIp: 'src-a1b2c3d4e5f6', count: 3 }),
    ])
    expect(snapshot.events).toEqual([
      expect.objectContaining({ id: 'ids-1', source: 'Suricata IDS', severity: 'critical' }),
    ])
    expect(snapshot.availability.eventStore).toBe(true)
    expect(snapshot.availability.events).toBe(true)
    expect(snapshot.score).toBe(89)
    expect(JSON.stringify(snapshot)).not.toContain('/secret/share')
  })

  it('labels application ports as observations rather than firewall rules', async () => {
    const snapshot = await new LiveSecurityService().getSnapshot()

    expect(snapshot.services).toEqual(expect.arrayContaining([
      expect.objectContaining({ name: 'Media Vault', port: 8096, source: 'application' }),
    ]))
    expect(snapshot.controls.find((control) => control.id === 'firewall-telemetry')?.evidence)
      .toContain('No supported firewall-rules')
  })

  it('withholds posture and pass claims when every evidence source fails', async () => {
    apiRequestMock.mockRejectedValue(new Error('upstream unavailable'))

    const snapshot = await new LiveSecurityService().getSnapshot()

    expect(snapshot.score).toBeNull()
    expect(snapshot.posture).toBe('Unavailable')
    expect(snapshot.availability).toEqual({
      identity: false, version: false, hardware: false, diskHealth: false, eventStore: false, events: false,
      shares: false, sambaRuntime: false, gateway: false, applications: false,
    })
    expect(snapshot.attackTelemetry.sourceAvailable).toBe(false)
    expect(snapshot.attackTelemetry.storedEventCount).toBeNull()
    expect(snapshot.attackTelemetry.summary).toBeNull()
    expect(snapshot.attackTelemetry.attackEventCount).toBeNull()
    expect(snapshot.controls.find((control) => control.id === 'authenticated-session')?.state).toBe('unavailable')
    expect(snapshot.controls.find((control) => control.id === 'anonymous-smb')?.state).toBe('unavailable')
  })

  it('sends bounded filters and accepts only canonical non-host CIDRs in masked mode', async () => {
    apiRequestMock.mockImplementationOnce(() => Promise.resolve({ data: {
      generated_at: new Date().toISOString(), window: '7d',
      privacy: { ip_mode: 'masked', geo_precision: 'region', retention_hours: 168 },
      sensors: [
        { id: 'suricata', status: 'healthy', message: 'Active.' },
        { id: 'fail2ban', status: 'healthy', message: 'Active.' },
        { id: 'geoip', status: 'healthy', message: 'Active.' },
      ],
      summary: { total_events: 8, geolocated_events: 8, unlocated_events: 0, unique_sources: 8 },
      observations: [
        { id: 'raw-ip', source_ip: '203.0.113.42' },
        { id: 'host-v4', source_ip: '203.0.113.42/32' },
        { id: 'noncanonical-v4', source_ip: '203.0.113.42/24' },
        { id: 'host-v6', source_ip: '2001:db8::1/128' },
        { id: 'host-bits-v6', source_ip: '2001:db8::dead:beef/64' },
        { id: 'ipvfuture', source_ip: '[v1.example]/64' },
        { id: 'masked-v4', source_ip: '203.0.113.0/24' },
        { id: 'masked-v6', source_ip: '2001:db8::/64' },
      ].map((entry) => ({
        ...entry, observed_at: new Date().toISOString(), sensor: 'fail2ban', severity: 'medium', category: 'Login failures',
        action: 'blocked', source: { latitude: 10, longitude: 20 }, target: {}, count: 1, evidence: 'sshd jail ban',
      })),
    } }))

    const telemetry = await new LiveSecurityService().getAttackMap({ window: '7d', severity: 'high', sensor: 'fail2ban' })

    expect(apiRequestMock).toHaveBeenCalledWith('/v1/security/attack-map?window=7d&severity=high&sensor=fail2ban&limit=500')
    expect(telemetry.observations.map((observation) => observation.sourceIp)).toEqual([
      'redacted', 'redacted', 'redacted', 'redacted', 'redacted', 'redacted',
      '203.0.113.0/24', '2001:db8::/64',
    ])
  })

  it('accepts only producer-format HMAC labels in hashed mode', async () => {
    apiRequestMock.mockImplementationOnce(() => Promise.resolve({ data: {
      generated_at: new Date().toISOString(), window: '1h',
      privacy: { ip_mode: 'hashed', geo_precision: 'country', retention_hours: 24 },
      sensors: [
        { id: 'suricata', status: 'healthy', message: 'Active.' },
        { id: 'fail2ban', status: 'healthy', message: 'Active.' },
        { id: 'geoip', status: 'healthy', message: 'Active.' },
      ],
      summary: { total_events: 3, geolocated_events: 0, unlocated_events: 3, unique_sources: 3 },
      observations: [
        { id: 'valid', source_ip: 'src-a1b2c3d4e5f6' },
        { id: 'too-short', source_ip: 'src-a1b2' },
        { id: 'arbitrary', source_ip: 'anonymous-source' },
      ].map((entry) => ({
        ...entry, observed_at: new Date().toISOString(), sensor: 'suricata', severity: 'low', category: 'Protocol anomaly',
        action: 'observed', source: {}, target: {}, count: 1, evidence: 'IDS observation',
      })),
    } }))

    const telemetry = await new LiveSecurityService().getAttackMap({ window: '1h', severity: 'all', sensor: 'all' })

    expect(telemetry.observations.map((observation) => observation.sourceIp))
      .toEqual(['src-a1b2c3d4e5f6', 'redacted', 'redacted'])
  })
})
