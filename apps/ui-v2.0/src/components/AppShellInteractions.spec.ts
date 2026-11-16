import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import AiCopilotPanel from './AiCopilotPanel.vue'
import AppHeader from './AppHeader.vue'
import SideNavigation from './SideNavigation.vue'
import SystemStatusBar from './SystemStatusBar.vue'
import { dashboardFixture } from '@/data/dashboard.fixture'

const { getCopilotStatusMock } = vi.hoisted(() => ({ getCopilotStatusMock: vi.fn() }))
vi.mock('@/services/copilot', () => ({
  getCopilotStatus: getCopilotStatusMock,
  sendCopilotChat: vi.fn(),
  isCopilotCancellation: vi.fn(() => false),
}))

const unavailableCopilot = {
  enabled: true,
  provider: 'ollama' as const,
  state: 'model_missing' as const,
  ready: false,
  configuredModel: '',
  availableModels: [],
  version: '0.32.1',
  limits: { maxMessages: 12, maxMessageBytes: 2048, maxConversationBytes: 3072, maxOutputTokens: 256, contextTokens: 4096 },
  message: 'No model is configured.',
  retryAvailable: true,
}

describe('application shell interactions', () => {
  beforeEach(() => getCopilotStatusMock.mockReset().mockResolvedValue(unavailableCopilot))
  it('exposes navigation and copilot controls to keyboard-accessible buttons', async () => {
    const header = mount(AppHeader, {
      props: {
        copilotOpen: true,
        notificationCount: 3,
        searchEnabled: true,
        searchPlaceholder: 'Filter apps',
        searchQuery: '',
        userName: 'Admin',
      },
    })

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
        currentPath: '/',
        systemHealthStatus: 'Good',
        storageAvailable: true,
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

  it('does not claim a stable system when telemetry is incomplete', () => {
    const status = mount(SystemStatusBar, {
      props: {
        uptime: 'Not reported',
        lanAddress: '10.0.0.6',
        version: 'Unavailable',
        healthStatus: 'Unavailable',
        healthComplete: false,
      },
    })

    expect(status.text()).toContain('Gateway connected')
    expect(status.text()).toContain('Telemetry incomplete')
    expect(status.text()).not.toContain('System Online')
    expect(status.text()).not.toContain('Stable')
  })
})
