<script setup lang="ts">
import { dateLocale, t } from '@/i18n'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  AlertTriangle,
  Bot,
  CheckCircle2,
  ChevronRight,
  ChevronUp,
  CircleStop,
  RefreshCw,
  Send,
  Sparkles,
  Trash2,
  WifiOff,
  X,
} from '@lucide/vue'
import AppIcon from './AppIcon.vue'
import { getCopilotStatus, isCopilotCancellation, sendCopilotChat } from '@/services/copilot'
import type { CopilotConversationMessage, CopilotMessageInput, CopilotStatus } from '@/types/copilot'
import type { QuickAction, SystemInsight } from '@/types/dashboard'

const props = defineProps<{
  open: boolean
  userName: string
  quickActions: QuickAction[]
  systemInsights: SystemInsight[]
}>()

const emit = defineEmits<{
  close: []
}>()

const status = ref<CopilotStatus | null>(null)
const statusLoading = ref(false)
const statusError = ref('')
const draft = ref('')
const messages = ref<CopilotConversationMessage[]>([])
const sending = ref(false)
const chatError = ref('')
const chatNotice = ref('')
const conversationLog = ref<HTMLOListElement | null>(null)
const panel = ref<HTMLElement | null>(null)
let activeRequest: AbortController | null = null
let messageSequence = 0

const fallbackMessageLimit = 12
const fallbackMessageBytes = 2_048
const fallbackConversationBytes = 3_072

const quickActionPrompts: Record<string, string> = {
  [t('Show storage usage')]: 'Explain how I can inspect storage usage in 6DAiNAS-OS and recognize capacity risks. You do not have live telemetry, so give read-only guidance only.',
  [t('Check system health')]: 'Explain how I can check system health in 6DAiNAS-OS and interpret common warning signs. You do not have live telemetry, so give read-only guidance only.',
  [t('Find large files')]: 'Explain safe, read-only steps I can use to find large files on this NAS without deleting anything.',
  [t('Recommend apps')]: 'Suggest a few lightweight NAS application categories and explain how I should verify compatibility before installing anything. You do not have live inventory data.',
}

const ready = computed(() => status.value?.ready === true && status.value.state === 'ready')
const canCompose = computed(() => ready.value && !sending.value && !statusLoading.value)
const maximumDraftCharacters = computed(() => status.value?.limits.maxMessageBytes ?? fallbackMessageBytes)
const visibleState = computed<'checking' | 'ready' | 'offline' | 'missing-model' | 'model-mismatch' | 'provisioning' | 'busy' | 'error' | 'disabled' | 'admin-disabled' | 'unsupported' | 'insufficient-resources'>(() => {
  if (sending.value) return 'busy'
  if (statusLoading.value && !status.value) return 'checking'
  if (statusError.value || !status.value) return 'error'
  if (status.value.state === 'ready') return 'ready'
  if (status.value.state === 'provisioning') return 'provisioning'
  if (status.value.state === 'admin_disabled') return 'admin-disabled'
  if (status.value.state === 'unsupported') return 'unsupported'
  if (status.value.state === 'insufficient_resources') return 'insufficient-resources'
  if (status.value.state === 'provider_unavailable') return 'offline'
  if (status.value.state === 'model_missing') return 'missing-model'
  if (status.value.state === 'model_mismatch') return 'model-mismatch'
  return 'disabled'
})
const stateLabel = computed(() => ({
  checking: t('CHECKING'),
  ready: t('READY'),
  offline: t('OFFLINE'),
  'missing-model': t('MODEL REQUIRED'),
  'model-mismatch': t('MODEL VERIFICATION FAILED'),
  provisioning: t('PROVISIONING'),
  busy: t('BUSY'),
  error: t('ERROR'),
  disabled: t('DISABLED'),
  'admin-disabled': t('ADMIN DISABLED'),
  unsupported: t('UNSUPPORTED'),
  'insufficient-resources': t('RESOURCES REQUIRED'),
})[visibleState.value])
const stateDescription = computed(() => {
  if (statusError.value) return statusError.value
  if (!status.value) return t('Checking the managed local AI runtime.')
  if (status.value.message) return status.value.message
  if (status.value.state === 'ready') return t('Local Ollama CPU · {configuredModel}', { configuredModel: status.value.configuredModel })
  if (status.value.state === 'provisioning') return t('6DAiNAS-OS is provisioning the managed local AI runtime.')
  if (status.value.state === 'admin_disabled') return t('A system administrator disabled managed local AI provisioning.')
  if (status.value.state === 'unsupported') return t('This platform is not supported by the managed local AI runtime.')
  if (status.value.state === 'insufficient_resources') return t('This system does not meet the managed local AI resource requirements.')
  if (status.value.state === 'provider_unavailable') return t('The managed local Ollama service is not reachable.')
  if (status.value.state === 'model_missing') return t('The configured model {configuredModel} is not installed.', { configuredModel: status.value.configuredModel || '' }).trim()
  if (status.value.state === 'model_mismatch') return t('The installed model did not match its trusted release digest.')
  return t('The managed local Copilot service is disabled.')
})
const recoveryGuidance = computed(() => {
  if (!status.value || ready.value) return ''
  if (status.value.state === 'provisioning') return t('Provisioning is automatic. Keep this system powered on, then refresh the status.')
  if (status.value.state === 'admin_disabled') return t('Ask the system administrator to re-enable managed local AI provisioning.')
  if (status.value.state === 'unsupported') return t('Managed local AI cannot be installed automatically on this platform.')
  if (status.value.state === 'insufficient_resources') return t('Free the required memory or storage, then retry provisioning if the system allows it.')
  if (status.value.state === 'model_missing') return t('The trusted managed model must be provisioned before chat can start.')
  if (status.value.state === 'model_mismatch') return t('The unverified model is blocked. Retry managed provisioning to restore the trusted model.')
  if (status.value.state === 'provider_unavailable') return t('Check the local Ollama service, then refresh this status.')
  return t('Managed local AI is disabled on this system.')
})
const promptPlaceholder = computed(() => {
  if (ready.value) return sending.value ? t('Waiting for the local model…') : t('Ask about your NAS…')
  if (visibleState.value === 'missing-model') return t('A local model is required')
  if (visibleState.value === 'offline') return t('Local Ollama is offline')
  return t('Copilot is unavailable')
})

