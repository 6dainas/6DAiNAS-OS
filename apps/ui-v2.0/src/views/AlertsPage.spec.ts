import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import AlertsPage from './AlertsPage.vue'

const dismissMock = vi.hoisted(() => vi.fn())

vi.mock('@/services/alerts', () => ({ alertsService: { dismiss: dismissMock } }))
vi.mock('@/composables/use-alerts', async () => {
  const { ref } = await import('vue')
  const snapshot = ref({
    source: 'live', refreshedAt: new Date().toISOString(), warnings: [],
    availability: { storedEvents: true, systemMetrics: true, storageMetrics: true, applicationStates: true, applicationUpdates: true },
    countsComplete: true,
    criticalCount: 1, warningCount: 1, infoCount: 0, storedEventCount: 1,
    alerts: [
      { id: 'event-one', title: 'Restart failed', message: 'Media restart failed.', severity: 'critical', category: 'applications', timestamp: new Date().toISOString(), source: 'stored-event', dismissible: true },
      { id: 'current-temp', title: 'High CPU temperature', message: 'Current CPU temperature is 80°C.', severity: 'warning', category: 'system', timestamp: new Date().toISOString(), source: 'derived-current', dismissible: false },
    ],
  })
  return { useAlerts: () => ({ snapshot, loading: ref(false), refreshing: ref(false), error: ref(null), refreshAlerts: vi.fn(), startAlertsPolling: vi.fn(), stopAlertsPolling: vi.fn() }) }
})

describe('AlertsPage', () => {
  it('filters live alerts using the shared header query', () => {
    const wrapper = mount(AlertsPage, { props: { searchQuery: 'temperature' } })
    expect(wrapper.text()).toContain('High CPU temperature')
    expect(wrapper.text()).not.toContain('Restart failed')
  })

  it('groups local search, severity, category and truthful time context in one toolbar', async () => {
    const wrapper = mount(AlertsPage)
    expect(wrapper.get('.alerts-search input').attributes('type')).toBe('search')
    expect(wrapper.findAll('.alerts-toolbar select')).toHaveLength(2)
    expect(wrapper.get('.alerts-time-context').text()).toContain('Current + stored history')
    expect(wrapper.get('.alert-severity-cell').text()).toContain('critical')

    await wrapper.get('.alerts-search input').setValue('temperature')
    expect(wrapper.text()).toContain('High CPU temperature')
    expect(wrapper.text()).not.toContain('Restart failed')
  })

  it('requires confirmation before deleting a stored event', async () => {
    dismissMock.mockReset().mockResolvedValue(undefined)
    const wrapper = mount(AlertsPage, { attachTo: document.body })
    await wrapper.get('button[aria-label="Dismiss Restart failed"]').trigger('click')
    expect(dismissMock).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Dismiss stored event?')
    expect(document.activeElement).toBe(wrapper.get('.app-modal-close').element)
    await wrapper.get('.app-modal-actions button:last-child').trigger('click')
    await flushPromises()
    expect(dismissMock).toHaveBeenCalledWith('event-one')
    wrapper.unmount()
  })
})
