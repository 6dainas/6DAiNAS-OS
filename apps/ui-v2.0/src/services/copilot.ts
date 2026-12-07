import { apiRequest, ApiError } from './http'
import type {
  CopilotChatResult,
  CopilotLimits,
  CopilotMessageInput,
  CopilotModel,
  CopilotProviderState,
  CopilotStatus,
} from '@/types/copilot'

interface ApiEnvelope<T> {
  data: T
}

const providerStates = new Set<CopilotProviderState>([
  'provisioning',
  'admin_disabled',
  'disabled',
  'unsupported',
  'insufficient_resources',
  'provider_unavailable',
  'model_missing',
  'model_mismatch',
  'ready',
])

function record(value: unknown, label: string): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error(`${label} is invalid.`)
  return value as Record<string, unknown>
}

function text(value: unknown, label: string, allowEmpty = false): string {
  if (typeof value !== 'string' || (!allowEmpty && !value.trim())) throw new Error(`${label} is invalid.`)
  return value
}

function boolean(value: unknown, label: string): boolean {
  if (typeof value !== 'boolean') throw new Error(`${label} is invalid.`)
  return value
}

function nonNegativeNumber(value: unknown, label: string): number {
  if (typeof value !== 'number' || !Number.isFinite(value) || value < 0) throw new Error(`${label} is invalid.`)
  return value
}

function positiveInteger(value: unknown, label: string): number {
  const parsed = nonNegativeNumber(value, label)
  if (!Number.isInteger(parsed) || parsed < 1) throw new Error(`${label} is invalid.`)
  return parsed
}

function parseModel(value: unknown): CopilotModel {
  const model = record(value, 'Copilot model')
  return {
    name: text(model.name, 'Copilot model name'),
    digest: text(model.digest, 'Copilot model digest'),
    sizeBytes: nonNegativeNumber(model.size_bytes, 'Copilot model size'),
    parameterSize: text(model.parameter_size, 'Copilot parameter size', true),
    quantizationLevel: text(model.quantization_level, 'Copilot quantization level', true),
  }
}

function parseLimits(value: unknown): CopilotLimits {
  const limits = record(value, 'Copilot limits')
  return {
    maxMessages: positiveInteger(limits.max_messages, 'Copilot message limit'),
    maxMessageBytes: positiveInteger(limits.max_message_bytes, 'Copilot per-message limit'),
    maxConversationBytes: positiveInteger(limits.max_conversation_bytes, 'Copilot conversation limit'),
    maxOutputTokens: positiveInteger(limits.max_output_tokens, 'Copilot output limit'),
    contextTokens: positiveInteger(limits.context_tokens, 'Copilot context limit'),
  }
}

function parseStatus(payload: unknown): CopilotStatus {
  const envelope = record(payload, 'Copilot status response')
  const data = record(envelope.data, 'Copilot status data')
  const rawState = text(data.state, 'Copilot provider state')
  if (!providerStates.has(rawState as CopilotProviderState)) throw new Error('Copilot provider state is unsupported.')
  if (data.provider !== 'ollama') throw new Error('Copilot provider is unsupported.')

  const state = rawState as CopilotProviderState
  const ready = boolean(data.ready, 'Copilot readiness')
  const configuredModel = text(data.configured_model, 'Configured Copilot model', true)
  if (ready !== (state === 'ready') || (ready && !configuredModel.trim())) {
    throw new Error('Copilot readiness is inconsistent.')
  }

  return {
    enabled: boolean(data.enabled, 'Copilot enabled state'),
    provider: 'ollama',
    state,
    ready,
    configuredModel,
    availableModels: Array.isArray(data.available_models) ? data.available_models.map(parseModel) : [],
    version: text(data.version, 'Ollama version', true),
    limits: parseLimits(data.limits),
    message: typeof data.message === 'string' ? data.message : '',
    retryAvailable: boolean(data.retry_available, 'Copilot retry availability'),
  }
}

function parseChatResult(payload: unknown): CopilotChatResult {
  const envelope = record(payload, 'Copilot chat response')
  const data = record(envelope.data, 'Copilot chat data')
  const message = record(data.message, 'Copilot chat message')
  const usage = record(data.usage, 'Copilot chat usage')
  if (message.role !== 'assistant') throw new Error('Copilot returned an invalid message role.')

  return {
    message: { role: 'assistant', content: text(message.content, 'Copilot response content') },
    model: text(data.model, 'Copilot response model'),
    doneReason: text(data.done_reason, 'Copilot completion reason', true),
    usage: {
      promptTokens: nonNegativeNumber(usage.prompt_tokens, 'Copilot prompt token count'),
      completionTokens: nonNegativeNumber(usage.completion_tokens, 'Copilot completion token count'),
    },
    elapsedMs: nonNegativeNumber(data.elapsed_ms, 'Copilot response duration'),
  }
}

export async function getCopilotStatus(): Promise<CopilotStatus> {
  const response = await apiRequest<ApiEnvelope<unknown>>('/v1/copilot/status', { timeoutMs: 15_000 })
  return parseStatus(response)
}

export async function sendCopilotChat(messages: CopilotMessageInput[], signal?: AbortSignal): Promise<CopilotChatResult> {
  const response = await apiRequest<ApiEnvelope<unknown>>('/v1/copilot/chat', {
    method: 'POST',
    body: JSON.stringify({ messages }),
    timeoutMs: 180_000,
    signal,
  })
  return parseChatResult(response)
}

export function isCopilotCancellation(reason: unknown): boolean {
  return reason instanceof ApiError && reason.status === 499
}
