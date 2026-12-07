import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ConnectTopology from './ConnectTopology.vue'

const populatedProps = {
  interfaces: [{ id: 'eth0', name: 'eth0', state: 'up', bytesSent: 120, bytesReceived: 240 }],
  peers: [
    { id: 'online', displayName: 'Studio Laptop', deviceName: 'studio', model: 'Notebook', address: '10.0.0.12', operatingSystem: 'Linux', client: 'Firefox', online: true },
    { id: 'offline', displayName: 'Archive Laptop', deviceName: 'archive', model: 'Notebook', address: '10.0.0.13', operatingSystem: 'Linux', client: 'Firefox', online: false },
  ],
  remoteConnections: [{ id: 4, host: 'files.example.lan', port: 445, username: 'media' }],
  shares: [{ id: 7, name: 'Photos', anonymous: true }],
  interfaceAvailable: true,
  peerAvailable: true,
  remoteAvailable: true,
  shareAvailable: true,
  sambaRunning: true,
}

describe('ConnectTopology', () => {
  it('labels each evidence-backed relationship without claiming a LAN scan or active mount', async () => {
    const wrapper = mount(ConnectTopology, { props: populatedProps })

    expect(wrapper.text()).toContain('Interface: observed')
    expect(wrapper.text()).toContain('Peer: registered + reported state')
    expect(wrapper.text()).toContain('SMB/share: configured only')
    expect(wrapper.text()).toContain('Online')
    expect(wrapper.text()).toContain('Offline')
    expect(wrapper.text()).toContain('Configured · activity unverified')
    expect(wrapper.text()).toContain('Configured · Guest access')
    expect(wrapper.text()).toContain('4 OBSERVED GROUPS')
    expect(wrapper.findAll('.topology-links path')).toHaveLength(4)

    const remoteNode = wrapper.findAll('.topology-node').find((node) => node.text().includes('files.example.lan'))
    expect(remoteNode).toBeDefined()
    await remoteNode!.trigger('click')

    expect(remoteNode!.attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('.topology-evidence').text()).toContain('An active mount or reachable host is not reported')
    expect(wrapper.find('.topology-evidence').text()).toContain('Sanitized remote Samba configuration record')
  })

  it('shows source-specific unavailable states and makes no zero-state claim', () => {
    const wrapper = mount(ConnectTopology, {
      props: {
        interfaces: [], peers: [], remoteConnections: [], shares: [],
        interfaceAvailable: false, peerAvailable: false, remoteAvailable: false, shareAvailable: false,
      },
    })

    expect(wrapper.text()).toContain('Interface source unavailable')
    expect(wrapper.text()).toContain('Peer source unavailable')
    expect(wrapper.text()).toContain('SMB configuration source unavailable')
    expect(wrapper.text()).toContain('Share source unavailable')
    expect(wrapper.findAll('.topology-branch.unavailable')).toHaveLength(4)
    expect(wrapper.text()).toContain('NO OBSERVED GROUPS')
    expect(wrapper.findAll('.topology-links path')).toHaveLength(0)
    expect(wrapper.findAll('.topology-links circle')).toHaveLength(1)
    expect(wrapper.find('.topology-evidence > span').classes()).toContain('unknown')
  })

  it('filters nodes without changing source availability', () => {
    const wrapper = mount(ConnectTopology, { props: { ...populatedProps, searchQuery: 'photos' } })

    expect(wrapper.text()).toContain('Photos')
    expect(wrapper.text()).not.toContain('Studio Laptop')
    expect(wrapper.text()).toContain('No matching interfaces')
    expect(wrapper.findAll('.topology-branch.unavailable')).toHaveLength(0)
  })
})
