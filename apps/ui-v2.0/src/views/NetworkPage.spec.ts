import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import NetworkPage from './NetworkPage.vue'

vi.mock('@/composables/use-network', async () => {
  const { ref } = await import('vue')
  return {
    useNetwork: () => ({
      snapshot: ref({
        source: 'live', refreshedAt: new Date().toISOString(), warnings: [],
        availability: { counters: true, gateway: true, applications: true },
        adapters: [{ id: 'eth0', name: 'eth0', state: 'up', bytesSent: 1_000, bytesReceived: 2_000, packetsSent: 20, packetsReceived: 30, sentPerSecond: 50, receivedPerSecond: 100, errors: 0, drops: 0 }],
        publishedServices: [{ id: 'media', name: 'Media Vault', port: 8096, protocol: 'HTTP', source: 'application', state: 'running', launchUrl: 'http://localhost:8096/' }],
        activeAdapterCount: 1, totalSentPerSecond: 50, totalReceivedPerSecond: 100,
        totalErrors: 0, totalDrops: 0, gatewayPort: 80,
      }),
      history: ref([{ timestamp: new Date().toISOString(), sentPerSecond: 50, receivedPerSecond: 100 }]),
      loading: ref(false), refreshing: ref(false), error: ref(null), refreshNetwork: vi.fn(),
      startNetworkPolling: vi.fn(), stopNetworkPolling: vi.fn(),
    }),
  }
})

describe('NetworkPage', () => {
  it('shows what the adapters and the declared ports report, and offers nothing it cannot do', () => {
    const wrapper = mount(NetworkPage)

    expect(wrapper.get('.ui-title h1').text()).toBe('Network')
    expect(wrapper.get('.ui-title-actions .ui-pill').text()).toBe('Read only')
    expect(wrapper.get('.adapters-card').text()).toContain('eth0')
    expect(wrapper.get('.published-services-card').text()).toContain('Media Vault')
    expect(wrapper.get('.published-services-card .ui-hint').text()).toContain('is not checked here')
    // no button that pretends to configure the network
    expect(wrapper.findAll('button[disabled]')).toHaveLength(0)
    expect(wrapper.text()).not.toContain('Configure adapter')
    expect(wrapper.find('.network-summary-grid').exists()).toBe(false)
    // three cards in a row, as in the design
    expect(wrapper.findAll('.network-cards > .network-card h2').map((heading) => heading.text())).toEqual(['Interfaces', 'Traffic now', 'Open ports'])
    expect(wrapper.get('.adapters-card .ui-pill').text()).toBe('✓ Up')
    expect(wrapper.get('.network-figure').text()).toBe('↓ 100 B/s ↑ 50 B/s')
    expect(wrapper.get('.published-services-card .network-rows li').text()).toContain('8096')
    expect(wrapper.get('.published-services-card a').attributes('href')).toBe('http://localhost:8096/')
  })

  it('filters adapters and services from the shared header query', () => {
    const wrapper = mount(NetworkPage, { props: { searchQuery: '8096' } })

    expect(wrapper.find('.adapters-card .network-rows li').exists()).toBe(false)
    expect(wrapper.get('.adapters-card').text()).toContain('No adapter matches the search.')
    expect(wrapper.text()).not.toContain('eth0')
    expect(wrapper.text()).toContain('Media Vault')
  })
})
