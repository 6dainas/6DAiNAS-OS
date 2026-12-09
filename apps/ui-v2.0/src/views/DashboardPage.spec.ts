import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import DashboardPage from './DashboardPage.vue'
import { useAlerts } from '@/composables/use-alerts'
import { useDashboard } from '@/composables/use-dashboard'
import { DASHBOARD_CARDS_STORAGE_KEY, reloadDashboardCards } from '@/composables/use-dashboard-cards'
import { dashboardFixture } from '@/data/dashboard.fixture'
import type { AlertsSnapshot, SystemAlert } from '@/types/alerts'
import type { DashboardSnapshot } from '@/types/dashboard'

const { getSnapshot, getAlerts } = vi.hoisted(() => ({ getSnapshot: vi.fn(), getAlerts: vi.fn() }))
vi.mock('@/services/dashboard', () => ({ dashboardService: { getSnapshot } }))
vi.mock('@/services/alerts', () => ({ alertsService: { getSnapshot: getAlerts } }))

const snapshot = (patch: Partial<DashboardSnapshot> = {}): DashboardSnapshot => ({ ...structuredClone(dashboardFixture), ...patch })

const event = (id: string, title: string, timestamp: string, source: SystemAlert['source'] = 'stored-event'): SystemAlert => ({
  id, title, message: `${title}.`, severity: 'info', category: 'event', timestamp, source, dismissible: true,
})

const alerts = (list: SystemAlert[], storedEvents = true): AlertsSnapshot => ({
  source: 'live', refreshedAt: new Date().toISOString(), warnings: [],
  availability: { storedEvents, systemMetrics: true, storageMetrics: true, applicationStates: true, applicationUpdates: true },
  countsComplete: storedEvents, alerts: list, criticalCount: 0, warningCount: 0, infoCount: list.length, storedEventCount: list.length,
})

// The dashboard and alerts state is shared, so each test loads its own.
async function render(data: DashboardSnapshot, events: AlertsSnapshot = alerts([])) {
  getSnapshot.mockResolvedValue(data)
  getAlerts.mockResolvedValue(events)
  await Promise.all([useDashboard().refreshDashboard(), useAlerts().refreshAlerts()])
  const wrapper = mount(DashboardPage)
  await flushPromises()
  return wrapper
}

