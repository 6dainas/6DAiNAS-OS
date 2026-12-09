import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import DashboardPage from './DashboardPage.vue'
import { dashboardFixture } from '@/data/dashboard.fixture'
import type { DashboardSnapshot } from '@/types/dashboard'

const { getSnapshot } = vi.hoisted(() => ({ getSnapshot: vi.fn() }))
vi.mock('@/services/dashboard', () => ({ dashboardService: { getSnapshot } }))

const snapshot = (patch: Partial<DashboardSnapshot> = {}): DashboardSnapshot => ({ ...structuredClone(dashboardFixture), ...patch })

async function render(data: DashboardSnapshot) {
  getSnapshot.mockResolvedValue(data)
  const wrapper = mount(DashboardPage)
  // The dashboard state is shared, so load this test's snapshot explicitly.
  await wrapper.get('button.ui-button').trigger('click')
  await flushPromises()
  return wrapper
}

describe('DashboardPage', () => {
  beforeEach(() => getSnapshot.mockReset())

  it('renders the snapshot: greeting, live numbers and the four cards', async () => {
    getSnapshot.mockResolvedValue(snapshot())
    const wrapper = mount(DashboardPage)
    await flushPromises()

    expect(wrapper.get('h1').text()).toMatch(/^Good (morning|afternoon|evening), Admin$/)
    expect(wrapper.findAll('.kpi')).toHaveLength(5)
    for (const title of ['Needs attention', 'Storage', 'System health', 'Favourite apps']) expect(wrapper.text()).toContain(title)
    // Left out on purpose: no filler line and no hard-coded uptime.
    expect(wrapper.text()).not.toContain('All dashboard data sources responded')
    expect(wrapper.text()).not.toContain('Not reported')
    expect(wrapper.text()).not.toContain('DERIVED LOCALLY')
    wrapper.unmount()
  })

  it('counts what needs a look and links each item to its page', async () => {
    const wrapper = await render(snapshot({
      insights: [{ id: 'storage', title: 'Storage capacity warning', description: 'Storage is 89% used.', action: 'Review Storage', tone: 'violet', icon: 'storage' }],
      health: { status: 'Attention', score: 80, complete: true, checks: [{ label: 'Memory usage 94%', healthy: false, available: true }] },
    }))

    expect(wrapper.get('.ui-title p').text()).toBe('Everything is running. 2 items need a look.')
    const links = wrapper.findAll('.attention-item a').map((link) => [link.text(), link.attributes('href')])
    expect(links).toEqual([['Open Storage', '/ui-v2/#/storage'], ['Open Analytics', '/ui-v2/#/analytics']])
    expect(wrapper.get('.health-card-v2 .ui-pill').text()).toBe('▲ Attention')
    wrapper.unmount()
  })

  it('says so when a data source did not answer, and offers to try again', async () => {
    const wrapper = await render(snapshot({ warnings: ['Storage is temporarily unavailable.'], insights: [] }))
    expect(wrapper.get('.ui-title p').text()).toBe('Some live data did not load. 1 item needs a look.')
    expect(wrapper.get('.attention-item button').text()).toBe('Try again')
    wrapper.unmount()
  })

  it('shows drive health only when the drive reports it', async () => {
    const data = snapshot()
    data.storage.disks = [
      { id: 'a', name: 'System', type: 'NVMe · 1.0 TB', capacity: '890 GB / 1.0 TB', used: '89%', healthy: false },
      { id: 'b', name: 'Archive', type: 'HDD · 2.0 TB', capacity: '1.9 TB / 2.0 TB', used: '95%' },
      { id: 'c', name: 'Fast', type: 'NVMe · 1.0 TB', capacity: '840 GB / 1.0 TB', used: '84%', healthy: true },
    ]
    const wrapper = await render(data)
    const rows = wrapper.findAll('.pool-disks li')
    expect(rows[0].get('.ui-pill').text()).toBe('▲ Attention')
    expect(rows[1].find('.ui-pill').exists()).toBe(false)
    expect(rows[2].get('.ui-pill').text()).toBe('✓ Healthy')
    wrapper.unmount()
  })
})
