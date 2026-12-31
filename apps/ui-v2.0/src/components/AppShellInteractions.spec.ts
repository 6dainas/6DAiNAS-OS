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
    const ask = header.get('button[aria-label="Ask 6D AI"]')
    expect(ask.text()).toBe('Ask 6D AI')
    expect(ask.attributes('aria-expanded')).toBe('true')
    await ask.trigger('click')

    expect(header.emitted('toggleNavigation')).toHaveLength(1)
    expect(header.emitted('toggleCopilot')).toHaveLength(1)

    // Power is a link to Settings > System, where restart and shut down ask before they act.
    const power = header.get('a.power-button')
    expect(power.attributes('href')).toBe('/ui-v2/#/settings?tab=system')
    expect(power.attributes('aria-label')).toBe('Power: restart or shut down')
    header.unmount()
  })

  it('keeps a clear button beside search text, even when the box is not focused', async () => {
    const header = mount(AppHeader, {
      props: { copilotOpen: false, searchEnabled: true, searchPlaceholder: 'Filter apps', searchQuery: '', userName: 'Admin' },
    })
    expect(header.find('button[aria-label="Clear search"]').exists()).toBe(false)
    await header.setProps({ searchQuery: 'zzz' })
    await header.get('button[aria-label="Clear search"]').trigger('click')
    expect(header.emitted('update:searchQuery')).toEqual([['']])
    await header.setProps({ searchEnabled: false })
    expect(header.find('button[aria-label="Clear search"]').exists()).toBe(false)
    header.unmount()
  })

  it('closes the responsive navigation and copilot drawers', async () => {
    const navigation = mount(SideNavigation, {
      props: {
        open: true,
        currentPath: '/',
        collapsed: false,
        userName: dashboardFixture.userName,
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
      props: { uptime: 'Not reported', lanAddress: '10.0.0.6', version: 'Unavailable', healthComplete: false },
    })

    expect(status.text()).toContain('Connected')
    expect(status.text()).toContain('Some live data is missing')
    expect(status.text()).toContain('10.0.0.6')
    // Nothing is shown for a value the system did not report.
    for (const absent of ['System Online', 'Stable', 'Not reported', 'Unavailable', 'Up ']) expect(status.text()).not.toContain(absent)
  })

  it('shows version and uptime when the system reports them, and no disabled buttons', () => {
    const status = mount(SystemStatusBar, {
      props: { uptime: '12d 6h', lanAddress: '10.0.0.6', version: '0.6.0-beta.9', healthComplete: true },
    })
    expect(status.text()).toContain('6DAiNAS-OS 0.6.0-beta.9')
    expect(status.text()).toContain('Up 12d 6h')
    expect(status.text()).not.toContain('Some live data is missing')
    expect(status.findAll('button')).toHaveLength(0)
  })
})
