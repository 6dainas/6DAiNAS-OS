import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import DashboardPage from './DashboardPage.vue'

vi.mock('@/services/dashboard', async () => {
  const { dashboardFixture } = await import('@/data/dashboard.fixture')
  return {
    dashboardService: {
      getSnapshot: async () => structuredClone(dashboardFixture),
    },
  }
})

describe('DashboardPage', () => {
  it('renders the dashboard snapshot through the service boundary', async () => {
    const wrapper = mount(DashboardPage)
    await flushPromises()

    expect(wrapper.get('h1').text()).toContain('Welcome back, Admin')
    expect(wrapper.findAll('.metric-card')).toHaveLength(5)
    expect(wrapper.text()).toContain('System Health')
    expect(wrapper.text()).toContain('Storage Overview')
    expect(wrapper.text()).toContain('Favorite Apps')
    expect(wrapper.text()).toContain('System Insights')

    wrapper.unmount()
  })
})
