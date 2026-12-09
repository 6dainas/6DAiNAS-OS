<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Bot, CheckCircle2, Cloud, Cpu, Globe2, KeyRound, Mail, RefreshCw, ShieldAlert, WifiOff } from '@lucide/vue'
import AppearanceSettings from '@/components/AppearanceSettings.vue'
import SystemSettingsCards from '@/components/SystemSettingsCards.vue'
import { getCopilotStatus } from '@/services/copilot'
import { changePassword } from '@/services/settings'
import type { CopilotStatus } from '@/types/copilot'

const currentPassword = ref('')
const newPassword = ref('')
const confirmation = ref('')
const submitting = ref(false)
const error = ref('')
const success = ref('')
const copilotStatus = ref<CopilotStatus | null>(null)
const copilotLoading = ref(false)
const copilotError = ref('')

async function submitPassword(): Promise<void> {
  error.value = ''
  success.value = ''

  if (newPassword.value.length < 8) {
    error.value = 'The new password must contain at least 8 characters.'
    return
  }
  if (newPassword.value !== confirmation.value) {
    error.value = 'The new password and confirmation do not match.'
    return
  }

  submitting.value = true
  try {
    await changePassword(currentPassword.value, newPassword.value)
    currentPassword.value = ''
    newPassword.value = ''
    confirmation.value = ''
    success.value = 'Password updated successfully.'
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : 'Unable to update the password.'
  } finally {
    submitting.value = false
  }
}

const copilotStateLabel = computed(() => {
  if (copilotLoading.value && !copilotStatus.value) return 'CHECKING'
  if (copilotError.value || !copilotStatus.value) return 'ERROR'
  if (copilotStatus.value.state === 'ready') return 'READY'
  if (copilotStatus.value.state === 'provisioning') return 'PROVISIONING'
  if (copilotStatus.value.state === 'admin_disabled') return 'ADMIN DISABLED'
  if (copilotStatus.value.state === 'unsupported') return 'UNSUPPORTED'
  if (copilotStatus.value.state === 'insufficient_resources') return 'RESOURCES REQUIRED'
  if (copilotStatus.value.state === 'provider_unavailable') return 'OFFLINE'
  if (copilotStatus.value.state === 'model_missing') return 'MODEL REQUIRED'
  if (copilotStatus.value.state === 'model_mismatch') return 'MODEL VERIFICATION FAILED'
  return 'DISABLED'
})
const copilotStateClass = computed(() => copilotStatus.value?.ready ? 'live' : 'attention')
const copilotRecoveryGuidance = computed(() => {
  const state = copilotStatus.value?.state
  if (!state || state === 'ready') return ''
  if (state === 'provisioning') return 'Provisioning is automatic. Keep the NAS powered on and refresh this status shortly.'
  if (state === 'admin_disabled') return 'A system administrator must re-enable managed local AI provisioning.'
  if (state === 'unsupported') return 'This platform cannot use the automatic managed local AI installation.'
  if (state === 'insufficient_resources') return 'Free the required memory or storage before retrying managed provisioning.'
  if (state === 'model_missing') return 'The trusted configured model must be provisioned before Copilot can answer.'
  if (state === 'model_mismatch') return 'The unverified model is blocked. Managed provisioning must restore the trusted digest.'
  if (state === 'provider_unavailable') return 'Check the managed local Ollama service before retrying.'
  return 'Managed local AI is disabled on this system.'
})

function formatModelSize(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return 'Size unavailable'
  const gigabytes = value / (1024 ** 3)
  return gigabytes >= 1 ? `${gigabytes.toFixed(1)} GB` : `${(value / (1024 ** 2)).toFixed(0)} MB`
}

async function refreshCopilotStatus(): Promise<void> {
  if (copilotLoading.value) return
  copilotLoading.value = true
  copilotError.value = ''
  try {
    copilotStatus.value = await getCopilotStatus()
    window.dispatchEvent(new CustomEvent('6dainas:copilot-refresh'))
  } catch (reason) {
    copilotStatus.value = null
    copilotError.value = reason instanceof Error ? reason.message : 'Unable to check the managed local AI service.'
  } finally {
    copilotLoading.value = false
  }
}

const integrations = [
  { title: 'Email / SMTP', description: 'Outbound alerts, test messages and delivery status.', icon: Mail },
  { title: 'Domain control', description: 'Local domains, certificates and reverse-proxy routes.', icon: Globe2 },
  { title: 'Cloudflare', description: 'Tunnel, DNS and access-policy integration.', icon: Cloud },
]

onMounted(() => void refreshCopilotStatus())
</script>

