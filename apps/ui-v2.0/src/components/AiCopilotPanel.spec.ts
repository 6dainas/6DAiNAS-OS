import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import AiCopilotPanel from './AiCopilotPanel.vue'

const mocks = vi.hoisted(() => ({
  getStatus: vi.fn(),
  sendChat: vi.fn(),
  isCancellation: vi.fn<(reason: unknown) => boolean>(() => false),
}))

vi.mock('@/services/copilot', () => ({
  getCopilotStatus: mocks.getStatus,
  sendCopilotChat: mocks.sendChat,
  isCopilotCancellation: mocks.isCancellation,
}))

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

const response = (content = 'Open the Storage page to inspect capacity.') => ({
  message: { role: 'assistant' as const, content },
  model: 'gemma3:1b', doneReason: 'stop',
  usage: { promptTokens: 10, completionTokens: 8 }, elapsedMs: 1000,
})

function mountPanel() {
  return mount(AiCopilotPanel, {
    props: {
      open: true,
      userName: 'Admin',
      quickActions: [
        { label: 'Show storage usage', icon: 'storage' },
        { label: 'Check system health', icon: 'security' },
      ],
      systemInsights: [],
    },
  })
}

describe('AiCopilotPanel', () => {
  beforeEach(() => {
    mocks.getStatus.mockReset().mockResolvedValue(readyStatus)
    mocks.sendChat.mockReset().mockResolvedValue(response())
    mocks.isCancellation.mockReset().mockReturnValue(false)
  })

  it('uses backend readiness and sends on Enter while Shift+Enter remains a newline', async () => {
    const wrapper = mountPanel()
    await flushPromises()

    expect(wrapper.get('.copilot-runtime-status').text()).toContain('READY')
    expect(wrapper.text()).toContain('gemma3:1b')
    const textarea = wrapper.get('textarea')
    await textarea.setValue('How do I inspect storage?')
    await textarea.trigger('keydown', { key: 'Enter', shiftKey: true })
    expect(mocks.sendChat).not.toHaveBeenCalled()

    await textarea.trigger('keydown', { key: 'Enter' })
    await flushPromises()

    expect(mocks.sendChat).toHaveBeenCalledWith(
      [{ role: 'user', content: 'How do I inspect storage?' }],
      expect.any(AbortSignal),
    )
    expect(wrapper.get('[role="log"]').text()).toContain('Open the Storage page')
  })

  it('does not submit an IME composition Enter event', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    const textarea = wrapper.get('textarea')
    await textarea.setValue('正在输入')
    const event = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })
    Object.defineProperty(event, 'isComposing', { value: true })
    textarea.element.dispatchEvent(event)
    await flushPromises()

    expect(mocks.sendChat).not.toHaveBeenCalled()
  })

  it('shows missing-model state and keeps all chat controls unavailable', async () => {
    mocks.getStatus.mockResolvedValue({
      ...readyStatus,
      state: 'model_missing',
      ready: false,
      message: 'The configured local model is not installed.',
    })
    const wrapper = mountPanel()
    await flushPromises()

    expect(wrapper.get('.copilot-runtime-status').text()).toContain('MODEL REQUIRED')
    expect(wrapper.get('textarea').attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('View local AI settings')
  })

  it.each([
    ['provisioning', 'PROVISIONING'],
    ['admin_disabled', 'ADMIN DISABLED'],
    ['unsupported', 'UNSUPPORTED'],
    ['insufficient_resources', 'RESOURCES REQUIRED'],
    ['model_mismatch', 'MODEL VERIFICATION FAILED'],
    ['provider_unavailable', 'OFFLINE'],
  ] as const)('renders truthful recovery state %s as %s', async (state, label) => {
    mocks.getStatus.mockResolvedValue({ ...readyStatus, state, ready: false, message: '' })
    const wrapper = mountPanel()
    await flushPromises()

    expect(wrapper.get('.copilot-runtime-status').text()).toContain(label)
    expect(wrapper.get('textarea').attributes('disabled')).toBeDefined()
    expect(wrapper.find('code').exists()).toBe(false)
  })

  it('shows only the hardcoded safe retry command when the backend permits recovery', async () => {
    mocks.getStatus.mockResolvedValue({
      ...readyStatus,
      state: 'model_mismatch',
      ready: false,
      retryAvailable: true,
      message: 'The trusted model digest did not match.',
      retry_command: 'sudo untrusted-server-command',
    })
    const wrapper = mountPanel()
    await flushPromises()

    expect(wrapper.get('.copilot-recovery code').text()).toBe('sudo 6dainas-ai-retry')
    expect(wrapper.text()).not.toContain('untrusted-server-command')
  })

  it('cancels the one in-flight request through AbortController', async () => {
    const cancellation = new Error('cancelled')
    let requestSignal: AbortSignal | undefined
    mocks.sendChat.mockImplementation((_messages, signal: AbortSignal) => {
      requestSignal = signal
      return new Promise((_resolve, reject) => signal.addEventListener('abort', () => reject(cancellation), { once: true }))
    })
    mocks.isCancellation.mockImplementation((reason: unknown) => reason === cancellation)
    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.get('textarea').setValue('Explain storage checks')
    await wrapper.get('form').trigger('submit')
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.copilot-runtime-status').text()).toContain('BUSY')
    expect(wrapper.get('textarea').attributes('disabled')).toBeDefined()
    await wrapper.get('.copilot-cancel').trigger('click')
    await flushPromises()

    expect(requestSignal?.aborted).toBe(true)
    expect(mocks.sendChat).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('Local response cancelled')
    expect(wrapper.text()).toContain('excluded from later context')
  })

  it('excludes an unanswered user message from the next strictly alternating request', async () => {
    mocks.sendChat.mockRejectedValueOnce(new Error('Model stopped')).mockResolvedValueOnce(response('Second answer'))
    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.get('textarea').setValue('First question')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('textarea').setValue('Second question')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.sendChat.mock.calls[1]?.[0]).toEqual([{ role: 'user', content: 'Second question' }])
  })

  it('drops a leading assistant after applying the backend message bound', async () => {
    mocks.getStatus.mockResolvedValue({ ...readyStatus, limits: { ...readyStatus.limits, maxMessages: 4 } })
    const wrapper = mountPanel()
    await flushPromises()

    for (const prompt of ['Question one', 'Question two', 'Question three']) {
      await wrapper.get('textarea').setValue(prompt)
      await wrapper.get('form').trigger('submit')
      await flushPromises()
    }

    expect(mocks.sendChat.mock.calls[2]?.[0].map((message: { role: string }) => message.role))
      .toEqual(['user', 'assistant', 'user'])
  })

  it('counts only UTF-8 message content bytes for the aggregate conversation limit', async () => {
    mocks.getStatus.mockResolvedValue({
      ...readyStatus,
      limits: { ...readyStatus.limits, maxMessageBytes: 8, maxConversationBytes: 10 },
    })
    mocks.sendChat.mockResolvedValue(response('abcd'))
    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.get('textarea').setValue('123456')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('textarea').setValue('xy')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.sendChat.mock.calls[0]?.[0]).toEqual([{ role: 'user', content: '123456' }])
    expect(mocks.sendChat.mock.calls[1]?.[0]).toEqual([{ role: 'user', content: 'xy' }])
  })

  it('rejects a multibyte prompt above the backend byte limit before sending', async () => {
    mocks.getStatus.mockResolvedValue({
      ...readyStatus,
      limits: { ...readyStatus.limits, maxMessageBytes: 8 },
    })
    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.get('textarea').setValue('தமிழ்')
    await wrapper.get('form').trigger('submit')

    expect(mocks.sendChat).not.toHaveBeenCalled()
    expect(wrapper.get('[role="alert"]').text()).toContain('8 byte')
  })

  it('uses explicit read-only quick prompts without claiming live telemetry', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('.quick-actions button').trigger('click')
    await flushPromises()

    const prompt = mocks.sendChat.mock.calls[0]?.[0][0].content as string
    expect(prompt).toContain('You do not have live telemetry')
    expect(prompt).toContain('read-only guidance')
  })

  it('renders model output as safe text and clears the memory-only conversation', async () => {
    mocks.sendChat.mockResolvedValue(response('<img src=x onerror=alert(1)>'))
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('textarea').setValue('Show a literal example')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('[role="log"]').text()).toContain('<img src=x onerror=alert(1)>')
    expect(wrapper.find('[role="log"] img').exists()).toBe(false)
    await wrapper.get('.copilot-chat-actions button').trigger('click')
    expect(wrapper.find('[role="log"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('Conversation cleared')
  })

  it('makes a closed off-canvas panel inert and hidden from assistive technology', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.setProps({ open: false })

    const panel = wrapper.get('aside')
    expect(panel.attributes('aria-hidden')).toBe('true')
    expect(panel.attributes('inert')).toBeDefined()

    await wrapper.setProps({ open: true })
    expect(panel.attributes('aria-hidden')).toBeUndefined()
    expect(panel.attributes('inert')).toBeUndefined()
  })

  it('moves focus in when it opens, closes with Esc and gives focus back to Ask 6D AI', async () => {
    const ask = document.createElement('button')
    ask.className = 'ask-ai-button'
    document.body.append(ask)
    const wrapper = mountPanel()
    document.body.append(wrapper.element)
    await flushPromises()
    await wrapper.setProps({ open: false })
    await wrapper.setProps({ open: true })
    await flushPromises()
    expect(wrapper.element.contains(document.activeElement)).toBe(true)

    await wrapper.get('textarea').trigger('keydown', { key: 'Escape' })
    expect(wrapper.emitted('close')).toHaveLength(1)
    await wrapper.setProps({ open: false })
    await flushPromises()
    expect(document.activeElement).toBe(ask)
    wrapper.unmount()
  })
})
