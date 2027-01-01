import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import SettingsPage from './SettingsPage.vue'
import { useAccount } from '@/composables/use-account'
import { DASHBOARD_CARDS_STORAGE_KEY, reloadDashboardCards } from '@/composables/use-dashboard-cards'
import { HOME_PREFERENCES_STORAGE_KEY, reloadHomePreferences } from '@/composables/use-home-preferences'
import { getProfile } from '@/services/account'
import { getCopilotStatus } from '@/services/copilot'
import { changePassword } from '@/services/settings'
import * as system from '@/services/system-settings'

vi.mock('@/services/account', () => ({ getProfile: vi.fn(), fetchAvatar: vi.fn() }))
vi.mock('@/services/copilot', () => ({ getCopilotStatus: vi.fn() }))
vi.mock('@/services/settings', () => ({ changePassword: vi.fn() }))
vi.mock('@/services/system-settings', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/services/system-settings')>()
  return {
    isValidPort: actual.isValidPort,
    urlAtPort: actual.urlAtPort,
    getSystemVersion: vi.fn(),
    startSystemUpdate: vi.fn(),
    getSystemUpdateProgress: vi.fn(),
    getGatewayPort: vi.fn(),
    isPortAvailable: vi.fn(),
    setGatewayPort: vi.fn(),
    probeGatewayPort: vi.fn(),
    getUsbAutoMount: vi.fn(),
    setUsbAutoMount: vi.fn(),
    getDeviceModel: vi.fn(),
    setPowerState: vi.fn(),
    isSystemOnline: vi.fn(),
    navigateTo: vi.fn(),
    reloadPage: vi.fn(),
  }
})

const readyStatus = {
  enabled: true,
  provider: 'ollama' as const,
  state: 'ready' as const,
  ready: true,
  configuredModel: 'gemma3:1b',
  availableModels: [{ name: 'gemma3:1b', digest: 'sha256:trusted', sizeBytes: 854_000_000, parameterSize: '1B', quantizationLevel: 'Q4_K_M' }],
  version: '0.32.1',
  limits: { maxMessages: 12, maxMessageBytes: 2048, maxConversationBytes: 3072, maxOutputTokens: 256, contextTokens: 4096 },
  message: 'Managed Local Ollama CPU is ready.',
  retryAvailable: false,
}

