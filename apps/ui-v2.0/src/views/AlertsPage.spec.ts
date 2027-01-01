import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import AlertsPage from './AlertsPage.vue'
import { ALERT_READ_STORAGE_KEY, reloadAlertReadState } from '@/composables/use-alert-read-state'

const dismissMock = vi.hoisted(() => vi.fn())
const refreshMock = vi.hoisted(() => vi.fn())
const state = vi.hoisted(() => ({ complete: true }))

vi.mock('@/services/alerts', () => ({ alertsService: { dismiss: dismissMock } }))
vi.mock('@/composables/use-alerts', async () => {
  const { ref } = await import('vue')
  const now = new Date().toISOString()
  return {
    useAlerts: () => ({
      snapshot: ref({
        source: 'live', refreshedAt: now, warnings: state.complete ? [] : ['Stored events are temporarily unavailable.'],
        availability: { storedEvents: state.complete, systemMetrics: true, storageMetrics: true, diskHealth: true, applicationStates: true, applicationUpdates: true },
        countsComplete: state.complete, criticalCount: 1, warningCount: 1, infoCount: 1, storedEventCount: 1,
        alerts: [
          { id: 'event-one', title: 'Restart failed', message: 'Media restart failed.', severity: 'critical', category: 'applications', timestamp: now, source: 'stored-event', dismissible: true },
          { id: 'current-cpu-temperature', title: 'High CPU temperature', message: 'The CPU is at 80°C.', severity: 'warning', category: 'system', timestamp: now, source: 'derived-current', dismissible: false },
          { id: 'current-update-photos', title: 'Photo Box 2.1 is available', message: '1 app update.', severity: 'info', category: 'applications', timestamp: now, source: 'derived-current', dismissible: false },
        ],
      }),
      loading: ref(false), refreshing: ref(false), error: ref(null), refreshAlerts: refreshMock, startAlertsPolling: vi.fn(), stopAlertsPolling: vi.fn(),
    }),
  }
})

const titles = (wrapper: VueWrapper) => wrapper.findAll('.note-row strong').map((item) => item.text())
const row = (wrapper: VueWrapper, title: string) => wrapper.findAll('.note-row').find((item) => item.get('strong').text() === title)!

