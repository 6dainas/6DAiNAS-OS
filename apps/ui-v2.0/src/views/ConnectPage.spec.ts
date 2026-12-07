import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import ConnectPage from './ConnectPage.vue'

vi.mock('@/composables/use-connect', async () => {
  const { ref } = await import('vue')
  return {
    useConnect: () => ({
      snapshot: ref({
        source: 'live-observation', refreshedAt: new Date().toISOString(), warnings: [], userName: 'Administrator',
        availability: { identity: true, interfaces: true, peers: true, remoteConnections: true, localShares: true, sambaRuntime: true, eventStore: true, events: false },
        interfaces: [{ id: 'eth0', name: 'eth0', state: 'up', bytesSent: 120, bytesReceived: 240 }],
        peers: [{ id: 'peer-1', displayName: 'Studio Laptop', deviceName: 'laptop', model: 'Notebook', address: '10.0.0.12', operatingSystem: 'Linux', client: 'Firefox', online: true }],
        remoteConnections: [{ id: 4, host: 'files.example.lan', port: 445, username: 'media' }],
        localShares: [{ id: 7, name: 'Photos', anonymous: true }],
        events: [], onlinePeerCount: 1, anonymousShareCount: 1, sambaRunning: false,
        capabilities: [
          { id: 'peers', label: 'Known file peers', description: 'Live online state.', state: 'observed' },
          { id: 'links', label: 'Secure share links', description: 'No supported service exists.', state: 'unavailable' },
        ],
      }),
      loading: ref(false), refreshing: ref(false), error: ref(null), refreshConnect: vi.fn(),
      startConnectPolling: vi.fn(), stopConnectPolling: vi.fn(),
    }),
  }
})

describe('ConnectPage', () => {
  it('states its observation boundary and gates every unsupported write operation', () => {
    const wrapper = mount(ConnectPage)

    expect(wrapper.text()).toContain('LOCAL CONNECTION CONSOLE')
    expect(wrapper.text()).toContain('It is not a LAN scan')
    expect(wrapper.text()).toContain('configuration does not prove an active mount')
    expect(wrapper.text()).toContain('Connection Topology')
    expect(wrapper.text()).toContain('Interface: observed')
    expect(wrapper.text()).toContain('activity unverified')
    expect(wrapper.text()).toContain('Studio Laptop')
    expect(wrapper.text()).toContain('Photos')
    expect(wrapper.text()).toContain('Connection Events')
    expect(wrapper.text()).toContain('Connection telemetry unsupported')
    expect(wrapper.findAll('.connect-summary-grid article')).toHaveLength(5)
    expect(wrapper.findAll('.connect-operations-card button')).toHaveLength(4)
    expect(wrapper.findAll('.connect-operations-card button').every((button) => button.attributes('disabled') !== undefined)).toBe(true)
  })

  it('filters peer and resource sections from the shared header search', () => {
    const wrapper = mount(ConnectPage, { props: { searchQuery: 'photos' } })

    expect(wrapper.text()).not.toContain('Studio Laptop')
    expect(wrapper.text()).toContain('Photos')
    expect(wrapper.text()).not.toContain('files.example.lan')
  })
})
