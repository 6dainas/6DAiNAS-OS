import { beforeEach, describe, expect, it, vi } from 'vitest'
import { apiRequest, ApiError } from './http'
import { getCopilotStatus, isCopilotCancellation, sendCopilotChat } from './copilot'

vi.mock('./http', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./http')>()
  return { ...actual, apiRequest: vi.fn() }
})

const statusPayload = {
  data: {
    enabled: true,
    provider: 'ollama',
    state: 'ready',
    ready: true,
    configured_model: 'gemma3:1b',
    available_models: [{
      name: 'gemma3:1b', digest: 'sha256:trusted', size_bytes: 854_000_000, parameter_size: '1B', quantization_level: 'Q4_K_M',
    }],
    version: '0.32.1',
    limits: { max_messages: 12, max_message_bytes: 2048, max_conversation_bytes: 3072, max_output_tokens: 256, context_tokens: 4096 },
    message: 'Managed Local Ollama CPU is ready.',
    retry_available: false,
  },
}

describe('copilot service', () => {
  beforeEach(() => vi.mocked(apiRequest).mockReset())

  it('parses the authenticated managed runtime status', async () => {
    vi.mocked(apiRequest).mockResolvedValue(statusPayload)

    await expect(getCopilotStatus()).resolves.toMatchObject({
      provider: 'ollama', state: 'ready', ready: true, configuredModel: 'gemma3:1b',
      limits: { maxMessages: 12, maxMessageBytes: 2048, maxConversationBytes: 3072, maxOutputTokens: 256, contextTokens: 4096 },
      retryAvailable: false,
      availableModels: [{ digest: 'sha256:trusted' }],
    })
    expect(apiRequest).toHaveBeenCalledWith('/v1/copilot/status', { timeoutMs: 15_000 })
  })

  it('fails closed when readiness contradicts the provider state', async () => {
    vi.mocked(apiRequest).mockResolvedValue({
      data: { ...statusPayload.data, state: 'model_missing', ready: true },
    })

    await expect(getCopilotStatus()).rejects.toThrow('readiness is inconsistent')
  })

  it.each([
    'provisioning',
    'admin_disabled',
    'disabled',
    'unsupported',
    'insufficient_resources',
    'provider_unavailable',
    'model_missing',
    'model_mismatch',
  ])('accepts the non-ready %s provision state without enabling chat', async (state) => {
    vi.mocked(apiRequest).mockResolvedValue({
      data: { ...statusPayload.data, state, ready: false, retry_available: true },
    })

    await expect(getCopilotStatus()).resolves.toMatchObject({ state, ready: false, retryAvailable: true })
  })

  it('sends bounded chat through the same-origin API with a 180 second timeout and caller signal', async () => {
    const controller = new AbortController()
    vi.mocked(apiRequest).mockResolvedValue({ data: {
      message: { role: 'assistant', content: 'Open the Storage page.' },
      model: 'gemma3:1b', done_reason: 'stop',
      usage: { prompt_tokens: 12, completion_tokens: 8 }, elapsed_ms: 2500,
    } })
    const messages = [{ role: 'user' as const, content: 'How do I inspect storage?' }]

    await expect(sendCopilotChat(messages, controller.signal)).resolves.toMatchObject({
      message: { role: 'assistant', content: 'Open the Storage page.' },
      usage: { promptTokens: 12, completionTokens: 8 },
    })
    expect(apiRequest).toHaveBeenCalledWith('/v1/copilot/chat', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ messages }), timeoutMs: 180_000, signal: controller.signal,
    }))
  })

  it('recognizes caller cancellation without treating a timeout as cancellation', () => {
    expect(isCopilotCancellation(new ApiError('cancelled', 499))).toBe(true)
    expect(isCopilotCancellation(new ApiError('timeout', 408))).toBe(false)
  })
})