describe('SettingsPage', () => {
  beforeEach(() => {
    localStorage.removeItem(DASHBOARD_CARDS_STORAGE_KEY)
    localStorage.removeItem(HOME_PREFERENCES_STORAGE_KEY)
    reloadDashboardCards()
    reloadHomePreferences()
    vi.mocked(getProfile).mockReset().mockResolvedValue({ id: 1, username: 'maya', nickname: 'Maya R', email: '', role: 'admin', hasAvatar: false })
    vi.mocked(changePassword).mockReset()
    vi.mocked(getCopilotStatus).mockReset().mockResolvedValue(readyStatus)
    vi.mocked(system.getSystemVersion).mockReset().mockResolvedValue({ currentVersion: '0.6.0', updateAvailable: false, latestVersion: '0.6.0', releaseNotes: '' })
    vi.mocked(system.getGatewayPort).mockReset().mockResolvedValue(80)
    vi.mocked(system.getUsbAutoMount).mockReset().mockResolvedValue(false)
    vi.mocked(system.getDeviceModel).mockReset().mockResolvedValue('Generic x86')
    for (const fn of [system.startSystemUpdate, system.getSystemUpdateProgress, system.isPortAvailable, system.setGatewayPort,
      system.probeGatewayPort, system.setUsbAutoMount, system.setPowerState, system.isSystemOnline, system.navigateTo, system.reloadPage]) {
      vi.mocked(fn).mockReset()
    }
  })

  afterEach(() => vi.useRealTimers())

  it('opens on Profile and sign-in and moves between the six tabs, by click, keys and address', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/settings', component: SettingsPage }] })
    await router.push('/settings?tab=system')
    const wrapper = mount(SettingsPage, { global: { plugins: [router] }, attachTo: document.body })
    await flushPromises()
    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs.map((tab) => tab.text())).toEqual(['Profile and sign-in', 'General', 'Appearance', 'Notifications', '6D AI', 'System'])
    expect(wrapper.get('#settings-tab-system').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('#settings-panel-system').isVisible()).toBe(true)
    expect(wrapper.get('#settings-panel-profile').isVisible()).toBe(false)

    await tabs[1].trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.tab).toBe('general')
    await tabs[1].trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.get('#settings-tab-appearance').attributes('aria-selected')).toBe('true')
    await tabs[2].trigger('keydown', { key: 'Home' })
    expect(wrapper.get('#settings-tab-profile').attributes('aria-selected')).toBe('true')
    wrapper.unmount()

    // Without a tab in the address, and without a router at all, it is the first tab.
    const plain = mount(SettingsPage)
    expect(plain.get('#settings-tab-profile').attributes('aria-selected')).toBe('true')
    plain.unmount()
  })

  it('shows who is signed in and asks the shell to edit the profile', async () => {
    const asked = vi.fn()
    window.addEventListener('6dainas:edit-profile', asked)
    const wrapper = mount(SettingsPage)
    await flushPromises()
    const card = wrapper.get('#settings-panel-profile .settings-profile')
    expect(card.text()).toContain('Maya R')
    expect(card.text()).toContain('maya · Admin')
    await card.get('button').trigger('click')
    expect(asked).toHaveBeenCalledTimes(1)
    window.removeEventListener('6dainas:edit-profile', asked)
  })

  it('keeps the password form folded until Change, and requires matching passwords', async () => {
    const wrapper = mount(SettingsPage, { attachTo: document.body })
    const form = wrapper.get('#settings-password-form')
    expect(form.isVisible()).toBe(false)
    const change = wrapper.findAll('#settings-panel-profile button').find((button) => button.text() === 'Change')!
    await change.trigger('click')
    expect(form.isVisible()).toBe(true)
    expect(change.attributes('aria-expanded')).toBe('true')
    expect(document.activeElement?.id).toBe('reset-password-current')

    const inputs = form.findAll('input')
    await inputs[0].setValue('old-password')
    await inputs[1].setValue('new-password')
    await inputs[2].setValue('different-password')
    await form.trigger('submit')

    expect(changePassword).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('do not match')

    await inputs[1].setValue('short')
    await inputs[2].setValue('short')
    await form.trigger('submit')
    expect(changePassword).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('at least 8 characters')
    wrapper.unmount()
  })

  it('uses the authenticated password endpoint through the service, then folds the form', async () => {
    vi.mocked(changePassword).mockResolvedValue()
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/settings', component: SettingsPage }] })
    // The account menu's "Change password" arrives with the form already open.
    await router.push('/settings?tab=profile&change=password')
    const wrapper = mount(SettingsPage, { global: { plugins: [router] }, attachTo: document.body })
    await flushPromises()
    const form = wrapper.get('#settings-password-form')
    expect(form.isVisible()).toBe(true)
    const inputs = form.findAll('input')
    await inputs[0].setValue('old-password')
    await inputs[1].setValue('new-password')
    await inputs[2].setValue('new-password')
    await form.trigger('submit')
    await flushPromises()

    expect(changePassword).toHaveBeenCalledWith('old-password', 'new-password')
    expect(wrapper.text()).toContain('Password updated successfully')
    expect(form.isVisible()).toBe(false)
    expect((inputs[0].element as HTMLInputElement).value).toBe('')
    wrapper.unmount()
  })

  it('marks what is not built as Planned, with nothing to press', async () => {
    const wrapper = mount(SettingsPage)
    await flushPromises()
    const planned = (panel: string) => wrapper.findAll(`#settings-panel-${panel} .ui-pill.muted`).filter((pill) => pill.text() === 'Planned').length
    expect(planned('profile')).toBe(1)
    expect(planned('notify')).toBe(5)
    expect(planned('ai')).toBe(2)
    expect(planned('system')).toBe(1)
    // Besides the webhook and email card, which loads with its tab, Notifications only links to Alerts.
    expect(wrapper.findAll('#settings-panel-notify button, #settings-panel-notify input, #settings-panel-notify select')).toHaveLength(0)
    expect(wrapper.get('#settings-panel-notify a').attributes('href')).toBe('/ui-v2/#/alerts')
    // No dead buttons. (Appearance holds the Daylight theme back on purpose, so it is left out here.)
    for (const panel of ['profile', 'general', 'notify', 'ai', 'system']) expect(wrapper.findAll(`#settings-panel-${panel} button:disabled`)).toHaveLength(0)
  })

  it('gives a member their account and look, and asks the NAS for nothing else', async () => {
    vi.mocked(getProfile).mockResolvedValue({ id: 2, username: 'ravi', nickname: '', email: '', role: 'member', hasAvatar: false })
    useAccount().resetAccount()
    await useAccount().loadAccount()
    vi.mocked(getCopilotStatus).mockClear()
    vi.mocked(system.getGatewayPort).mockClear()
    const wrapper = mount(SettingsPage)
    await flushPromises()
    expect(wrapper.findAll('[role="tab"]').map((tab) => tab.text())).toEqual(['Profile and sign-in', 'Appearance'])
    expect(wrapper.text()).toContain('ravi · Member')
    expect(wrapper.find('#settings-panel-system').exists()).toBe(false)
    expect(getCopilotStatus).not.toHaveBeenCalled()
    expect(system.getGatewayPort).not.toHaveBeenCalled()
    useAccount().resetAccount()
  })

  it('switches the Home items and the dashboard cards on and off, and keeps the choice', async () => {
    const wrapper = mount(SettingsPage)
    await flushPromises()
    const general = wrapper.get('#settings-panel-general')
    const toggle = (label: string) => general.get(`[role="switch"][aria-labelledby="${label}"]`)

    expect(toggle('settings-home-recommended').attributes('aria-checked')).toBe('true')
    await toggle('settings-home-recommended').trigger('click')
    await toggle('settings-home-notice').trigger('click')
    expect(toggle('settings-home-recommended').attributes('aria-checked')).toBe('false')
    expect(JSON.parse(localStorage.getItem(HOME_PREFERENCES_STORAGE_KEY)!)).toEqual({ recommendedApps: false, sidebarNotice: false })

    const cards = general.findAll('#settings-dashboard-cards .ui-kv > div')
    expect(cards.map((row) => row.get('dt').text())).toEqual(['Needs attention', 'Storage', 'System health', 'Favourite apps', 'Recent activity'])
    await cards[4].get('[role="switch"]').trigger('click')
    expect(cards[4].get('[role="switch"]').attributes('aria-checked')).toBe('false')
    // The word beside the switch says the state.
    expect(cards[4].get('dd').text()).toBe('off')
    expect(JSON.parse(localStorage.getItem(DASHBOARD_CARDS_STORAGE_KEY)!)).toEqual(['activity'])
  })

  it('shows the managed Local Ollama CPU runtime and installed model', async () => {
    const wrapper = mount(SettingsPage)
    await flushPromises()

    const card = wrapper.get('#settings-panel-ai')
    expect(card.get('.settings-option.on').text()).toContain('✓ In use')
    expect(card.get('.settings-option.on').text()).toContain('On this NAS · gemma3:1b')
    expect(card.text()).toContain('Ollama · Local CPU')
    expect(card.text()).toContain('256 tokens')
    expect(card.get('.settings-models').text()).toContain('✓ Installed')
    expect(card.text()).not.toContain('external provider')
    // The hosted plan is not built: it is described, not offered.
    expect(card.get('.settings-option.planned').text()).toContain('Planned')
    expect(card.findAll('[role="radio"], input')).toHaveLength(0)

    await card.get('[data-action="refresh-ai"]').trigger('click')
    await flushPromises()
    expect(getCopilotStatus).toHaveBeenCalledTimes(2)
  })

  it('reports a missing local model without claiming Copilot is ready', async () => {
    vi.mocked(getCopilotStatus).mockResolvedValue({
      ...readyStatus,
      ready: false,
      state: 'model_missing',
      configuredModel: '',
      availableModels: [],
      message: 'No local model is configured.',
    })
    const wrapper = mount(SettingsPage)
    await flushPromises()

    const card = wrapper.get('#settings-panel-ai')
    expect(card.text()).toContain('▲ Model required')
    expect(card.text()).toContain('No local models were reported')
    expect(card.text()).toContain('must be provisioned before Copilot can answer')
    expect(card.text()).not.toContain('In use')
    expect(card.find('.settings-option.on').exists()).toBe(false)
  })

  describe('System section', () => {
    it('shows the current version and reports when the system is up to date', async () => {
      const wrapper = mount(SettingsPage)
      await flushPromises()
      const card = wrapper.get('.settings-update-card')
      expect(card.text()).toContain('v0.6.0')
      expect(card.text()).toContain('up to date')
      expect(card.get('.ui-pill').text()).toBe('✓ Up to date')
      expect(card.find('[data-action="install-update"]').exists()).toBe(false)
      // The version is asked for once, by the System tab only.
      expect(system.getSystemVersion).toHaveBeenCalledTimes(1)
      expect(wrapper.get('.settings-about-card').text()).toContain('6DAiNAS-OS v0.6.0')
      expect(wrapper.get('.settings-about-card').text()).toContain('Generic x86')

      await card.get('[data-action="check-update"]').trigger('click')
      await flushPromises()
      expect(system.getSystemVersion).toHaveBeenCalledTimes(2)
    })

    it('confirms before installing an update, then polls progress until it succeeds', async () => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'setTimeout', 'clearTimeout'] })
      vi.mocked(system.getSystemVersion).mockResolvedValue({ currentVersion: '0.6.0', updateAvailable: true, latestVersion: '0.6.1', releaseNotes: 'Fixes USB mounting' })
      vi.mocked(system.startSystemUpdate).mockResolvedValue()
      vi.mocked(system.getSystemUpdateProgress)
        .mockResolvedValueOnce({ state: 'running', log: 'Downloading release' })
        .mockResolvedValueOnce({ state: 'succeeded', log: 'OK CasaOS upgrade successfully' })
      const wrapper = mount(SettingsPage)
      await flushPromises()

      const card = wrapper.get('.settings-update-card')
      expect(card.get('.ui-pill').text()).toBe('↑ v0.6.1 is ready')
      expect(card.text()).toContain('Version 0.6.1 is available')
      expect(card.text()).toContain('Fixes USB mounting')

      await card.get('[data-action="install-update"]').trigger('click')
      expect(wrapper.get('[role="dialog"]').text()).toContain('Install 6DAiNAS-OS 0.6.1?')
      await wrapper.get('.ui-dialog-actions button:first-child').trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(system.startSystemUpdate).not.toHaveBeenCalled()

      await card.get('[data-action="install-update"]').trigger('click')
      await wrapper.get('.ui-dialog-actions button:last-child').trigger('click')
      await flushPromises()
      expect(system.startSystemUpdate).toHaveBeenCalledTimes(1)

      await vi.advanceTimersByTimeAsync(2_000)
      expect(wrapper.get('.settings-update-log').text()).toContain('Downloading release')
      await vi.advanceTimersByTimeAsync(2_000)
      expect(card.text()).toContain('Update installed')
      await vi.advanceTimersByTimeAsync(3_000)
      expect(system.reloadPage).toHaveBeenCalled()
    })

    it('shows an update failure from the log', async () => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'setTimeout', 'clearTimeout'] })
      vi.mocked(system.getSystemVersion).mockResolvedValue({ currentVersion: '0.6.0', updateAvailable: true, latestVersion: '0.6.1', releaseNotes: '' })
      vi.mocked(system.startSystemUpdate).mockResolvedValue()
      vi.mocked(system.getSystemUpdateProgress).mockResolvedValue({ state: 'failed', log: 'update to 0.6.1 refused: checksum mismatch' })
      const wrapper = mount(SettingsPage)
      await flushPromises()
      await wrapper.get('[data-action="install-update"]').trigger('click')
      await wrapper.get('.ui-dialog-actions button:last-child').trigger('click')
      await flushPromises()
      await vi.advanceTimersByTimeAsync(2_000)

      expect(wrapper.get('.settings-update-card').text()).toContain('The update failed')
      expect(wrapper.get('.settings-update-log').text()).toContain('checksum mismatch')
      expect(wrapper.get('[data-action="install-update"]').attributes('disabled')).toBeUndefined()
    })

    it('validates the Web UI port before asking for confirmation', async () => {
      const wrapper = mount(SettingsPage, { attachTo: document.body })
      await flushPromises()
      await wrapper.get('#settings-tab-general').trigger('click')
      const card = wrapper.get('.settings-access-card')
      expect(card.get('code').text()).toBe('80')
      // The form is folded until Change is pressed.
      expect(card.get('form').isVisible()).toBe(false)
      await card.findAll('button').find((button) => button.text() === 'Change')!.trigger('click')
      expect(card.get('form').isVisible()).toBe(true)
      const input = card.get('input')

      for (const value of ['0', '70000', '80.5', 'abc']) {
        await input.setValue(value)
        await card.get('form').trigger('submit')
        expect(card.text()).toContain('between 1 and 65535')
      }
      await input.setValue('80')
      await card.get('form').trigger('submit')
      expect(card.text()).toContain('already uses port 80')
      expect(system.isPortAvailable).not.toHaveBeenCalled()

      vi.mocked(system.isPortAvailable).mockResolvedValue(false)
      await input.setValue('445')
      await card.get('form').trigger('submit')
      await flushPromises()
      expect(system.isPortAvailable).toHaveBeenCalledWith(445)
      expect(card.text()).toContain('Port 445 is already in use')
      expect(input.attributes('aria-invalid')).toBe('true')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(system.setGatewayPort).not.toHaveBeenCalled()
    })

    it('changes the port after confirmation and reloads at the new port', async () => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'setTimeout', 'clearTimeout'] })
      vi.mocked(system.isPortAvailable).mockResolvedValue(true)
      vi.mocked(system.setGatewayPort).mockResolvedValue()
      vi.mocked(system.probeGatewayPort).mockResolvedValueOnce(false).mockResolvedValueOnce(true)
      const wrapper = mount(SettingsPage)
      await flushPromises()
      const card = wrapper.get('.settings-access-card')
      await card.get('input').setValue('8081')
      await card.get('form').trigger('submit')
      await flushPromises()

      const dialog = wrapper.get('[role="dialog"]')
      expect(dialog.text()).toContain('port 8081')
      expect(dialog.text()).toContain('reloads at')
      await dialog.get('.ui-dialog-actions button:last-child').trigger('click')
      await flushPromises()
      expect(system.setGatewayPort).toHaveBeenCalledWith(8081)

      await vi.advanceTimersByTimeAsync(1_000)
      expect(system.navigateTo).not.toHaveBeenCalled()
      await vi.advanceTimersByTimeAsync(1_000)
      expect(system.navigateTo).toHaveBeenCalledWith(expect.stringContaining(':8081'))
    })

    it('stays on this page when the port changes while it is open over HTTPS', async () => {
      vi.stubGlobal('location', { ...window.location, protocol: 'https:' })
      try {
        vi.mocked(system.isPortAvailable).mockResolvedValue(true)
        vi.mocked(system.setGatewayPort).mockResolvedValue()
        const wrapper = mount(SettingsPage)
        await flushPromises()
        const card = wrapper.get('.settings-access-card')
        await card.get('input').setValue('8081')
        await card.get('form').trigger('submit')
        await flushPromises()
        const dialog = wrapper.get('[role="dialog"]')
        expect(dialog.text()).toContain('keeps its address')
        await dialog.get('.ui-dialog-actions button:last-child').trigger('click')
        await flushPromises()
        expect(system.setGatewayPort).toHaveBeenCalledWith(8081)
        expect(card.text()).toContain('HTTP port changed to 8081')
        expect(system.probeGatewayPort).not.toHaveBeenCalled()
        expect(system.navigateTo).not.toHaveBeenCalled()
      } finally {
        vi.unstubAllGlobals()
      }
    })

    it('toggles USB auto-mount through a real switch', async () => {
      vi.mocked(system.setUsbAutoMount).mockResolvedValue()
      const wrapper = mount(SettingsPage)
      await flushPromises()
      const toggle = wrapper.get('.settings-access-card [role="switch"]')
      expect(toggle.attributes('aria-checked')).toBe('false')
      expect(toggle.attributes('aria-labelledby')).toBe('usb-auto-mount-label')

      await toggle.trigger('click')
      await flushPromises()
      expect(system.setUsbAutoMount).toHaveBeenCalledWith(true)
      expect(toggle.attributes('aria-checked')).toBe('true')

      vi.mocked(system.setUsbAutoMount).mockRejectedValue(new Error('storage service unavailable'))
      await toggle.trigger('click')
      await flushPromises()
      expect(system.setUsbAutoMount).toHaveBeenLastCalledWith(false)
      expect(toggle.attributes('aria-checked')).toBe('true')
      expect(wrapper.get('.settings-access-card').text()).toContain('storage service unavailable')
    })

    it('warns Raspberry Pi owners when enabling USB auto-mount', async () => {
      vi.mocked(system.getDeviceModel).mockResolvedValue('Raspberry Pi 4 Model B Rev 1.4')
      vi.mocked(system.setUsbAutoMount).mockResolvedValue()
      const wrapper = mount(SettingsPage)
      await flushPromises()
      await wrapper.get('.settings-access-card [role="switch"]').trigger('click')
      await flushPromises()
      expect(wrapper.get('.settings-access-card').text()).toContain('boot failures')
    })

    it('asks before restarting and does nothing when cancelled', async () => {
      const wrapper = mount(SettingsPage)
      await flushPromises()
      await wrapper.get('[data-action="restart"]').trigger('click')
      const dialog = wrapper.get('[role="dialog"]')
      expect(dialog.text()).toContain('Restart the NAS?')
      expect(dialog.text()).toContain('90 seconds')
      await dialog.get('.ui-dialog-close').trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(system.setPowerState).not.toHaveBeenCalled()
    })

    it('shuts down after confirmation and shows a blocking progress dialog', async () => {
      vi.mocked(system.setPowerState).mockResolvedValue('The operation will be completed shortly.')
      const wrapper = mount(SettingsPage)
      await flushPromises()
      await wrapper.get('[data-action="shutdown"]').trigger('click')
      const dialog = wrapper.get('[role="dialog"]')
      expect(dialog.text()).toContain('Shut down the NAS?')
      expect(dialog.text()).toContain('stays off')
      await dialog.get('.ui-dialog-actions button:last-child').trigger('click')
      await flushPromises()

      expect(system.setPowerState).toHaveBeenCalledWith('shutdown')
      const progress = wrapper.get('[role="alertdialog"]')
      expect(progress.text()).toContain('Shutting down')
      expect(progress.text()).toContain('completed shortly')
      expect(progress.find('button').exists()).toBe(false)
    })

    it('reloads only after the NAS went offline and came back', async () => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'setTimeout', 'clearTimeout'] })
      vi.mocked(system.setPowerState).mockResolvedValue('The operation will be completed shortly.')
      vi.mocked(system.isSystemOnline)
        .mockResolvedValueOnce(true)
        .mockRejectedValueOnce(new Error('offline'))
        .mockResolvedValueOnce(true)
      const wrapper = mount(SettingsPage)
      await flushPromises()
      await wrapper.get('[data-action="restart"]').trigger('click')
      await wrapper.get('[role="dialog"] .ui-dialog-actions button:last-child').trigger('click')
      await flushPromises()

      await vi.advanceTimersByTimeAsync(30_000)
      expect(system.reloadPage).not.toHaveBeenCalled()
      await vi.advanceTimersByTimeAsync(30_000)
      expect(system.reloadPage).not.toHaveBeenCalled()
      await vi.advanceTimersByTimeAsync(30_000)
      expect(system.reloadPage).toHaveBeenCalledTimes(1)
      vi.useRealTimers()
    })

    it('says the NAS did not restart when it keeps answering', async () => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'setTimeout', 'clearTimeout'] })
      vi.mocked(system.setPowerState).mockResolvedValue('The operation will be completed shortly.')
      vi.mocked(system.isSystemOnline).mockResolvedValue(true)
      const wrapper = mount(SettingsPage)
      await flushPromises()
      await wrapper.get('[data-action="restart"]').trigger('click')
      await wrapper.get('[role="dialog"] .ui-dialog-actions button:last-child').trigger('click')
      await flushPromises()
      expect(wrapper.find('[role="alertdialog"]').exists()).toBe(true)

      await vi.advanceTimersByTimeAsync(6 * 30_000)
      await flushPromises()
      expect(system.reloadPage).not.toHaveBeenCalled()
      expect(wrapper.find('[role="alertdialog"]').exists()).toBe(false)
      expect(wrapper.text()).toContain('The NAS did not restart')
      vi.useRealTimers()
    })
  })
})
