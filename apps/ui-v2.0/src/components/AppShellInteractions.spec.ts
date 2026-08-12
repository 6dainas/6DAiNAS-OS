import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import AiCopilotPanel from './AiCopilotPanel.vue'
import AppHeader from './AppHeader.vue'
import SideNavigation from './SideNavigation.vue'
import { dashboardFixture } from '@/data/dashboard.fixture'

describe('application shell interactions', () => {
  it('exposes navigation and copilot controls to keyboard-accessible buttons', async () => {
    const header = mount(AppHeader, { props: { copilotOpen: true } })

    await header.get('button[aria-label="Open navigation"]').trigger('click')
    await header.get('button[aria-label="Toggle AI Copilot"]').trigger('click')

    expect(header.emitted('toggleNavigation')).toHaveLength(1)
    expect(header.emitted('toggleCopilot')).toHaveLength(1)
    header.unmount()
  })

  it('closes the responsive navigation and copilot drawers', async () => {
    const navigation = mount(SideNavigation, {
      props: {
        open: true,
        storagePercent: dashboardFixture.storage.percent,
        storageUsed: dashboardFixture.storage.used,
        storageTotal: dashboardFixture.storage.total,
      },
    })
    await navigation.get('button[aria-label="Close navigation"]').trigger('click')
    expect(navigation.emitted('close')).toHaveLength(1)
    navigation.unmount()

    const copilot = mount(AiCopilotPanel, {
      props: {
        open: true,
        userName: dashboardFixture.userName,
        quickActions: dashboardFixture.quickActions,
        systemInsights: dashboardFixture.systemInsights,
      },
    })
    await copilot.get('button[aria-label="Close AI Copilot"]').trigger('click')
    expect(copilot.emitted('close')).toHaveLength(1)
    copilot.unmount()
  })
})
