<script setup lang="ts">
import { t } from '@/i18n'
import { computed, inject, nextTick, onMounted, ref, watch } from 'vue'
import { routeLocationKey, routerKey } from 'vue-router'
import { RefreshCw } from '@lucide/vue'
import LanguageSelect from '@/components/LanguageSelect.vue'
import AlertDeliveryCard from '@/components/AlertDeliveryCard.vue'
import AppearanceSettings from '@/components/AppearanceSettings.vue'
import ConfigBackupCard from '@/components/ConfigBackupCard.vue'
import SystemSettingsCards from '@/components/SystemSettingsCards.vue'
import { useAccount } from '@/composables/use-account'
import { useDashboardCards } from '@/composables/use-dashboard-cards'
import { useHomePreferences } from '@/composables/use-home-preferences'
import { useRole } from '@/composables/use-role'
import { getCopilotStatus } from '@/services/copilot'
import { changePassword } from '@/services/settings'
import { roleName } from '@/utils/roles'
import type { CopilotStatus } from '@/types/copilot'

/*
 * Settings, UI 2.0 final design: six tabs. What the NAS can really do is
 * here to use; what the design shows but the NAS has no service for yet
 * (two-factor sign-in, push notifications, the hosted AI plan,
 * pairing, more users) keeps its place with a "Planned" mark and nothing
 * to press.
 */

type SettingsTab = 'profile' | 'general' | 'appearance' | 'notify' | 'ai' | 'system'
const ALL_TABS: Array<{ id: SettingsTab; name: string }> = [
  { id: 'profile', name: t('Profile and sign-in') },
  { id: 'general', name: t('General') },
  { id: 'appearance', name: t('Appearance') },
  { id: 'notify', name: t('Notifications') },
  { id: 'ai', name: '6D AI' },
  { id: 'system', name: t('System') },
]
// Members and guests have their own account and look; the rest is the administrator's.
const { role, restricted } = useRole()
const TABS = computed(() => ALL_TABS.filter((tab) => !restricted.value || tab.id === 'profile' || tab.id === 'appearance'))
const TAB_IDS = computed(() => TABS.value.map((tab) => tab.id))

// ?tab= opens a tab, and picking one keeps the address in step. The router is optional, so the page also works on its own.
const router = inject(routerKey, null)
const route = inject(routeLocationKey, null)
const tabFromAddress = (value: unknown): SettingsTab => (TAB_IDS.value.includes(value as SettingsTab) ? value as SettingsTab : 'profile')
const activeTab = ref<SettingsTab>(tabFromAddress(route?.query.tab))
watch(() => route?.query.tab, (tab) => {
  activeTab.value = tabFromAddress(tab)
})
watch(activeTab, (tab) => {
  if (!router || !route || tabFromAddress(route.query.tab) === tab) return
  void router.replace({ query: { tab } })
})

async function onTabKeydown(event: KeyboardEvent): Promise<void> {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const index = TAB_IDS.value.indexOf(activeTab.value)
  const next = event.key === 'Home' ? 0 : event.key === 'End' ? TAB_IDS.value.length - 1
    : (index + (event.key === 'ArrowRight' ? 1 : -1) + TAB_IDS.value.length) % TAB_IDS.value.length
  activeTab.value = TAB_IDS.value[next]
  await nextTick()
  document.getElementById(`settings-tab-${TAB_IDS.value[next]}`)?.focus()
}

/* ---------------- Profile and sign-in ---------------- */
const account = useAccount()
const accountName = computed(() => account.displayName.value || t('Administrator'))
const accountLine = computed(() => [account.profile.value?.username, roleName(role.value)].filter(Boolean).join(' · '))
const initial = computed(() => accountName.value.trim().charAt(0).toUpperCase() || 'A')

/** The shell owns the profile dialog, so that the header and the sidebar open the same one. */
function editProfile(): void {
  window.dispatchEvent(new CustomEvent('6dainas:edit-profile'))
}

const passwordOpen = ref(route?.query.change === 'password')
const currentPassword = ref('')
const newPassword = ref('')
const confirmation = ref('')
const submitting = ref(false)
const error = ref('')
const success = ref('')

