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
  it('renders live metrics and identifies session-only limitations', () => {
    const wrapper = mount(AnalyticsPage)

    expect(wrapper.text()).toContain('LIVE SESSION ANALYTICS')
    expect(wrapper.text()).toContain('25.0%')
    expect(wrapper.text()).toContain('Media Vault')
    expect(wrapper.text()).toContain('no persistent time-series store')
    expect(wrapper.text()).toContain('Anomaly detection needs a durable baseline')
    expect(wrapper.text()).toContain('Live session')
    expect(wrapper.text()).toContain('10 second samples')
    expect(wrapper.findAll('.performance-y-axis span').map((item) => item.text())).toEqual(['100%', '75%', '50%', '25%', '0%'])
  })
})
