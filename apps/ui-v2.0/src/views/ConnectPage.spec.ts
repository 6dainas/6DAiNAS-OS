import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import ConnectPage from './ConnectPage.vue'

const serviceMock = vi.hoisted(() => ({ addRemoteConnection: vi.fn(), reconnect: vi.fn(), removeRemoteConnection: vi.fn() }))
vi.mock('@/services/connect', () => ({ connectService: serviceMock }))
vi.mock('@/composables/use-connect', async () => {
  const { ref } = await import('vue')
  return {
    useConnect: () => ({
      snapshot: ref({
        source: 'live-observation', refreshedAt: new Date().toISOString(), warnings: [], userName: 'Administrator',
        availability: { identity: true, interfaces: true, peers: true, remoteConnections: true, localShares: true, sambaRuntime: true, eventStore: true, events: false },
        interfaces: [{ id: 'eth0', name: 'eth0', state: 'up', bytesSent: 120, bytesReceived: 240 }],
        peers: [{ id: 'peer-1', displayName: 'Studio Laptop', deviceName: 'laptop', model: 'Notebook', address: '10.0.0.12', operatingSystem: 'Linux', client: 'Firefox', online: true }],
        remoteConnections: [{ id: 4, host: 'files.example.lan', port: 445, username: 'media', shares: ['Films'] }, { id: 5, host: 'old-pc', port: 445, username: 'bob', shares: [] }],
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

  it('opens, connects again and removes other computers, and asks before removing', async () => {
    serviceMock.reconnect.mockRejectedValueOnce(new Error('the other computer did not answer'))
    serviceMock.removeRemoteConnection.mockResolvedValue(undefined)
    const wrapper = mount(ConnectPage, { attachTo: document.body })
    await wrapper.get('#connect-tab-records').trigger('click')

    expect(wrapper.get('[data-connection="files.example.lan"] a').attributes('href')).toBe('/ui-v2/#/files?path=%2Fmnt%2Ffiles.example.lan')
    const offline = wrapper.get('[data-connection="old-pc"]')
    expect(offline.text()).toContain('not connected')
    await offline.get('[aria-label="Connect to old-pc again"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('did not answer')

    await offline.get('[aria-label="Remove old-pc"]').trigger('click')
    expect(serviceMock.removeRemoteConnection).not.toHaveBeenCalled()
    await offline.get('[aria-label="Confirm removing old-pc"]').trigger('click')
    await flushPromises()
    expect(serviceMock.removeRemoteConnection).toHaveBeenCalledWith(expect.objectContaining({ id: 5 }))
    wrapper.unmount()
  })

  it('adds a computer, and keeps the form open with the reason when that fails', async () => {
    serviceMock.addRemoteConnection.mockRejectedValueOnce(new Error('the other computer did not accept this user name and password'))
    const wrapper = mount(ConnectPage, { attachTo: document.body })
    await wrapper.get('#connect-tab-records').trigger('click')
    await wrapper.findAll('#connect-panel-records button').find((item) => item.text() === 'Connect')!.trigger('click')
    const inputs = wrapper.findAll('.network-share-dialog input')
    await inputs[0].setValue('10.0.0.9')
    await inputs[1].setValue('bob')
    await inputs[2].setValue('wrong')
    await wrapper.get('.network-share-dialog form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('.network-share-dialog [role="alert"]').text()).toContain('did not accept')

    serviceMock.addRemoteConnection.mockResolvedValueOnce({ id: 6, host: '10.0.0.9', username: 'bob', shares: ['Media'] })
    await wrapper.get('.network-share-dialog form').trigger('submit')
    await flushPromises()
    expect(serviceMock.addRemoteConnection).toHaveBeenLastCalledWith({ host: '10.0.0.9', username: 'bob', password: 'wrong', port: 445 })
    expect(wrapper.find('.network-share-dialog').exists()).toBe(false)
    expect(wrapper.text()).toContain('Connected to 10.0.0.9')
    wrapper.unmount()
  })
})
