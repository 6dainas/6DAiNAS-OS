import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SettingsPage from './SettingsPage.vue'
import { getCopilotStatus } from '@/services/copilot'
import { changePassword } from '@/services/settings'
import * as system from '@/services/system-settings'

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

  it('requires matching passwords before calling the service', async () => {
    const wrapper = mount(SettingsPage)
    const inputs = wrapper.findAll('input')
    await inputs[0].setValue('old-password')
    await inputs[1].setValue('new-password')
    await inputs[2].setValue('different-password')
    await wrapper.get('form').trigger('submit')

    expect(changePassword).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('do not match')
  })

  it('uses the authenticated password endpoint through the service', async () => {
    vi.mocked(changePassword).mockResolvedValue()
    const wrapper = mount(SettingsPage)
    const inputs = wrapper.findAll('input')
    await inputs[0].setValue('old-password')
    await inputs[1].setValue('new-password')
    await inputs[2].setValue('new-password')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(changePassword).toHaveBeenCalledWith('old-password', 'new-password')
    expect(wrapper.text()).toContain('Password updated successfully')
  })

  it('shows the managed Local Ollama CPU runtime and installed model', async () => {
    const wrapper = mount(SettingsPage)
    await flushPromises()

    const card = wrapper.get('.ai-settings-card')
    expect(card.text()).toContain('READY')
    expect(card.text()).toContain('Ollama · Local CPU')
    expect(card.text()).toContain('gemma3:1b')
    expect(card.text()).toContain('256 tokens')
    expect(card.text()).not.toContain('external provider')

    await card.get('button').trigger('click')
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

    const card = wrapper.get('.ai-settings-card')
    expect(card.text()).toContain('MODEL REQUIRED')
    expect(card.text()).toContain('No local models were reported')
    expect(card.text()).not.toContain('READY')
  })

  describe('System section', () => {
    it('shows the current version and reports when the system is up to date', async () => {
      const wrapper = mount(SettingsPage)
      await flushPromises()
      const card = wrapper.get('.system-update-card')
      expect(card.text()).toContain('v0.6.0')
      expect(card.text()).toContain('up to date')
      expect(card.find('[data-action="install-update"]').exists()).toBe(false)

      await card.get('.system-secondary-button').trigger('click')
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

      const card = wrapper.get('.system-update-card')
      expect(card.text()).toContain('Version 0.6.1 is available')
      expect(card.text()).toContain('Fixes USB mounting')

      await card.get('[data-action="install-update"]').trigger('click')
      expect(wrapper.get('[role="dialog"]').text()).toContain('Install 6DAiNAS-OS 0.6.1?')
      await wrapper.get('.app-modal-actions button:first-child').trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(system.startSystemUpdate).not.toHaveBeenCalled()

      await card.get('[data-action="install-update"]').trigger('click')
      await wrapper.get('.app-modal-actions button:last-child').trigger('click')
      await flushPromises()
      expect(system.startSystemUpdate).toHaveBeenCalledTimes(1)

      await vi.advanceTimersByTimeAsync(2_000)
      expect(wrapper.get('.system-update-log').text()).toContain('Downloading release')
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
      await wrapper.get('.app-modal-actions button:last-child').trigger('click')
      await flushPromises()
      await vi.advanceTimersByTimeAsync(2_000)

      expect(wrapper.get('.system-update-card').text()).toContain('The update failed')
      expect(wrapper.get('.system-update-log').text()).toContain('checksum mismatch')
      expect(wrapper.get('[data-action="install-update"]').attributes('disabled')).toBeUndefined()
    })

    it('validates the Web UI port before asking for confirmation', async () => {
      const wrapper = mount(SettingsPage)
      await flushPromises()
      const card = wrapper.get('.system-port-card')
      expect(card.text()).toContain('80')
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
      const card = wrapper.get('.system-port-card')
      await card.get('input').setValue('8081')
      await card.get('form').trigger('submit')
      await flushPromises()

      const dialog = wrapper.get('[role="dialog"]')
      expect(dialog.text()).toContain('port 8081')
      expect(dialog.text()).toContain('reloads at')
      await dialog.get('.app-modal-actions button:last-child').trigger('click')
      await flushPromises()
      expect(system.setGatewayPort).toHaveBeenCalledWith(8081)

      await vi.advanceTimersByTimeAsync(1_000)
      expect(system.navigateTo).not.toHaveBeenCalled()
      await vi.advanceTimersByTimeAsync(1_000)
      expect(system.navigateTo).toHaveBeenCalledWith(expect.stringContaining(':8081'))
    })

    it('toggles USB auto-mount through a real switch', async () => {
      vi.mocked(system.setUsbAutoMount).mockResolvedValue()
      const wrapper = mount(SettingsPage)
      await flushPromises()
      const toggle = wrapper.get('.system-usb-card [role="switch"]')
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
      expect(wrapper.get('.system-usb-card').text()).toContain('storage service unavailable')
    })

    it('warns Raspberry Pi owners when enabling USB auto-mount', async () => {
      vi.mocked(system.getDeviceModel).mockResolvedValue('Raspberry Pi 4 Model B Rev 1.4')
      vi.mocked(system.setUsbAutoMount).mockResolvedValue()
      const wrapper = mount(SettingsPage)
      await flushPromises()
      await wrapper.get('.system-usb-card [role="switch"]').trigger('click')
      await flushPromises()
      expect(wrapper.get('.system-usb-card').text()).toContain('boot failures')
    })

    it('asks before restarting and does nothing when cancelled', async () => {
      const wrapper = mount(SettingsPage)
      await flushPromises()
      await wrapper.get('[data-action="restart"]').trigger('click')
      const dialog = wrapper.get('[role="dialog"]')
      expect(dialog.text()).toContain('Restart the NAS?')
      expect(dialog.text()).toContain('90 seconds')
      await dialog.get('.app-modal-close').trigger('click')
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
      await dialog.get('.app-modal-actions button:last-child').trigger('click')
      await flushPromises()

      expect(system.setPowerState).toHaveBeenCalledWith('shutdown')
      const progress = wrapper.get('[role="alertdialog"]')
      expect(progress.text()).toContain('Shutting down')
      expect(progress.text()).toContain('completed shortly')
      expect(progress.find('button').exists()).toBe(false)
    })
  })
})
