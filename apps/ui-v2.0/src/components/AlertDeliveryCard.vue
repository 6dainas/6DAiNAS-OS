<script setup lang="ts">
import { dateLocale, t } from '@/i18n'
import { computed, onMounted, ref } from 'vue'
import {
  getAlertDelivery,
  saveAlertDelivery,
  sendTestAlert,
  type AlertChannel,
  type AlertDelivery,
  type AlertDeliverySettings,
  type MailSecurity,
} from '@/services/alert-delivery'

/* Settings > Notifications: where alerts go besides this app. */

const DEFAULT_PORTS: Record<MailSecurity, number> = { starttls: 587, tls: 465, none: 25 }

const saved = ref<AlertDelivery | null>(null)
const form = ref<AlertDeliverySettings | null>(null)
const recipients = ref('')
const loadError = ref('')
const saving = ref(false)
const testing = ref<AlertChannel | null>(null)
const result = ref<{ tone: 'ok' | 'bad'; text: string } | null>(null)

const busy = computed(() => saving.value || testing.value !== null)

/** What is in the form, as the server expects it. */
const edited = computed<AlertDeliverySettings | null>(() => form.value && {
  ...form.value,
  email: {
    ...form.value.email,
    port: Number(form.value.email.port) || 0,
    to: recipients.value.split(/[\s,;]+/).filter(Boolean),
  },
})
const changed = computed(() => JSON.stringify(edited.value) !== JSON.stringify(saved.value?.settings))

function message(reason: unknown, fallback: string): string {
  const text = reason instanceof Error && reason.message ? reason.message : fallback
  return `${text.charAt(0).toUpperCase()}${text.slice(1)}${/[.!?]$/.test(text) ? '' : '.'}`
}

function show(delivery: AlertDelivery): void {
  saved.value = delivery
  form.value = JSON.parse(JSON.stringify(delivery.settings)) as AlertDeliverySettings
  recipients.value = delivery.settings.email.to.join(', ')
}

async function load(): Promise<void> {
  loadError.value = ''
  try {
    show(await getAlertDelivery())
  } catch (reason) {
    loadError.value = message(reason, t('Unable to read the alert settings.'))
  }
}

function setSecurity(event: Event): void {
  if (!form.value) return
  const email = form.value.email
  const security = (event.target as HTMLSelectElement).value as MailSecurity
  // Follow the usual port, unless another one was typed.
  if (Number(email.port) === DEFAULT_PORTS[email.security]) email.port = DEFAULT_PORTS[security]
  email.security = security
}

async function save(): Promise<void> {
  if (!edited.value || busy.value) return
  saving.value = true
  result.value = null
  try {
    show(await saveAlertDelivery(edited.value))
    result.value = { tone: 'ok', text: t('Saved.') }
  } catch (reason) {
    result.value = { tone: 'bad', text: message(reason, t('Unable to save the alert settings.')) }
  } finally {
    saving.value = false
  }
}

async function test(channel: AlertChannel): Promise<void> {
  if (busy.value) return
  testing.value = channel
  result.value = null
  try {
    const delivery = await sendTestAlert(channel)
    if (saved.value) saved.value.status = delivery.status
    result.value = { tone: 'ok', text: channel === 'email' ? t('The mail server accepted the test email. Check the inbox.') : t('The webhook accepted the test alert.') }
  } catch (reason) {
    result.value = { tone: 'bad', text: t('Test failed. {reason}', { reason: message(reason, t('The alert could not be sent.')) }) }
  } finally {
    testing.value = null
  }
}

function when(value: string | null): string {
  return value ? new Date(value).toLocaleString(dateLocale()) : ''
}

onMounted(load)
</script>

