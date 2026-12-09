import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import SecurityAttackMap from './SecurityAttackMap.vue'
import type { SecurityAttackFilters, SecurityAttackTelemetry } from '@/types/security'

const filters: SecurityAttackFilters = { window: '24h', severity: 'all', sensor: 'all' }

function unavailableTelemetry(): SecurityAttackTelemetry {
  return {
    sourceAvailable: false,
    generatedAt: null,
    window: '24h',
    privacy: null,
    sensors: [
      { id: 'suricata', status: 'unavailable', message: 'Not installed.' },
      { id: 'fail2ban', status: 'unavailable', message: 'Not installed.' },
      { id: 'geoip', status: 'unavailable', message: 'Not installed.' },
    ],
    summary: null,
    unavailableReason: 'The trusted producer is unavailable.',
    storedEventCount: 14,
    attackEventCount: null,
    geolocatedEventCount: null,
    observations: [],
  }
}

function populatedTelemetry(): SecurityAttackTelemetry {
  const now = new Date().toISOString()
  return {
    sourceAvailable: true,
    generatedAt: now,
    window: '24h',
    privacy: { ipMode: 'hashed', geoPrecision: 'city', retentionHours: 168 },
    sensors: [
      { id: 'suricata', status: 'healthy', lastSuccessAt: now, message: 'EVE feed active.' },
      { id: 'fail2ban', status: 'degraded', lastSuccessAt: now, message: 'One jail inactive.' },
      { id: 'geoip', status: 'healthy', lastSuccessAt: now, message: 'Local database loaded.' },
    ],
    summary: { totalEvents: 8, geolocatedEvents: 7, unlocatedEvents: 1, uniqueSources: 3 },
    storedEventCount: 2,
    attackEventCount: 8,
    geolocatedEventCount: 7,
    observations: [
      {
        id: 'suricata-1', observedAt: now, sensor: 'suricata', severity: 'critical', category: 'SSH scan',
        action: 'observed', sourceIp: 'src-a1b2c3d4e5f6', source: { country: 'Exampleland', city: 'Example City', latitude: 12.5, longitude: 77.5, accuracyRadiusKm: 25 },
        target: { service: 'ssh', port: 22, protocol: 'tcp' }, count: 5, evidence: 'Suricata signature 2001219.',
      },
      {
        id: 'fail2ban-1', observedAt: now, sensor: 'fail2ban', severity: 'high', category: 'Repeated login failure',
        action: 'blocked', sourceIp: 'src-b1c2d3e4f5a6', source: { country: 'Exampleland', city: 'Example City', latitude: 12.5, longitude: 77.5, accuracyRadiusKm: 25 },
        target: { service: 'sshd', port: 22, protocol: 'tcp' }, count: 2, evidence: 'Fail2Ban sshd jail ban.',
      },
      {
        id: 'suricata-2', observedAt: now, sensor: 'suricata', severity: 'low', category: 'Protocol anomaly',
        action: 'observed', sourceIp: 'src-c1d2e3f4a5b6', source: {}, target: {}, count: 1, evidence: 'No GeoIP match.',
      },
    ],
  }
}