function messageId(role: CopilotMessageInput['role']): string {
  messageSequence += 1
  return `${role}-${messageSequence}`
}

function byteLength(value: string): number {
  return new TextEncoder().encode(value).byteLength
}

function conversationByteLength(value: CopilotMessageInput[]): number {
  return value.reduce((total, message) => total + byteLength(message.content), 0)
}

function stripLeadingAssistant(value: CopilotMessageInput[]): void {
  while (value[0]?.role === 'assistant') value.shift()
}

function boundedInputs(value: CopilotMessageInput[]): CopilotMessageInput[] {
  const maxMessages = status.value?.limits.maxMessages ?? fallbackMessageLimit
  const maxBytes = status.value?.limits.maxConversationBytes ?? fallbackConversationBytes
  const bounded = value.slice(-maxMessages).map((message) => ({ role: message.role, content: message.content }))

  stripLeadingAssistant(bounded)

  while (bounded.length > 1 && conversationByteLength(bounded) > maxBytes) {
    bounded.shift()
    stripLeadingAssistant(bounded)
  }
  if (conversationByteLength(bounded) > maxBytes) {
    throw new Error(t('This question exceeds the local Copilot conversation limit.'))
  }
  return bounded
}

function appendMessage(message: CopilotMessageInput, delivery: CopilotConversationMessage['delivery'] = 'complete'): string {
  const maxMessages = status.value?.limits.maxMessages ?? fallbackMessageLimit
  const id = messageId(message.role)
  const next = [...messages.value, { ...message, id, delivery }].slice(-maxMessages)
  while (next[0]?.role === 'assistant' && next.length > 1) next.shift()
  messages.value = next
  return id
}

function completedConversation(): CopilotMessageInput[] {
  const normalized: CopilotMessageInput[] = []
  for (const message of messages.value) {
    if (message.delivery === 'failed') continue
    const expectedRole = normalized.length % 2 === 0 ? 'user' : 'assistant'
    if (message.role === expectedRole) normalized.push({ role: message.role, content: message.content })
  }
  return normalized
}

function setDelivery(id: string, delivery: CopilotConversationMessage['delivery']): void {
  messages.value = messages.value.map((message) => message.id === id ? { ...message, delivery } : message)
}

async function scrollConversationToEnd(): Promise<void> {
  await nextTick()
  if (conversationLog.value) conversationLog.value.scrollTop = conversationLog.value.scrollHeight
}

async function refreshStatus(): Promise<void> {
  if (statusLoading.value || sending.value) return
  statusLoading.value = true
  statusError.value = ''
  try {
    status.value = await getCopilotStatus()
  } catch (reason) {
    status.value = null
    statusError.value = reason instanceof Error ? reason.message : t('Unable to check the local Copilot service.')
  } finally {
    statusLoading.value = false
  }
}

