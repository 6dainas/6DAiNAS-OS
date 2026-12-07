import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import SecurityPage from './SecurityPage.vue'

vi.mock('@/composables/use-security', async () => {
  const { ref } = await import('vue')
  return {
    useSecurity: () => ({
      snapshot: ref({
        source: 'live-observation', refreshedAt: new Date().toISOString(), warnings: [], score: 82, posture: 'Review',
        availability: { identity: true, version: true, hardware: true, diskHealth: true, eventStore: true, events: true, shares: true, sambaRuntime: true, gateway: true, applications: true },
        userName: 'Administrator', userRole: 'admin', version: '2.0.0', architecture: 'amd64',
        updateAvailable: false, systemDiskHealthy: true, anonymousShareCount: 1, sambaRunning: false,
        observableControlCount: 2, unavailableControlCount: 1,
        attackTelemetry: {
          sourceAvailable: true, generatedAt: new Date().toISOString(), window: '24h',
          privacy: { ipMode: 'hashed', geoPrecision: 'city', retentionHours: 168 },
          sensors: [
            { id: 'suricata', status: 'healthy', message: 'EVE feed active.' },
            { id: 'fail2ban', status: 'healthy', message: 'Jails active.' },
            { id: 'geoip', status: 'healthy', message: 'Local database loaded.' },
          ],
          summary: { totalEvents: 3, geolocatedEvents: 3, unlocatedEvents: 0, uniqueSources: 1 },
          storedEventCount: 0, attackEventCount: 3, geolocatedEventCount: 3,
          observations: [{
            id: 'ids-1', observedAt: new Date().toISOString(), sensor: 'suricata', severity: 'high', category: 'SSH scan',
            action: 'observed', sourceIp: 'src-a1b2c3d4e5f6', source: { country: 'Exampleland', latitude: 12.5, longitude: 77.5 },
            target: { service: 'ssh', port: 22, protocol: 'tcp' }, count: 3, evidence: 'Suricata signature 2001219.',
          }],
        },
        controls: [
          { id: 'session', label: 'Authenticated session', description: 'Signed-in local session.', state: 'pass', evidence: 'Current role: admin' },
          { id: 'firewall', label: 'Firewall telemetry', description: 'No firewall observation API.', state: 'unavailable', evidence: 'Unavailable.' },
        ],
        events: [{ id: 'ids-1', title: 'Observed SSH scan', message: 'src-a1b2c3d4e5f6 · Suricata signature 2001219.', severity: 'critical', source: 'Suricata IDS', timestamp: new Date().toISOString() }],
        services: [{ id: 'media', name: 'Media Vault', port: 8096, protocol: 'HTTP', state: 'running', source: 'application' }],
      }),
      loading: ref(false), refreshing: ref(false), error: ref('Background refresh unavailable.'), refreshSecurity: vi.fn(),
      attackFilters: ref({ window: '24h', severity: 'all', sensor: 'all' }), setSecurityAttackFilters: vi.fn(),
      startSecurityPolling: vi.fn(), stopSecurityPolling: vi.fn(),
    }),
  }
})

describe('SecurityPage', () => {
  it('states the evidence boundary and gates unsupported security operations', () => {
    const wrapper = mount(SecurityPage)

    expect(wrapper.text()).toContain('OBSERVATION MODE')
    expect(wrapper.text()).toContain('not attribution, a firewall audit or a penetration test')
    expect(wrapper.text()).toContain('Not firewall-verified exposure')
    expect(wrapper.text()).toContain('Cyber Attack Map')
    expect(wrapper.text()).toContain('Suricata IDS')
    expect(wrapper.text()).toContain('Privacy protected')
    expect(wrapper.text()).toContain('Suricata signature 2001219')
    expect(wrapper.text()).toContain('3')
    expect(wrapper.text()).toContain('Unverified')
    expect(wrapper.findAll('.security-action-grid button')).toHaveLength(4)
    expect(wrapper.findAll('.security-action-grid button').every((button) => button.attributes('disabled') !== undefined)).toBe(true)
  })

  it('filters controls and services using the shared header query', () => {
    const wrapper = mount(SecurityPage, { props: { searchQuery: '8096' } })

    expect(wrapper.text()).not.toContain('Authenticated session')
    expect(wrapper.text()).toContain('Media Vault')
  })

  it('does not force supporting security cards to match the controls card height', () => {
    const wrapper = mount(SecurityPage)

    expect(wrapper.get('.security-top-grid').classes()).toContain('security-top-grid')
    expect(wrapper.find('.security-score-card').exists()).toBe(true)
    expect(wrapper.find('.security-events-card').exists()).toBe(true)
  })

  it('keeps the last successful snapshot visible when a background refresh fails', () => {
    const wrapper = mount(SecurityPage)

    expect(wrapper.get('.security-refresh-error').attributes('role')).toBe('alert')
    expect(wrapper.get('.security-refresh-error').text()).toContain('Latest refresh failed:')
    expect(wrapper.get('.security-refresh-error').text()).toContain('Background refresh unavailable.')
    expect(wrapper.get('.security-refresh-error').text()).toContain('Showing the last successful snapshot')
    expect(wrapper.text()).toContain('Cyber Attack Map')
    expect(wrapper.text()).toContain('Suricata signature 2001219')
  })
})