async function togglePassword(): Promise<void> {
  passwordOpen.value = !passwordOpen.value
  error.value = ''
  if (!passwordOpen.value) return
  success.value = ''
  await nextTick()
  document.getElementById('reset-password-current')?.focus()
}

watch(() => route?.query.change, (change) => {
  if (change === 'password') passwordOpen.value = true
})

async function submitPassword(): Promise<void> {
  error.value = ''
  success.value = ''

  if (newPassword.value.length < 8) {
    error.value = t('The new password must contain at least 8 characters.')
    return
  }
  if (newPassword.value !== confirmation.value) {
    error.value = t('The new password and confirmation do not match.')
    return
  }

  submitting.value = true
  try {
    await changePassword(currentPassword.value, newPassword.value)
    currentPassword.value = ''
    newPassword.value = ''
    confirmation.value = ''
    passwordOpen.value = false
    success.value = t('Password updated successfully.')
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : t('Unable to update the password.')
  } finally {
    submitting.value = false
  }
}

/* ---------------- General ---------------- */
const { preferences, setHomePreference } = useHomePreferences()
const { cards, isShown, setShown } = useDashboardCards()

/* ---------------- 6D AI ---------------- */
const copilotStatus = ref<CopilotStatus | null>(null)
const copilotLoading = ref(false)
const copilotError = ref('')

const copilotState = computed<{ label: string; tone: 'ok' | 'warn' | 'bad' | 'muted'; mark: string }>(() => {
  if (copilotLoading.value && !copilotStatus.value) return { label: t('Checking'), tone: 'muted', mark: '…' }
  if (copilotError.value || !copilotStatus.value) return { label: t('Did not answer'), tone: 'bad', mark: '!' }
  const state = copilotStatus.value.state
  if (state === 'ready') return { label: t('In use'), tone: 'ok', mark: '✓' }
  if (state === 'provisioning') return { label: t('Setting up'), tone: 'warn', mark: '▲' }
  if (state === 'admin_disabled') return { label: t('Turned off by an administrator'), tone: 'muted', mark: '■' }
  if (state === 'unsupported') return { label: t('Not supported here'), tone: 'muted', mark: '■' }
  if (state === 'insufficient_resources') return { label: t('Needs more memory or storage'), tone: 'warn', mark: '▲' }
  if (state === 'provider_unavailable') return { label: t('Offline'), tone: 'bad', mark: '!' }
  if (state === 'model_missing') return { label: t('Model required'), tone: 'warn', mark: '▲' }
  if (state === 'model_mismatch') return { label: t('Model verification failed'), tone: 'bad', mark: '!' }
  return { label: t('Off'), tone: 'muted', mark: '■' }
})
const copilotRecoveryGuidance = computed(() => {
  const state = copilotStatus.value?.state
  if (!state || state === 'ready') return ''
  if (state === 'provisioning') return t('Provisioning is automatic. Keep the NAS powered on and refresh this status shortly.')
  if (state === 'admin_disabled') return t('A system administrator must re-enable managed local AI provisioning.')
  if (state === 'unsupported') return t('This platform cannot use the automatic managed local AI installation.')
  if (state === 'insufficient_resources') return t('Free the required memory or storage before retrying managed provisioning.')
  if (state === 'model_missing') return t('The trusted configured model must be provisioned before Copilot can answer.')
  if (state === 'model_mismatch') return t('The unverified model is blocked. Managed provisioning must restore the trusted digest.')
  if (state === 'provider_unavailable') return t('Check the managed local Ollama service before retrying.')
  return t('Managed local AI is disabled on this system.')
})
const localModel = computed(() => copilotStatus.value?.configuredModel || '')

function formatModelSize(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return t('Size unavailable')
  const gigabytes = value / (1024 ** 3)
  return gigabytes >= 1 ? t('{gigabytes} GB', { gigabytes: gigabytes.toFixed(1) }) : t('{value} MB', { value: (value / (1024 ** 2)).toFixed(0) })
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
    copilotError.value = reason instanceof Error ? reason.message : t('Unable to check the managed local AI service.')
  } finally {
    copilotLoading.value = false
  }
}

