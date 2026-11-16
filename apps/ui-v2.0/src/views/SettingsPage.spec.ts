import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import SettingsPage from './SettingsPage.vue'
import { getCopilotStatus } from '@/services/copilot'
import { changePassword } from '@/services/settings'

vi.mock('@/services/copilot', () => ({ getCopilotStatus: vi.fn() }))
vi.mock('@/services/settings', () => ({ changePassword: vi.fn() }))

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
  })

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
})