describe('SecurityAttackMap', () => {
  it('preserves a truthful unavailable fallback without plotting generic events', () => {
    const wrapper = mount(SecurityAttackMap, { props: { telemetry: unavailableTelemetry(), filters } })

    expect(wrapper.get('.cyber-map-feed-state').text()).toBe('■ Unavailable')
    expect(wrapper.text()).toContain('Trusted geo-security telemetry unavailable')
    expect(wrapper.text()).toContain('Generic notification events are never plotted')
    expect(wrapper.findAll('.cyber-map-marker')).toHaveLength(0)
    expect(wrapper.get('.cyber-map-plot').attributes('role')).toBe('region')
  })

  it('renders sensor health, privacy, aggregated markers and an accessible event alternative', async () => {
    const wrapper = mount(SecurityAttackMap, { props: { telemetry: populatedTelemetry(), filters } })

    expect(wrapper.text()).toContain('Suricata IDS')
    expect(wrapper.text()).toContain('Fail2Ban')
    expect(wrapper.text()).toContain('GeoIP enrichment')
    expect(wrapper.text()).toContain('source addresses are hashed')
    expect(wrapper.text()).toContain('approximate remote-source signal, not proof of an attack')
    expect(wrapper.text()).toContain('Mapped remote observations')
    expect(wrapper.text()).toContain('Pseudonymous source groups')
    expect(wrapper.get('#cyber-attack-map-title').text()).toBe('Attack map')
    expect(wrapper.get('#cyber-map-event-list-title').text()).toBe('Sources')
    expect(wrapper.findAll('.attack-table thead th').map((cell) => cell.text())).toEqual(['Source', 'Signature', 'Severity', 'Hits', 'Action'])
    const attributionLinks = wrapper.findAll('.cyber-map-attribution a')
    expect(attributionLinks[0]!.text()).toBe('Natural Earth 1:50m')
    expect(attributionLinks[0]!.attributes()).toMatchObject({ href: 'https://www.naturalearthdata.com', target: '_blank', rel: 'noopener noreferrer' })
    expect(attributionLinks[1]!.text()).toBe('IP Geolocation by DB-IP')
    expect(attributionLinks[1]!.attributes()).toMatchObject({ href: 'https://db-ip.com', target: '_blank', rel: 'noopener noreferrer' })
    const basemap = wrapper.get('[data-map-source="Natural Earth 1:50m"]')
    expect(basemap.attributes('viewBox')).toBe('0 0 360 180')
    expect(basemap.get('.cyber-map-land').attributes('href')).toMatch(/natural-earth-50m\.svg/)
    expect(wrapper.find('.continents').exists()).toBe(false)
    expect(wrapper.findAll('.cyber-map-marker')).toHaveLength(1)
    expect(wrapper.get('.cyber-map-marker').attributes('aria-label'))
      .toBe('7 observations near Example City, Exampleland, highest severity critical')
    expect(wrapper.get('.cyber-map-marker').attributes('style')).toContain('left: 71.5278%')
    expect(wrapper.get('.cyber-map-marker').attributes('style')).toContain('top: 43.0556%')
    expect(wrapper.findAll('.cyber-map-event-alternative tbody tr')).toHaveLength(3)
    // what Fail2Ban did is shown; the page offers no Block of its own
    expect(wrapper.findAll('.attack-table tbody td[data-label="Action"]').every((cell) => ['✓ Blocked', 'Observed'].includes(cell.text()))).toBe(true)
    expect(wrapper.findAll('.attack-table button').every((button) => button.classes().includes('attack-source'))).toBe(true)

    await wrapper.get('.cyber-map-event-alternative tbody tr button').trigger('click')
    expect(wrapper.text()).toContain('Suricata signature 2001219')
    expect(wrapper.get('.cyber-map-event-alternative tbody tr button').attributes('aria-pressed')).toBe('true')
  })

  it('emits server-side time, severity and sensor filter changes', async () => {
    const wrapper = mount(SecurityAttackMap, { props: { telemetry: populatedTelemetry(), filters } })
    const selects = wrapper.findAll('select')

    await selects[0]!.setValue('7d')
    await selects[1]!.setValue('high')
    await selects[2]!.setValue('fail2ban')

    expect(wrapper.emitted('update:filters')).toEqual([
      [{ ...filters, window: '7d' }],
      [{ ...filters, severity: 'high' }],
      [{ ...filters, sensor: 'fail2ban' }],
    ])
  })

  it('keeps unlocated observations in the list without inventing a marker', () => {
    const telemetry = populatedTelemetry()
    telemetry.observations = telemetry.observations.slice(2)
    telemetry.summary = { totalEvents: 1, geolocatedEvents: 0, unlocatedEvents: 1, uniqueSources: 1 }
    const wrapper = mount(SecurityAttackMap, { props: { telemetry, filters } })

    expect(wrapper.findAll('.cyber-map-marker')).toHaveLength(0)
    expect(wrapper.text()).toContain('Observations are not geolocated')
    expect(wrapper.text()).toContain('local, outbound, and unvalidated source observations are deliberately not plotted')
    expect(wrapper.findAll('.cyber-map-event-alternative tbody tr')).toHaveLength(1)
  })

  it('reports a disabled sensor as degraded rather than healthy', () => {
    const telemetry = populatedTelemetry()
    telemetry.sensors = telemetry.sensors.map((sensor) => ({ ...sensor, status: 'healthy' }))
    telemetry.sensors[1] = { id: 'fail2ban', status: 'disabled', message: 'No enabled jails.' }

    const wrapper = mount(SecurityAttackMap, { props: { telemetry, filters } })

    expect(wrapper.get('.cyber-map-feed-state').classes()).toContain('degraded')
    expect(wrapper.get('.cyber-map-feed-state').text()).toBe('▲ Degraded')
    expect(wrapper.get('.attack-sensors .ui-pill.disabled').text()).toBe('■ Fail2Ban')
    expect(wrapper.get('.attack-sensor-note').text()).toBe('■ Fail2Ban is disabled: No enabled jails.')
  })

  it('does not make a no-events claim when both observation sensors are unavailable', () => {
    const telemetry = populatedTelemetry()
    telemetry.observations = []
    telemetry.summary = { totalEvents: 0, geolocatedEvents: 0, unlocatedEvents: 0, uniqueSources: 0 }
    telemetry.sensors = telemetry.sensors.map((sensor) => sensor.id === 'geoip'
      ? sensor
      : { id: sensor.id, status: 'unavailable', message: 'Sensor is not installed.' })

    const wrapper = mount(SecurityAttackMap, { props: { telemetry, filters } })

    expect(wrapper.text()).toContain('Security sensors are not collecting')
    expect(wrapper.text()).toContain('no active IDS or ban feed can support a no-events claim')
    expect(wrapper.text()).not.toContain('No matching observations')
    expect(wrapper.get('.cyber-map-list-empty').text()).toContain('No active IDS or ban feed')
  })
})