watch(restricted, () => { activeTab.value = tabFromAddress(activeTab.value) })

onMounted(() => {
  if (!restricted.value) void refreshCopilotStatus()
  if (!account.profile.value) void account.loadAccount().catch(() => undefined)
  if (passwordOpen.value) void nextTick(() => document.getElementById('reset-password-current')?.focus())
})
</script>

<template>
  <main class="dashboard-page">
    <div class="settings-v2">
      <header class="ui-title">
        <div>
          <h1>{{ t('Settings') }}</h1>
          <p>{{ t('Your account, how the app looks and what it tells you') }}</p>
        </div>
      </header>

      <div class="ui-tabs" role="tablist" :aria-label="t('Settings')">
        <button
          v-for="tab in TABS"
          :id="`settings-tab-${tab.id}`"
          :key="tab.id"
          type="button"
          role="tab"
          :aria-selected="activeTab === tab.id"
          :aria-controls="`settings-panel-${tab.id}`"
          :tabindex="activeTab === tab.id ? 0 : -1"
          @click="activeTab = tab.id"
          @keydown="onTabKeydown"
        >{{ tab.name }}</button>
      </div>

      <section v-show="activeTab === 'profile'" id="settings-panel-profile" role="tabpanel" aria-labelledby="settings-tab-profile" class="settings-panel">
        <div class="settings-grid two">
          <article class="ui-card" aria-labelledby="settings-profile-title">
            <div class="ui-card-head"><h2 id="settings-profile-title">{{ t('Profile') }}</h2></div>
            <div class="settings-profile">
              <span class="settings-avatar" aria-hidden="true">
                <img v-if="account.avatarUrl.value" :src="account.avatarUrl.value" alt="">
                <template v-else>{{ initial }}</template>
              </span>
              <div class="settings-profile-name"><strong>{{ accountName }}</strong><span>{{ accountLine }}</span></div>
              <button class="ui-button" type="button" @click="editProfile">{{ t('Edit') }}</button>
            </div>
          </article>

          <article class="ui-card" aria-labelledby="settings-signin-title">
            <div class="ui-card-head"><h2 id="settings-signin-title">{{ t('Sign-in and security') }}</h2></div>
            <dl class="ui-kv">
              <div>
                <dt>{{ t('Password') }}</dt>
                <dd><button class="ui-button" type="button" :aria-expanded="passwordOpen" aria-controls="settings-password-form" @click="togglePassword">{{ passwordOpen ? t('Cancel') : t('Change') }}</button></dd>
              </div>
            </dl>
            <form v-show="passwordOpen" id="settings-password-form" class="settings-form" @submit.prevent="submitPassword">
              <label for="reset-password-current">{{ t('Current password') }}</label>
              <input id="reset-password-current" v-model="currentPassword" type="password" required autocomplete="current-password">
              <label for="reset-password-new">{{ t('New password') }}</label>
              <input id="reset-password-new" v-model="newPassword" type="password" required minlength="8" autocomplete="new-password" aria-describedby="reset-password-help">
              <label for="reset-password-confirm">{{ t('Confirm new password') }}</label>
              <input id="reset-password-confirm" v-model="confirmation" type="password" required minlength="8" autocomplete="new-password">
              <p id="reset-password-help" class="ui-hint">{{ t('At least 8 characters.') }}</p>
              <p v-if="error" class="ui-banner bad" role="alert">{{ error }}</p>
              <button class="ui-button primary" type="submit" :disabled="submitting">{{ submitting ? t('Updating…') : t('Update password') }}</button>
            </form>
            <p v-if="success" class="ui-banner ok" role="status">{{ success }}</p>
            <dl class="ui-kv">
              <div><dt>{{ t('Two-factor sign-in (TOTP)') }}</dt><dd><span class="ui-pill muted">{{ t('Planned') }}</span></dd></div>
              <div v-if="!restricted"><dt>{{ t('Signed-in devices') }}</dt><dd><a class="ui-button" href="/ui-v2/#/admin/sessions">{{ t('Show') }}</a></dd></div>
            </dl>
          </article>
        </div>
      </section>

      <section v-if="!restricted" v-show="activeTab === 'general'" id="settings-panel-general" role="tabpanel" aria-labelledby="settings-tab-general" class="settings-panel">
        <div class="settings-grid two">
          <article class="ui-card" aria-labelledby="settings-language-title">
            <div class="ui-card-head"><h2 id="settings-language-title">{{ t('Language and region') }}</h2></div>
            <LanguageSelect />
            <dl class="ui-kv">
              <div><dt>{{ t('Clock') }}</dt><dd>{{ t('24-hour') }}</dd></div>
            </dl>
          </article>

          <SystemSettingsCards section="access" />

          <article class="ui-card" aria-labelledby="settings-home-title">
            <div class="ui-card-head"><h2 id="settings-home-title">{{ t('Home') }}</h2><span class="ui-card-note">{{ t('in this browser') }}</span></div>
            <dl class="ui-kv">
              <div>
                <dt id="settings-home-recommended">{{ t('Show recommended apps in the App Store') }}</dt>
                <dd class="settings-value">
                  <span>{{ preferences.recommendedApps ? t('on') : t('off') }}</span>
                  <button type="button" role="switch" class="ui-switch" :aria-checked="preferences.recommendedApps" aria-labelledby="settings-home-recommended" @click="setHomePreference('recommendedApps', !preferences.recommendedApps)"><span aria-hidden="true" /></button>
                </dd>
              </div>
              <div>
                <dt id="settings-home-notice">{{ t('Show the notice card in the sidebar') }}</dt>
                <dd class="settings-value">
                  <span>{{ preferences.sidebarNotice ? t('on') : t('off') }}</span>
                  <button type="button" role="switch" class="ui-switch" :aria-checked="preferences.sidebarNotice" aria-labelledby="settings-home-notice" @click="setHomePreference('sidebarNotice', !preferences.sidebarNotice)"><span aria-hidden="true" /></button>
                </dd>
              </div>
            </dl>
          </article>

          <article id="settings-dashboard-cards" class="ui-card" aria-labelledby="settings-dashboard-title">
            <div class="ui-card-head"><h2 id="settings-dashboard-title">{{ t('Dashboard cards') }}</h2><span class="ui-card-note">{{ t('show or hide') }}</span></div>
            <dl class="ui-kv">
              <div v-for="card in cards" :key="card.id">
                <dt :id="`settings-dashboard-${card.id}`">{{ card.label }}</dt>
                <dd class="settings-value">
                  <span>{{ isShown(card.id) ? t('on') : t('off') }}</span>
                  <button type="button" role="switch" class="ui-switch" :aria-checked="isShown(card.id)" :aria-labelledby="`settings-dashboard-${card.id}`" @click="setShown(card.id, !isShown(card.id))"><span aria-hidden="true" /></button>
                </dd>
              </div>
            </dl>
          </article>
        </div>
      </section>

      <section v-show="activeTab === 'appearance'" id="settings-panel-appearance" role="tabpanel" aria-labelledby="settings-tab-appearance" class="settings-panel">
        <AppearanceSettings />
      </section>

      <section v-if="!restricted" v-show="activeTab === 'notify'" id="settings-panel-notify" role="tabpanel" aria-labelledby="settings-tab-notify" class="settings-panel">
        <AlertDeliveryCard v-if="activeTab === 'notify'" />
        <div class="settings-grid two">
          <article class="ui-card" aria-labelledby="settings-channels-title">
            <div class="ui-card-head"><h2 id="settings-channels-title">{{ t('Channels') }}</h2></div>
            <dl class="ui-kv">
              <div><dt>{{ t('In-app') }}</dt><dd><span class="ui-pill ok">{{ t('✓ Always on') }}</span></dd></div>
              <div><dt>{{ t('Phone push') }}</dt><dd><span class="ui-pill muted">{{ t('Planned') }}</span></dd></div>
              <div><dt>{{ t('Desktop app') }}</dt><dd><span class="ui-pill muted">{{ t('Planned') }}</span></dd></div>
            </dl>
            <p class="ui-hint">{{ t('Alerts show in the bell and on the Alerts page as soon as the NAS reports them.') }}</p>
            <div class="settings-actions"><a class="ui-button" href="/ui-v2/#/alerts">{{ t('Open Alerts') }}</a></div>
          </article>
          <article class="ui-card" aria-labelledby="settings-delivery-title">
            <div class="ui-card-head"><h2 id="settings-delivery-title">{{ t('Delivery rules') }}</h2></div>
            <dl class="ui-kv">
              <div><dt>{{ t('Choose what each channel tells you') }}</dt><dd><span class="ui-pill muted">{{ t('Planned') }}</span></dd></div>
              <div><dt>{{ t('Quiet hours') }}</dt><dd><span class="ui-pill muted">{{ t('Planned') }}</span></dd></div>
              <div><dt>{{ t('Daily summary') }}</dt><dd><span class="ui-pill muted">{{ t('Planned') }}</span></dd></div>
            </dl>
            <p class="ui-hint">{{ t('In-app alerts have no rules: every alert is shown.') }}</p>
          </article>
        </div>
      </section>

      <section v-if="!restricted" v-show="activeTab === 'ai'" id="settings-panel-ai" role="tabpanel" aria-labelledby="settings-tab-ai" class="settings-panel" :aria-busy="copilotLoading">
        <article class="ui-card" aria-labelledby="settings-ai-where-title">
          <div class="ui-card-head"><h2 id="settings-ai-where-title">{{ t('Where 6D AI runs') }}</h2></div>
          <div class="settings-grid two">
            <div class="settings-option" :class="{ on: copilotStatus?.ready }">
              <div class="settings-option-head"><strong>{{ t('Local AI') }}</strong><span class="ui-pill" :class="copilotState.tone">{{ copilotState.mark }} {{ copilotState.label }}</span></div>
              <span>{{ t('On this NAS') }}{{ localModel ? ` · ${localModel}` : '' }}</span>
              <small>{{ t('Free. Nothing leaves the NAS. Answers are simpler.') }}</small>
            </div>
            <div class="settings-option planned">
              <div class="settings-option-head"><strong>{{ t('6D AI NAS plan') }}</strong><span class="ui-pill muted">{{ t('Planned') }}</span></div>
              <span>{{ t('A hosted model') }}</span>
              <small>{{ t('For harder questions. Not built yet: today every answer comes from Local AI.') }}</small>
            </div>
          </div>
          <p v-if="copilotError" class="ui-banner bad" role="alert">{{ copilotError }}</p>
          <p v-else class="ui-hint" role="status" aria-live="polite">{{ copilotStatus?.message || (copilotLoading ? t('Checking the local AI runtime…') : t('Local AI status is not available.')) }}</p>
          <div v-if="copilotRecoveryGuidance" class="ui-banner warn settings-recovery">
            <span>{{ copilotRecoveryGuidance }}<template v-if="copilotStatus?.retryAvailable"> {{ t('Safe local retry command:') }} <code>sudo 6dainas-ai-retry</code></template></span>
          </div>
        </article>

        <div class="settings-grid two">
          <article class="ui-card" aria-labelledby="settings-ai-runtime-title">
            <div class="ui-card-head"><h2 id="settings-ai-runtime-title">{{ t('Local AI runtime') }}</h2><span class="ui-card-note">{{ t('chat stays on this NAS') }}</span></div>
            <dl class="ui-kv">
              <div><dt>{{ t('Provider') }}</dt><dd>{{ t('Ollama · Local CPU') }}</dd></div>
              <div><dt>{{ t('Runtime') }}</dt><dd>{{ copilotStatus?.version ? `v${copilotStatus.version}` : t('Not reported') }}</dd></div>
              <div><dt>{{ t('Configured model') }}</dt><dd>{{ copilotStatus?.configuredModel || t('Not configured') }}</dd></div>
              <div><dt>{{ t('Output limit') }}</dt><dd>{{ copilotStatus?.limits.maxOutputTokens ? t('{maxOutputTokens} tokens', { maxOutputTokens: copilotStatus.limits.maxOutputTokens }) : t('Not reported') }}</dd></div>
              <div><dt>{{ t('Context limit') }}</dt><dd>{{ copilotStatus?.limits.contextTokens ? t('{contextTokens} tokens', { contextTokens: copilotStatus.limits.contextTokens }) : t('Not reported') }}</dd></div>
              <div><dt>{{ t('Conversation limit') }}</dt><dd>{{ copilotStatus?.limits.maxConversationBytes ? t('{maxConversationBytes} bytes', { maxConversationBytes: copilotStatus.limits.maxConversationBytes }) : t('Not reported') }}</dd></div>
            </dl>
            <div class="settings-actions">
              <button class="ui-button" type="button" data-action="refresh-ai" :disabled="copilotLoading" @click="refreshCopilotStatus">
                <RefreshCw :size="14" :class="{ spinning: copilotLoading }" aria-hidden="true" />{{ copilotLoading ? t('Checking…') : t('Refresh status') }}
              </button>
            </div>
          </article>

          <article class="ui-card" aria-labelledby="settings-ai-models-title">
            <div class="ui-card-head"><h2 id="settings-ai-models-title">{{ t('Local models and plan') }}</h2></div>
            <ul v-if="copilotStatus?.availableModels.length" class="settings-models">
              <li v-for="model in copilotStatus.availableModels" :key="model.name">
                <div><strong>{{ model.name }}</strong><span class="ui-pill ok">{{ t('✓ Installed') }}</span></div>
                <small>{{ t('{parameterSize} · {quantizationLevel} · {sizeBytes} · digest {digest}…', { parameterSize: model.parameterSize || t('Parameters not reported'), quantizationLevel: model.quantizationLevel || t('Quantization not reported'), sizeBytes: formatModelSize(model.sizeBytes), digest: model.digest.slice(0, 12) }) }}</small>
              </li>
            </ul>
            <p v-else class="ui-empty">{{ t('No local models were reported. Model provisioning is managed by 6DAiNAS-OS.') }}</p>
            <dl class="ui-kv">
              <div><dt>{{ t('6D AI NAS plan') }}</dt><dd><span class="ui-pill muted">{{ t('Planned') }}</span></dd></div>
            </dl>
            <div class="settings-actions"><a class="ui-button" href="/ui-v2/#/marketplace">{{ t('Open Marketplace') }}</a></div>
          </article>
        </div>
      </section>

      <section v-if="!restricted" v-show="activeTab === 'system'" id="settings-panel-system" role="tabpanel" aria-labelledby="settings-tab-system" class="settings-panel">
        <SystemSettingsCards section="system">
          <ConfigBackupCard />
          <div class="settings-grid two">
            <article class="ui-card" aria-labelledby="settings-pair-title">
              <div class="ui-card-head"><h2 id="settings-pair-title">{{ t('Pair a device') }}</h2><span class="ui-pill muted">{{ t('Planned') }}</span></div>
              <p class="ui-hint settings-lead">{{ t('The desktop and mobile apps will pair with a code shown here. Until then, reach this NAS from its address on your network.') }}</p>
              <div class="settings-actions"><a class="ui-button" href="/ui-v2/#/connect">{{ t('Open Connect') }}</a></div>
            </article>
            <article class="ui-card" aria-labelledby="settings-admin-title">
              <div class="ui-card-head"><h2 id="settings-admin-title">{{ t('Administration') }}</h2></div>
              <p class="ui-hint settings-lead">{{ t('Give other people their own account, and see who is signed in and what was changed.') }}</p>
              <div class="settings-actions"><a class="ui-button" href="/ui-v2/#/admin">{{ t('Open users and access') }}</a></div>
            </article>
          </div>
        </SystemSettingsCards>
      </section>
    </div>
  </main>
</template>
