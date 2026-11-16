export type CopilotProviderState =
  | 'provisioning'
  | 'admin_disabled'
  | 'disabled'
  | 'unsupported'
  | 'insufficient_resources'
  | 'provider_unavailable'
  | 'model_missing'
  | 'model_mismatch'
  | 'ready'

export interface CopilotModel {
  name: string
  digest: string
  sizeBytes: number
  parameterSize: string
  quantizationLevel: string
}

export interface CopilotLimits {
  maxMessages: number
  maxMessageBytes: number
  maxConversationBytes: number
  maxOutputTokens: number
  contextTokens: number
}

export interface CopilotStatus {
  enabled: boolean
  provider: 'ollama'
  state: CopilotProviderState
  ready: boolean
  configuredModel: string
  availableModels: CopilotModel[]
  version: string
  limits: CopilotLimits
  message: string
  retryAvailable: boolean
}

export type CopilotMessageRole = 'user' | 'assistant'

export interface CopilotMessageInput {
  role: CopilotMessageRole
  content: string
}

export interface CopilotChatResult {
  message: CopilotMessageInput & { role: 'assistant' }
  model: string
  doneReason: string
  usage: {
    promptTokens: number
    completionTokens: number
  }
  elapsedMs: number
}

export interface CopilotConversationMessage extends CopilotMessageInput {
  id: string
  delivery: 'complete' | 'pending' | 'failed'
}