async function sendPrompt(promptOverride?: string): Promise<void> {
  if (!canCompose.value) return
  const prompt = (promptOverride ?? draft.value).trim()
  if (!prompt) return

  chatError.value = ''
  chatNotice.value = ''
  const maxMessageBytes = status.value?.limits.maxMessageBytes ?? fallbackMessageBytes
  if (byteLength(prompt) > maxMessageBytes) {
    chatError.value = t('This question exceeds the {maxMessageBytes} byte local Copilot message limit.', { maxMessageBytes: maxMessageBytes.toLocaleString(dateLocale()) })
    return
  }
  const prospective = [...completedConversation(), { role: 'user' as const, content: prompt }]
  let requestMessages: CopilotMessageInput[]
  try {
    requestMessages = boundedInputs(prospective)
  } catch (reason) {
    chatError.value = reason instanceof Error ? reason.message : t('The question is too large to send.')
    return
  }

  const userMessageId = appendMessage({ role: 'user', content: prompt }, 'pending')
  draft.value = ''
  sending.value = true
  activeRequest = new AbortController()
  await scrollConversationToEnd()

  try {
    const result = await sendCopilotChat(requestMessages, activeRequest.signal)
    setDelivery(userMessageId, 'complete')
    appendMessage(result.message)
  } catch (reason) {
    setDelivery(userMessageId, 'failed')
    if (isCopilotCancellation(reason)) chatNotice.value = t('Local response cancelled.')
    else chatError.value = reason instanceof Error ? reason.message : t('The local Copilot could not answer this question.')
  } finally {
    sending.value = false
    activeRequest = null
    await scrollConversationToEnd()
  }
}

function handlePromptKeydown(event: KeyboardEvent): void {
  if (event.key !== 'Enter' || event.shiftKey || event.isComposing) return
  event.preventDefault()
  void sendPrompt()
}

function cancelResponse(): void {
  activeRequest?.abort()
}

function clearConversation(): void {
  if (sending.value) return
  messages.value = []
  chatError.value = ''
  chatNotice.value = t('Conversation cleared.')
}

function runQuickAction(action: QuickAction): void {
  const prompt = quickActionPrompts[action.label]
  if (!prompt || !canCompose.value) return
  draft.value = prompt
  void sendPrompt(prompt)
}

function externalRefresh(): void {
  void refreshStatus()
}

watch(() => props.open, (open, wasOpen) => {
  if (open && !wasOpen) {
    void refreshStatus()
    void nextTick(() => {
      const box = panel.value?.querySelector<HTMLElement>('#copilot-question:not(:disabled)')
      ;(box ?? panel.value?.querySelector<HTMLElement>('.mobile-copilot-close'))?.focus({ preventScroll: true })
    })
  }
  // Give focus back only if the panel had it. Safari leaves it on the body after a click on a button.
  const active = document.activeElement
  if (!open && wasOpen && (active === document.body || panel.value?.contains(active))) void nextTick(() => {
    document.querySelector<HTMLElement>('.ask-ai-button')?.focus({ preventScroll: true })
  })
})

onMounted(() => {
  window.addEventListener('6dainas:copilot-refresh', externalRefresh)
  void refreshStatus()
})
onBeforeUnmount(() => {
  activeRequest?.abort()
  window.removeEventListener('6dainas:copilot-refresh', externalRefresh)
})
</script>

