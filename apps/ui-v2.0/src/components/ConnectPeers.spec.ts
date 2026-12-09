import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ConnectPeers from './ConnectPeers.vue'
import type { ConnectPeer } from '@/types/connect'

const peer = (id: string, online: boolean | undefined, name = `Device ${id}`): ConnectPeer => ({
  id, displayName: name, deviceName: id, model: 'Model', address: '', operatingSystem: 'OS', client: 'App', online,
})

describe('ConnectPeers', () => {
  it('draws this NAS in the middle with one line per device, and counts the ones online', () => {
    const wrapper = mount(ConnectPeers, { props: { peers: [peer('a', true), peer('b', false), peer('c', true), peer('d', undefined)], available: true } })
    expect(wrapper.get('.ui-pill').text()).toBe('2 online')
    expect(wrapper.get('.peers-nas-label').text()).toBe('NAS')
    expect(wrapper.findAll('.peers-node')).toHaveLength(4)
    expect(wrapper.findAll('.peers-map line.online')).toHaveLength(2)
    // a device that does not report itself online is never drawn as online
    expect(wrapper.findAll('.peers-map line.offline')).toHaveLength(2)
    expect(wrapper.get('.peers-map').attributes('aria-label')).toBe('4 devices registered with this NAS, 2 online')
    expect(wrapper.findAll('ul.sr-only li').map((item) => item.text())).toContain('Device d: state not reported')
  })

  it('puts an even number of devices on the corners, clear of the centre', () => {
    const wrapper = mount(ConnectPeers, { props: { peers: [peer('a', true), peer('b', true), peer('c', true), peer('d', true)], available: true } })
    const xs = wrapper.findAll('.peers-node circle').map((circle) => Math.round(Number(circle.attributes('cx'))))
    const ys = wrapper.findAll('.peers-node circle').map((circle) => Math.round(Number(circle.attributes('cy'))))
    expect(new Set(xs).size).toBe(2)
    expect(new Set(ys).size).toBe(2)
    expect(xs.every((x) => Math.abs(x - 200) > 60)).toBe(true)
  })

  it('draws at most eight and says how many more there are', () => {
    const many = Array.from({ length: 11 }, (_, index) => peer(String(index), index % 2 === 0))
    const wrapper = mount(ConnectPeers, { props: { peers: many, available: true } })
    expect(wrapper.findAll('.peers-node')).toHaveLength(8)
    expect(wrapper.get('.peers-legend').text()).toContain('and 3 more')
    expect(wrapper.findAll('ul.sr-only li')).toHaveLength(11)
  })

  it('shortens a long name in the drawing and keeps the whole name in its tooltip', () => {
    const wrapper = mount(ConnectPeers, { props: { peers: [peer('a', true, 'Editorial Workstation with a Long Name')], available: true } })
    expect(wrapper.get('.peers-node text').text()).toBe('Editorial Worksta…')
    expect(wrapper.get('.peers-node title').text()).toContain('Editorial Workstation with a Long Name')
  })

  it('filters by the search, and says plainly when there is nothing to draw', async () => {
    const wrapper = mount(ConnectPeers, { props: { peers: [peer('a', true, 'Pixel 8'), peer('b', true, 'Laptop')], available: true, searchQuery: 'pixel' } })
    expect(wrapper.findAll('.peers-node')).toHaveLength(1)
    await wrapper.setProps({ searchQuery: 'nothing' })
    expect(wrapper.find('.peers-map').exists()).toBe(false)
    expect(wrapper.text()).toContain('No device matches the search.')
    await wrapper.setProps({ peers: [], searchQuery: '' })
    expect(wrapper.text()).toContain('No device has registered yet')
    await wrapper.setProps({ available: false })
    expect(wrapper.text()).toContain('Devices were not reported.')
    expect(wrapper.find('.ui-pill').exists()).toBe(false)
  })
})