describe('AlertsPage', () => {
  beforeEach(() => {
    localStorage.clear()
    reloadAlertReadState()
    dismissMock.mockReset().mockResolvedValue(undefined)
    refreshMock.mockReset().mockResolvedValue(undefined)
    state.complete = true
  })

  it('lists every alert with its severity as a shape and a word, and counts the unread', () => {
    const wrapper = mount(AlertsPage)
    expect(wrapper.get('.ui-title p').text()).toBe('3 unread · newest first')
    expect(titles(wrapper)).toEqual(['Restart failed', 'High CPU temperature', 'Photo Box 2.1 is available'])
    expect(row(wrapper, 'Restart failed').get('.note-mark').text()).toBe('!')
    expect(row(wrapper, 'Restart failed').get('small').text()).toContain('Critical · Apps')
    expect(row(wrapper, 'High CPU temperature').get('small').text()).toBe('Warning · System · Now · unread')
    expect(wrapper.find('.alerts-summary-grid').exists()).toBe(false)
  })

  it('filters by severity chip, by topic and by the header search', async () => {
    const wrapper = mount(AlertsPage)
    const chips = wrapper.findAll('.ui-chips button')
    expect(chips.map((chip) => chip.text())).toEqual(['All 3', 'Critical 1', 'Warning 1', 'Info 1'])
    await chips[2].trigger('click')
    expect(titles(wrapper)).toEqual(['High CPU temperature'])
    await chips[0].trigger('click')

    expect(wrapper.findAll('.alerts-topic option').map((option) => option.text())).toEqual(['All topics', 'Apps', 'System'])
    await wrapper.get('.alerts-topic select').setValue('applications')
    expect(titles(wrapper)).toEqual(['Restart failed', 'Photo Box 2.1 is available'])
    await wrapper.get('.alerts-topic select').setValue('all')

    await wrapper.setProps({ searchQuery: 'temperature' })
    expect(titles(wrapper)).toEqual(['High CPU temperature'])
    await wrapper.setProps({ searchQuery: 'no such alert' })
    expect(wrapper.text()).toContain('No alerts match these filters')
  })

  it('marks one alert or all of them read, and remembers it on this browser', async () => {
    const wrapper = mount(AlertsPage)
    await wrapper.get('button[aria-label="Mark Restart failed as read"]').trigger('click')
    expect(wrapper.get('.ui-title p').text()).toBe('2 unread · newest first')
    expect(row(wrapper, 'Restart failed').classes()).not.toContain('unread')
    expect(JSON.parse(localStorage.getItem(ALERT_READ_STORAGE_KEY)!)).toEqual(['event-one'])

    await wrapper.findAll('.ui-title-actions button').find((item) => item.text().includes('Mark all read'))!.trigger('click')
    expect(wrapper.get('.ui-title p').text()).toBe('0 unread · newest first')
    expect(wrapper.findAll('.note-row.unread')).toHaveLength(0)
    expect(wrapper.findAll('.ui-title-actions button').find((item) => item.text().includes('Mark all read'))!.attributes('disabled')).toBeDefined()
  })

  it('links each alert to the page it is about and marks it read on the way', async () => {
    const wrapper = mount(AlertsPage)
    const open = row(wrapper, 'High CPU temperature').get('a.ui-button')
    expect(open.text()).toBe('Open Analytics')
    expect(open.attributes('href')).toBe('/ui-v2/#/analytics')
    expect(row(wrapper, 'Restart failed').get('a.ui-button').attributes('href')).toBe('/ui-v2/#/apps')
    await open.trigger('click')
    expect(row(wrapper, 'High CPU temperature').classes()).not.toContain('unread')
  })

  it('offers Dismiss only for a stored event, and asks before deleting it', async () => {
    const wrapper = mount(AlertsPage, { attachTo: document.body })
    expect(wrapper.find('button[aria-label="Dismiss High CPU temperature"]').exists()).toBe(false)
    const trigger = wrapper.get('button[aria-label="Dismiss Restart failed"]')
    ;(trigger.element as HTMLElement).focus()
    await trigger.trigger('click')
    await flushPromises()
    expect(dismissMock).not.toHaveBeenCalled()
    expect(wrapper.get('.ui-dialog').text()).toContain('Dismiss this event?')
    expect(wrapper.get('.ui-dialog').text()).toContain('cannot be brought back')
    expect(document.activeElement?.textContent).toBe('Cancel')

    await wrapper.get('.ui-dialog .ui-button.danger').trigger('click')
    await flushPromises()
    expect(dismissMock).toHaveBeenCalledWith('event-one')
    expect(refreshMock).toHaveBeenCalledWith(true)
    expect(wrapper.find('.ui-dialog').exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps the dialog open and says why when the NAS refuses', async () => {
    dismissMock.mockRejectedValue(new Error('The event service is busy.'))
    const wrapper = mount(AlertsPage, { attachTo: document.body })
    await wrapper.get('button[aria-label="Dismiss Restart failed"]').trigger('click')
    await flushPromises()
    await wrapper.get('.ui-dialog .ui-button.danger').trigger('click')
    await flushPromises()
    expect(wrapper.get('.ui-dialog .ui-banner.bad').text()).toContain('The event service is busy.')
    wrapper.unmount()
  })

  it('says so when a source did not answer', () => {
    state.complete = false
    const wrapper = mount(AlertsPage)
    expect(wrapper.get('.ui-title p').text()).toContain('some sources did not answer')
    expect(wrapper.get('.ui-banner.warn').text()).toContain('Stored events are temporarily unavailable.')
  })
})
