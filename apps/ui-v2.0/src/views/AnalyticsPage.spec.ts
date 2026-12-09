import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import AnalyticsPage from './AnalyticsPage.vue'

vi.mock('@/composables/use-analytics', async () => {
  const { ref } = await import('vue')
  const point = {
    timestamp: new Date().toISOString(), cpuPercent: 25, memoryPercent: 50, storagePercent: 40,
    networkSentPerSecond: 100, networkReceivedPerSecond: 200,
    availability: { system: true, storage: true, applications: true },
  }
  return {
    useAnalytics: () => ({
      sample: ref({
        source: 'live-session', refreshedAt: new Date().toISOString(), warnings: [], point,
        availability: point.availability,
        storageUsedBytes: 400, storageTotalBytes: 1_000, runningApps: 1, installedApps: 2,
        topApps: [{ id: 'media', kind: 'compose', name: 'Media Vault', category: 'Media', status: 'running', cpuPercent: 4, memoryBytes: 256, memoryPercent: 3, updateAvailable: false, canManage: true }],
      }),
      history: ref([point]), loading: ref(false), refreshing: ref(false), error: ref(null),
      refreshAnalytics: vi.fn(), startAnalyticsPolling: vi.fn(), stopAnalyticsPolling: vi.fn(),
    }),
  }
})

describe('AnalyticsPage', () => {
  it('shows the figures of now and of this session, and says that nothing older is kept', () => {
    const wrapper = mount(AnalyticsPage)

    expect(wrapper.get('.ui-title h1').text()).toBe('Analytics')
    expect(wrapper.get('.ui-title p').text()).toContain('since this page was opened')
    expect(wrapper.get('.ui-title-actions .ui-pill').text()).toContain('Live session')

    const kpis = wrapper.findAll('.kpi')
    expect(kpis.map((kpi) => kpi.get('.kpi-label').text())).toEqual(['CPU', 'Memory', 'Storage', 'Network'])
    expect(kpis[0].get('.kpi-value').text()).toBe('25.0%')
    expect(kpis[2].get('.kpi-detail').text()).toBe('400 B of 1000 B')
    expect(kpis[3].get('.kpi-value').text()).toBe('↓ 200 B/s')
    expect(kpis[3].get('.kpi-detail').text()).toBe('↑ 100 B/s')

    expect(wrapper.findAll('.analytics-y span').map((item) => item.text())).toEqual(['100%', '75%', '50%', '25%', '0%'])
    expect(wrapper.get('.analytics-chart-card .ui-hint').text()).toContain('does not store history yet')
    expect(wrapper.get('.analytics-apps').text()).toContain('Media Vault')
    expect(wrapper.get('.analytics-apps').text()).toContain('256 B · CPU 4.0%')
    expect(wrapper.text()).toContain('Growth over days cannot be shown')
    // nothing the NAS cannot know is claimed
    expect(wrapper.text()).not.toContain('last week')
    expect(wrapper.text()).not.toContain('Uptime')
  })
})