describe('DashboardPage', () => {
  beforeEach(() => {
    getSnapshot.mockReset()
    getAlerts.mockReset()
    localStorage.removeItem(DASHBOARD_CARDS_STORAGE_KEY)
    reloadDashboardCards()
  })

  it('renders the design: greeting, four live numbers, then a row of two cards and a row of three', async () => {
    const wrapper = await render(snapshot())

    expect(wrapper.get('h1').text()).toMatch(/^Good (morning|afternoon|evening), Admin$/)
    expect(wrapper.findAll('.kpi').map((card) => card.get('.kpi-label').text())).toEqual(['CPU', 'Memory', 'Storage', 'Network'])
    const rows = wrapper.findAll('.dash-row').map((row) => row.findAll('h2').map((title) => title.text()))
    expect(rows).toEqual([['Needs attention', 'Storage'], ['System health', 'Favourite apps', 'Recent activity']])
    // Left out on purpose: no filler line and no hard-coded uptime.
    expect(wrapper.text()).not.toContain('All dashboard data sources responded')
    expect(wrapper.text()).not.toContain('Not reported')
    expect(wrapper.text()).not.toContain('DERIVED LOCALLY')
    wrapper.unmount()
  })

  it('counts what needs a look and links each item to its page', async () => {
    const wrapper = await render(snapshot({
      insights: [{ id: 'storage', title: 'Storage capacity warning', description: 'Storage is 89% used.', action: 'Review Storage', tone: 'violet', icon: 'storage' }],
      health: { status: 'Attention', score: 80, complete: true, checks: [
        { label: 'Memory usage 94%', name: 'Memory', value: '94% used', healthy: false, available: true },
        { label: 'CPU temperature unavailable', name: 'CPU temperature', value: 'No sensor', healthy: false, available: false },
        { label: 'Storage usage 40%', name: 'Storage', value: '40% used', healthy: true, available: true },
      ] },
    }))

    expect(wrapper.get('.ui-title p').text()).toBe('Everything is running. 2 items need a look.')
    const links = wrapper.findAll('.attention-item a').map((link) => [link.text(), link.attributes('href')])
    expect(links).toEqual([['Open Storage', '/ui-v2/#/storage'], ['Open Analytics', '/ui-v2/#/analytics']])
    // Health reads as a name and a reading, with the state as a shape and a word.
    expect(wrapper.findAll('.health-card-v2 .ui-kv > div').map((row) => [row.get('dt').text(), row.get('.ui-pill').text(), row.get('.ui-pill').classes().at(-1)])).toEqual([
      ['Memory', '▲ 94% used', 'warn'], ['CPU temperature', '? No sensor', 'muted'], ['Storage', '✓ 40% used', 'ok'],
    ])
    wrapper.unmount()
  })

  it('says so when a data source did not answer, and offers to try again', async () => {
    const wrapper = await render(snapshot({ warnings: ['Storage is temporarily unavailable.'], insights: [] }))
    expect(wrapper.get('.ui-title p').text()).toBe('Some live data did not load. 1 item needs a look.')
    expect(wrapper.get('.attention-item button').text()).toBe('Try again')
    wrapper.unmount()
  })

  it('lists the newest recorded events as recent activity, not the conditions that hold now', async () => {
    const day = '2026-12-09T'
    const wrapper = await render(snapshot(), alerts([
      event('a', 'Jellyfin installed', `${day}05:00:00Z`),
      event('now', 'Storage is 89% used', `${day}09:00:00Z`, 'derived-current'),
      ...['b', 'c', 'd', 'e', 'f'].map((id, index) => event(id, `Event ${id}`, `${day}06:0${index}:00Z`)),
    ]))
    // Five at most, newest first: the oldest stored event and the current condition are left out.
    expect(wrapper.findAll('.activity-list dt').map((row) => row.text())).toEqual(['Event f', 'Event e', 'Event d', 'Event c', 'Event b'])
    wrapper.unmount()

    const empty = await render(snapshot(), alerts([]))
    expect(empty.get('.activity-card').text()).toContain('No events recorded yet.')
    empty.unmount()

    const failed = await render(snapshot(), alerts([], false))
    expect(failed.get('.activity-card').text()).toContain('The event list did not load')
    failed.unmount()
  })

  it('hides a card from Customise, gives its room to the others, and remembers the choice', async () => {
    const wrapper = await render(snapshot())
    await wrapper.get('.ui-title-actions button').trigger('click')
    const options = wrapper.findAll('[role="menuitemcheckbox"]')
    expect(options.map((option) => [option.text(), option.attributes('aria-checked')])).toEqual([
      ['Needs attention✓ Shown', 'true'], ['Storage✓ Shown', 'true'], ['System health✓ Shown', 'true'], ['Favourite apps✓ Shown', 'true'], ['Recent activity✓ Shown', 'true'],
    ])

    await options[4].trigger('click')
    await options[0].trigger('click')
    expect(options[4].attributes('aria-checked')).toBe('false')
    expect(options[4].text()).toBe('Recent activityHidden')
    expect(wrapper.findAll('.dash-row').map((row) => row.findAll('h2').map((title) => title.text()))).toEqual([['Storage'], ['System health', 'Favourite apps']])
    expect(JSON.parse(localStorage.getItem(DASHBOARD_CARDS_STORAGE_KEY) || '[]')).toEqual(['activity', 'attention'])

    // Escape closes the menu; the choice stays.
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
    wrapper.unmount()

    reloadDashboardCards()
    const again = await render(snapshot())
    expect(again.text()).not.toContain('Recent activity')
    expect(again.text()).not.toContain('Needs attention')
    again.unmount()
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