<template>
  <article class="ui-card" aria-labelledby="settings-delivery-card-title" :aria-busy="busy">
    <div class="ui-card-head"><h2 id="settings-delivery-card-title">{{ t('Alerts by webhook and email') }}</h2><span class="ui-card-note">{{ t('also when nobody is signed in') }}</span></div>
    <div v-if="loadError" class="ui-banner bad" role="alert">
      <span>{{ loadError }}</span> <button class="ui-button" type="button" @click="load">{{ t('Try again') }}</button>
    </div>
    <p v-else-if="!form" class="ui-hint" role="status">{{ t('Reading the alert settings…') }}</p>
    <form v-else novalidate @submit.prevent="save">
      <dl class="ui-kv">
        <div>
          <dt id="alert-warnings">{{ t('Send warnings too, not only critical alerts') }}</dt>
          <dd class="settings-value">
            <span>{{ form.include_warnings ? t('on') : t('off') }}</span>
            <button type="button" role="switch" class="ui-switch" :aria-checked="form.include_warnings" aria-labelledby="alert-warnings" @click="form.include_warnings = !form.include_warnings"><span aria-hidden="true" /></button>
          </dd>
        </div>
      </dl>
      <div class="settings-grid two">
        <section v-for="channel in (['webhook', 'email'] as const)" :key="channel" :aria-labelledby="`alert-${channel}`">
          <dl class="ui-kv">
            <div>
              <dt :id="`alert-${channel}`">{{ channel === 'email' ? t('Email') : t('Webhook') }}</dt>
              <dd class="settings-value">
                <span>{{ form[channel].enabled ? t('on') : t('off') }}</span>
                <button type="button" role="switch" class="ui-switch" :aria-checked="form[channel].enabled" :aria-labelledby="`alert-${channel}`" @click="form[channel].enabled = !form[channel].enabled"><span aria-hidden="true" /></button>
              </dd>
            </div>
          </dl>
          <div v-if="channel === 'webhook'" class="settings-form">
            <label for="alert-webhook-url">{{ t('Address') }}</label>
            <input id="alert-webhook-url" v-model.trim="form.webhook.url" type="url" autocomplete="off" spellcheck="false" :placeholder="t('https://')">
            <p class="ui-hint">{{ t('Each alert is sent there as JSON (POST).') }}</p>
          </div>
          <div v-else class="settings-form">
            <label for="alert-email-to">{{ t('Send to') }}</label>
            <input id="alert-email-to" v-model="recipients" type="text" inputmode="email" autocomplete="off" :placeholder="t('you@example.com, …')">
            <label for="alert-email-from">{{ t('Sender address') }}</label>
            <input id="alert-email-from" v-model.trim="form.email.from" type="text" inputmode="email" autocomplete="off">
            <label for="alert-email-host">{{ t('Mail server (SMTP)') }}</label>
            <input id="alert-email-host" v-model.trim="form.email.host" type="text" autocomplete="off" spellcheck="false" :placeholder="t('smtp.example.com')">
            <label for="alert-email-security">{{ t('Connection') }}</label>
            <select id="alert-email-security" :value="form.email.security" @change="setSecurity">
              <option value="starttls">{{ t('STARTTLS') }}</option>
              <option value="tls">{{ t('TLS') }}</option>
              <option value="none">{{ t('Not encrypted (no sign-in)') }}</option>
            </select>
            <label for="alert-email-port">{{ t('Port') }}</label>
            <input id="alert-email-port" v-model="form.email.port" type="number" min="1" max="65535">
            <label for="alert-email-username">{{ t('User name') }}</label>
            <input id="alert-email-username" v-model.trim="form.email.username" type="text" autocomplete="off" spellcheck="false">
            <label for="alert-email-password">{{ t('Password') }}</label>
            <input id="alert-email-password" v-model="form.email.password" type="password" autocomplete="new-password" aria-describedby="alert-email-password-help">
            <p id="alert-email-password-help" class="ui-hint">{{ saved?.passwordSet ? t('A password is saved. Leave this empty to keep it.') : t('Many providers need an app password here.') }}</p>
          </div>
          <p v-if="saved?.status[channel].last_error" class="ui-banner bad">{{ t('Last failure, {last_error_at}: {last_error}', { last_error_at: when(saved.status[channel].last_error_at), last_error: saved.status[channel].last_error }) }}</p>
          <p v-else-if="saved?.status[channel].last_sent_at" class="ui-hint">{{ t('Last sent {last_sent_at}.', { last_sent_at: when(saved.status[channel].last_sent_at) }) }}</p>
          <div class="settings-actions">
            <button class="ui-button" type="button" :data-action="`test-${channel}`" :disabled="busy || changed" @click="test(channel)">{{ testing === channel ? t('Sending…') : t('Send test') }}</button>
          </div>
        </section>
      </div>
      <p v-if="result" class="ui-banner" :class="result.tone" :role="result.tone === 'bad' ? 'alert' : 'status'">{{ result.text }}</p>
      <div class="settings-actions">
        <button class="ui-button primary" type="submit" :disabled="busy || !changed">{{ saving ? t('Saving…') : t('Save') }}</button>
      </div>
      <p class="ui-hint">{{ changed ? t('Save first to send a test.') : t('An alert is sent once, and again when the problem is over.') }}</p>
    </form>
  </article>
</template>
