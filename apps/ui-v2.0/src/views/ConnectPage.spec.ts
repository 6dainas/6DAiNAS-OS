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
  it('opens on the design: peers around this NAS, and the three things that are planned', () => {
    const wrapper = mount(ConnectPage, { attachTo: document.body })

    expect(wrapper.get('.ui-title h1').text()).toBe('Connect')
    expect(wrapper.get('.ui-title-actions').text()).toContain('Read only')
    expect(wrapper.findAll('.ui-tabs button').map((tab) => tab.text())).toEqual(['Peers', 'Devices and shares'])

    const peers = wrapper.get('.peers-card')
    expect(peers.get('h2').text()).toBe('Peers')
    expect(peers.get('.ui-pill').text()).toMatch(/^\d+ online$/)
    expect(peers.get('.peers-map').text()).toContain('NAS')
    expect(peers.get('.peers-map').text()).toContain('Studio Laptop')
    expect(peers.findAll('.peers-map line')).toHaveLength(peers.findAll('.peers-node').length)

    const panel = wrapper.get('#connect-panel-peers')
    expect(panel.findAll('h2').map((heading) => heading.text())).toEqual(['Peers', 'Remote access', 'Pair a device', 'Your own address'])
    // nothing that is not built claims to be on, and no pairing code is drawn
    expect(panel.text()).not.toContain('✓ on')
    expect(panel.findAll('.ui-pill.muted').filter((pill) => pill.text() === 'Planned')).toHaveLength(5)
    expect(panel.find('canvas, img').exists()).toBe(false)
    expect(panel.findAll('button')).toHaveLength(0)
    wrapper.unmount()
  })

  it('keeps what the NAS has on record in the second tab, with what a record proves', async () => {
    const wrapper = mount(ConnectPage, { attachTo: document.body })
    expect(wrapper.get('#connect-panel-records').isVisible()).toBe(false)
    await wrapper.get('#connect-tab-records').trigger('click')

    const panel = wrapper.get('#connect-panel-records')
    expect(panel.isVisible()).toBe(true)
    expect(panel.text()).toContain('It is not a LAN scan')
    expect(panel.text()).toContain('configuration does not prove an active mount')
    expect(panel.text()).toContain('Studio Laptop')
    expect(panel.text()).toContain('Photos')
    expect(panel.text()).toContain('Connection telemetry unsupported')
    expect(wrapper.text()).not.toContain('Invite user')
    expect(wrapper.text()).not.toContain('Configure tunnel')
    wrapper.unmount()
  })

  it('filters peers and records from the shared header search', () => {
    const wrapper = mount(ConnectPage, { props: { searchQuery: 'photos' } })

    expect(wrapper.text()).not.toContain('Studio Laptop')
    expect(wrapper.text()).toContain('Photos')
    expect(wrapper.text()).not.toContain('files.example.lan')
  })
})
