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
  it('shows live observations and gates unsupported write operations', () => {
    const wrapper = mount(NetworkPage)

    expect(wrapper.text()).toContain('LIVE NETWORK CONSOLE')
    expect(wrapper.text()).toContain('eth0')
    expect(wrapper.text()).toContain('Media Vault')
    expect(wrapper.text()).toContain('not verified firewall exposure')
    expect(wrapper.findAll('.network-gated-actions button')).toHaveLength(5)
    expect(wrapper.findAll('.network-gated-actions button').every((button) => button.attributes('disabled') !== undefined)).toBe(true)
  })

  it('filters adapters and services from the shared header query', () => {
    const wrapper = mount(NetworkPage, { props: { searchQuery: '8096' } })

    expect(wrapper.find('.adapters-card tbody tr').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('eth0')
    expect(wrapper.text()).toContain('Media Vault')
  })
})