<template>
  <main class="dashboard-page settings-page">
    <div class="settings-content">
      <header class="settings-heading">
        <div>
          <p>SYSTEM CONFIGURATION</p>
          <h1>Settings</h1>
          <span>Security, system and service connections for this 6DAiNAS system.</span>
        </div>
        <a href="/ui-v2/#/">Back to dashboard</a>
      </header>

      <section class="settings-grid">
        <article class="dashboard-card settings-card password-settings">
          <div class="settings-card-heading">
            <span><KeyRound :size="21" /></span>
            <div><h2>Reset password</h2><p>Uses the authenticated local user service.</p></div>
            <strong class="integration-status live"><CheckCircle2 :size="13" /> LIVE</strong>
          </div>
          <form @submit.prevent="submitPassword">
            <label>Current password<input id="reset-password-current" v-model="currentPassword" type="password" required autocomplete="current-password"></label>
            <label>New password<input v-model="newPassword" type="password" required minlength="8" autocomplete="new-password"></label>
            <label>Confirm new password<input v-model="confirmation" type="password" required minlength="8" autocomplete="new-password"></label>
            <p v-if="error" class="settings-message error" role="alert"><ShieldAlert :size="15" /> {{ error }}</p>
            <p v-if="success" class="settings-message success" role="status"><CheckCircle2 :size="15" /> {{ success }}</p>
            <button type="submit" :disabled="submitting">{{ submitting ? 'Updating…' : 'Update password' }}</button>
          </form>
        </article>

        <div class="integration-grid">
          <article class="dashboard-card settings-card integration-card ai-settings-card" :aria-busy="copilotLoading">
            <div class="settings-card-heading">
              <span><Bot :size="22" /></span>
              <div><h2>6D AI Copilot</h2><p>Managed Local Ollama CPU runtime. Chat stays between this UI and the authenticated 6DAiNAS API.</p></div>
              <strong class="integration-status" :class="copilotStateClass">
                <CheckCircle2 v-if="copilotStatus?.ready" :size="13" />
                <RefreshCw v-else-if="copilotStatus?.state === 'provisioning'" :size="13" :class="{ spinning: copilotLoading }" />
                <ShieldAlert v-else-if="['unsupported', 'insufficient_resources', 'model_missing', 'model_mismatch'].includes(copilotStatus?.state || '')" :size="13" />
                <WifiOff v-else :size="13" />
                {{ copilotStateLabel }}
              </strong>
            </div>

            <p v-if="copilotError" class="settings-message error" role="alert"><ShieldAlert :size="15" />{{ copilotError }}</p>
            <p v-else class="ai-settings-message" role="status" aria-live="polite">
              {{ copilotStatus?.message || (copilotLoading ? 'Checking the local AI runtime…' : 'Local AI status is not available.') }}
            </p>
            <div v-if="copilotRecoveryGuidance" class="ai-settings-recovery">
              <p>{{ copilotRecoveryGuidance }}</p>
              <p v-if="copilotStatus?.retryAvailable">Safe local retry command: <code>sudo 6dainas-ai-retry</code></p>
            </div>

            <dl class="ai-settings-facts">
              <div><dt>Provider</dt><dd><Cpu :size="14" /> Ollama · Local CPU</dd></div>
              <div><dt>Runtime</dt><dd>{{ copilotStatus?.version ? `v${copilotStatus.version}` : 'Not reported' }}</dd></div>
              <div><dt>Configured model</dt><dd>{{ copilotStatus?.configuredModel || 'Not configured' }}</dd></div>
              <div><dt>Output limit</dt><dd>{{ copilotStatus?.limits.maxOutputTokens ? `${copilotStatus.limits.maxOutputTokens} tokens` : 'Not reported' }}</dd></div>
              <div><dt>Context limit</dt><dd>{{ copilotStatus?.limits.contextTokens ? `${copilotStatus.limits.contextTokens} tokens` : 'Not reported' }}</dd></div>
              <div><dt>Conversation limit</dt><dd>{{ copilotStatus?.limits.maxConversationBytes ? `${copilotStatus.limits.maxConversationBytes} bytes` : 'Not reported' }}</dd></div>
            </dl>

            <div class="ai-settings-models">
              <strong>Models installed on this NAS</strong>
              <ul v-if="copilotStatus?.availableModels.length">
                <li v-for="model in copilotStatus.availableModels" :key="model.name">
                  <span>{{ model.name }}</span>
                  <small>{{ model.parameterSize || 'Parameters not reported' }} · {{ model.quantizationLevel || 'Quantization not reported' }} · {{ formatModelSize(model.sizeBytes) }} · digest {{ model.digest.slice(0, 12) }}…</small>
                </li>
              </ul>
              <p v-else>No local models were reported. Model provisioning is managed by 6DAiNAS-OS.</p>
            </div>

            <button type="button" :disabled="copilotLoading" @click="refreshCopilotStatus">
              <RefreshCw :size="15" :class="{ spinning: copilotLoading }" />{{ copilotLoading ? 'Checking…' : 'Refresh local AI status' }}
            </button>
          </article>

          <article v-for="integration in integrations" :key="integration.title" class="dashboard-card settings-card integration-card">
            <component :is="integration.icon" :size="23" />
            <h2>{{ integration.title }}</h2>
            <p>{{ integration.description }}</p>
            <span class="integration-status"><ShieldAlert :size="13" /> BACKEND REQUIRED</span>
            <button type="button" disabled title="This integration needs a server-side API before it can be enabled">Configure</button>
          </article>
        </div>
      </section>

      <AppearanceSettings />
      <SystemSettingsCards />
    </div>
  </main>
</template>