<template>
  <aside
    ref="panel"
    class="copilot-panel glass-panel"
    :class="{ open }"
    aria-label="6D AI Copilot"
    :aria-hidden="open ? undefined : 'true'"
    :inert="open ? undefined : true"
    @keydown.esc.stop="emit('close')"
  >
    <div class="copilot-heading">
      <div class="copilot-brand"><Sparkles :size="17" /><strong>6D AI Copilot</strong><span>{{ t('LOCAL') }}</span></div>
      <button class="icon-button desktop-collapse" type="button" :aria-label="t('Collapse AI Copilot')" @click="emit('close')"><ChevronUp :size="17" /></button>
      <button class="icon-button mobile-copilot-close" type="button" :aria-label="t('Close AI Copilot')" @click="emit('close')"><X :size="19" /></button>
    </div>

    <div class="copilot-runtime-status" :class="visibleState" role="status" aria-live="polite">
      <CheckCircle2 v-if="visibleState === 'ready'" :size="16" />
      <WifiOff v-else-if="['offline', 'disabled', 'admin-disabled'].includes(visibleState)" :size="16" />
      <AlertTriangle v-else-if="['missing-model', 'model-mismatch', 'unsupported', 'insufficient-resources', 'error'].includes(visibleState)" :size="16" />
      <RefreshCw v-else :size="16" :class="{ spinning: statusLoading || sending }" />
      <div><strong>{{ stateLabel }}</strong><span>{{ stateDescription }}</span></div>
      <button type="button" :disabled="statusLoading || sending" :aria-label="t('Refresh local Copilot status')" @click="refreshStatus"><RefreshCw :size="15" /></button>
    </div>

    <div v-if="!ready && recoveryGuidance" class="copilot-recovery">
      <p>{{ recoveryGuidance }}</p>
      <p v-if="status?.retryAvailable">{{ t('Safe local retry command:') }} <code>sudo 6dainas-ai-retry</code></p>
      <a href="/ui-v2/#/settings">{{ t('View local AI settings') }}</a>
    </div>

    <div v-if="!messages.length" class="copilot-welcome">
      <div class="copilot-orb"><Sparkles :size="25" /></div>
      <h2>{{ t('Hello, {userName}! 👋', { userName }) }}</h2>
      <p v-if="ready">{{ t('Your managed Ollama model runs locally on this NAS. Responses may be inaccurate, so verify important guidance.') }}</p>
      <p v-else>{{ stateDescription }}</p>
    </div>

    <ol
      v-else
      ref="conversationLog"
      class="copilot-conversation"
      role="log"
      :aria-label="t('Copilot conversation')"
      aria-live="polite"
      aria-relevant="additions text"
    >
      <li v-for="message in messages" :key="message.id" class="copilot-message" :class="[message.role, message.delivery]">
        <span class="copilot-message-avatar" aria-hidden="true"><Bot v-if="message.role === 'assistant'" :size="15" /><strong v-else>{{ t('YOU') }}</strong></span>
        <div>
          <strong class="sr-only">{{ message.role === 'assistant' ? '6D AI Copilot' : t('You') }}:</strong><p>{{ message.content }}</p>
          <small v-if="message.delivery === 'failed'">{{ t('No response was received. This message is excluded from later context.') }}</small>
        </div>
      </li>
      <li v-if="sending" class="copilot-message assistant pending" role="status">
        <span class="copilot-message-avatar" aria-hidden="true"><Bot :size="15" /></span>
        <div><p><RefreshCw :size="13" class="spinning" /> {{ t('Generating locally…') }}</p></div>
      </li>
    </ol>

    <p v-if="chatError" class="copilot-feedback error" role="alert"><AlertTriangle :size="14" />{{ chatError }}</p>
    <p v-else-if="chatNotice" class="copilot-feedback" role="status"><CheckCircle2 :size="14" />{{ chatNotice }}</p>

    <form class="copilot-prompt" @submit.prevent="sendPrompt()">
      <label class="sr-only" for="copilot-question">{{ t('Ask the AI Copilot about your NAS') }}</label>
      <textarea
        id="copilot-question"
        v-model="draft"
        rows="3"
        :maxlength="maximumDraftCharacters"
        :disabled="!ready || sending"
        :placeholder="promptPlaceholder"
        @keydown="handlePromptKeydown"
      />
      <button v-if="sending" class="copilot-cancel" type="button" :aria-label="t('Cancel local response')" @click="cancelResponse"><CircleStop :size="18" /></button>
      <button v-else class="copilot-send" type="submit" :disabled="!canCompose || !draft.trim()" :aria-label="t('Send question')"><Send :size="17" /></button>
    </form>

    <div class="copilot-chat-actions">
      <small>{{ status?.configuredModel || t('Managed Local Ollama CPU') }}</small>
      <button type="button" :disabled="!messages.length || sending" @click="clearConversation"><Trash2 :size="14" /> {{ t('Clear chat') }}</button>
    </div>

    <div class="quick-actions" :aria-label="t('Copilot quick questions')">
      <button
        v-for="action in quickActions"
        :key="action.label"
        type="button"
        :disabled="!canCompose || !quickActionPrompts[action.label]"
        @click="runQuickAction(action)"
      >
        <AppIcon :name="action.icon" :size="17" />
        <span>{{ action.label }}</span>
        <ChevronRight :size="16" />
      </button>
    </div>

    <div class="system-insights">
      <h3>{{ t('System Insight') }}</h3>
      <article v-for="insight in systemInsights" :key="insight.title">
        <span class="system-insight-icon" :class="`tone-${insight.tone}`"><AppIcon :name="insight.icon" :size="18" /></span>
        <div><strong>{{ insight.title }}</strong><p>{{ insight.description }}</p></div>
      </article>
    </div>
  </aside>
</template>
