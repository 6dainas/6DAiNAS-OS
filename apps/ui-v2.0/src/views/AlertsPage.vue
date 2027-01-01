<script setup lang="ts">
import { t } from '@/i18n'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { AlertTriangle, CheckCheck, RefreshCw, X } from '@lucide/vue'
import { useAlertReadState } from '@/composables/use-alert-read-state'
import { useAlerts } from '@/composables/use-alerts'
import { useModalFocus } from '@/composables/use-modal-focus'
import { alertsService } from '@/services/alerts'
import type { AlertCategory, AlertSeverity, SystemAlert } from '@/types/alerts'
import { SEVERITY, TOPICS, alertDestination, alertWhen } from '@/utils/alerts'

/*
 * Alerts, UI 2.0 final design: one list, newest first, of what the NAS
 * reports now and the events it stored. Unread is kept on this browser.
 * A stored event can be dismissed, which deletes it on the NAS, so that
 * asks first. A current condition cannot be dismissed: it goes when the
 * cause does.
 */

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, loading, refreshing, error, refreshAlerts, startAlertsPolling, stopAlertsPolling } = useAlerts()
const { isRead, markRead, unreadOf } = useAlertReadState()

const severity = ref<'all' | AlertSeverity>('all')
const topic = ref<'all' | AlertCategory>('all')
const pendingDismiss = ref<SystemAlert | null>(null)
const dismissing = ref(false)
const failure = ref('')
const notice = ref('')
const dismissDialog = ref<HTMLElement | null>(null)

const alerts = computed(() => snapshot.value?.alerts ?? [])
const unreadCount = computed(() => unreadOf(alerts.value).length)
const counts = computed(() => ({
  all: alerts.value.length,
  critical: alerts.value.filter((alert) => alert.severity === 'critical').length,
  warning: alerts.value.filter((alert) => alert.severity === 'warning').length,
  info: alerts.value.filter((alert) => alert.severity === 'info').length,
}))
const severities: Array<{ id: 'all' | AlertSeverity; name: string }> = [
  { id: 'all', name: t('All') },
  { id: 'critical', name: t('Critical') },
  { id: 'warning', name: t('Warning') },
  { id: 'info', name: t('Info') },
]
const topics = computed(() => (Object.keys(TOPICS) as AlertCategory[]).filter((id) => alerts.value.some((alert) => alert.category === id)))

const terms = computed(() => props.searchQuery.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean))
const visibleAlerts = computed(() => alerts.value.filter((alert) => {
  if (severity.value !== 'all' && alert.severity !== severity.value) return false
  if (topic.value !== 'all' && alert.category !== topic.value) return false
  const text = `${alert.title} ${alert.message} ${TOPICS[alert.category]} ${SEVERITY[alert.severity].name}`.toLocaleLowerCase()
  return terms.value.every((term) => text.includes(term))
}))

const summary = computed(() => {
  const current = snapshot.value
  if (!current) return ''
  const line = t('{unreadCount} unread · newest first', { unreadCount: unreadCount.value })
  return current.countsComplete ? line : t('{line} · some sources did not answer', { line })
})

function markAllRead(): void {
  markRead(alerts.value.map((alert) => alert.id))
}

function requestDismiss(alert: SystemAlert): void {
  failure.value = ''
  pendingDismiss.value = alert
}

function closeDismiss(): void {
  if (!dismissing.value) pendingDismiss.value = null
}

async function confirmDismiss(): Promise<void> {
  const alert = pendingDismiss.value
  if (!alert || dismissing.value) return
  dismissing.value = true
  failure.value = ''
  notice.value = ''
  try {
    await alertsService.dismiss(alert.id)
    notice.value = t('“{title}” was dismissed.', { title: alert.title })
    pendingDismiss.value = null
    await refreshAlerts(true)
  } catch (reason) {
    failure.value = reason instanceof Error ? reason.message : t('The event could not be dismissed.')
  } finally {
    dismissing.value = false
  }
}

useModalFocus(computed(() => Boolean(pendingDismiss.value)), dismissDialog, closeDismiss, {
  canClose: () => !dismissing.value,
  initialFocus: '[data-modal-initial-focus]',
})

onMounted(startAlertsPolling)
onBeforeUnmount(stopAlertsPolling)
</script>

<template>
  <main class="dashboard-page">
    <div v-if="snapshot" class="alerts-v2">
      <header class="ui-title">
        <div>
          <h1>{{ t('Alerts') }}</h1>
          <p>{{ summary }}</p>
        </div>
        <div class="ui-title-actions">
          <button class="ui-button" type="button" :disabled="refreshing || loading" @click="refreshAlerts(true)"><RefreshCw :size="14" :class="{ spinning: refreshing }" aria-hidden="true" /> {{ t('Refresh') }}</button>
          <button class="ui-button" type="button" :disabled="!unreadCount" @click="markAllRead"><CheckCheck :size="15" aria-hidden="true" /> {{ t('Mark all read') }}</button>
        </div>
      </header>

      <p v-for="warning in snapshot.warnings" :key="warning" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ warning }}</p>
      <p v-if="notice" class="ui-banner ok" role="status">
        <span>✓ {{ notice }}</span>
        <button class="ui-icon-button" type="button" :aria-label="t('Dismiss this message')" @click="notice = ''"><X :size="14" aria-hidden="true" /></button>
      </p>

      <div class="alerts-toolbar-v2">
        <div class="ui-chips" role="group" :aria-label="t('Severity')">
          <button v-for="item in severities" :key="item.id" type="button" :aria-pressed="severity === item.id" @click="severity = item.id">{{ item.name }} {{ counts[item.id] }}</button>
        </div>
        <label class="alerts-topic">
          <span class="sr-only">{{ t('Topic') }}</span>
          <select v-model="topic">
            <option value="all">{{ t('All topics') }}</option>
            <option v-for="id in topics" :key="id" :value="id">{{ TOPICS[id] }}</option>
          </select>
        </label>
      </div>

      <ul v-if="visibleAlerts.length" class="note-list" :aria-label="t('Alerts')">
        <li v-for="alert in visibleAlerts" :key="alert.id" class="ui-card note-row" :class="{ unread: !isRead(alert.id) }">
          <span class="note-mark" :class="SEVERITY[alert.severity].tone" :title="SEVERITY[alert.severity].name" aria-hidden="true">{{ SEVERITY[alert.severity].mark }}</span>
          <div class="note-text">
            <strong>{{ alert.title }}</strong>
            <p>{{ alert.message }}</p>
            <small>{{ SEVERITY[alert.severity].name }} · {{ TOPICS[alert.category] }} · {{ alertWhen(alert) }}{{ isRead(alert.id) ? '' : t(' · unread') }}</small>
          </div>
          <div class="note-actions">
            <a v-if="alertDestination(alert)" class="ui-button" :href="alertDestination(alert)!.href" @click="markRead(alert.id)">{{ t('Open {label}', { label: alertDestination(alert)!.label }) }}</a>
            <button v-if="!isRead(alert.id)" class="ui-button" type="button" :aria-label="t('Mark {title} as read', { title: alert.title })" @click="markRead(alert.id)">{{ t('Mark read') }}</button>
            <button v-if="alert.dismissible" class="ui-icon-button" type="button" :aria-label="t('Dismiss {title}', { title: alert.title })" :title="t('Dismiss: deletes this event on the NAS')" @click="requestDismiss(alert)"><X :size="15" aria-hidden="true" /></button>
          </div>
        </li>
      </ul>
      <div v-else class="ui-card ui-empty">
        <strong>{{ alerts.length ? t('No alerts match these filters') : snapshot.countsComplete ? t('No alerts') : t('No alerts were reported') }}</strong>
        <span>{{ alerts.length ? t('Choose another severity or topic, or clear the search.') : snapshot.countsComplete ? t('Nothing needs you right now.') : t('Some sources did not answer, so this may be incomplete. Refresh to try again.') }}</span>
      </div>
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>{{ t('Alerts did not load') }}</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="refreshAlerts()">{{ t('Try again') }}</button>
    </div>
    <div v-else class="ui-state" role="status">{{ t('Loading alerts…') }}</div>

    <div v-if="pendingDismiss" class="ui-dialog-backdrop" role="presentation" @click.self="closeDismiss">
      <section ref="dismissDialog" class="ui-dialog" role="dialog" aria-modal="true" aria-labelledby="alerts-dismiss-title">
        <button class="ui-icon-button ui-dialog-close" type="button" :aria-label="t('Close')" :disabled="dismissing" @click="closeDismiss"><X :size="16" aria-hidden="true" /></button>
        <h2 id="alerts-dismiss-title">{{ t('Dismiss this event?') }}</h2>
        <p><strong>{{ pendingDismiss.title }}</strong></p>
        <p>{{ t('It is deleted from the events stored on the NAS, for everyone, and cannot be brought back.') }}</p>
        <p v-if="failure" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ failure }}</span></p>
        <div class="ui-dialog-actions">
          <button class="ui-button" type="button" :disabled="dismissing" data-modal-initial-focus @click="closeDismiss">{{ t('Cancel') }}</button>
          <button class="ui-button danger solid" type="button" :disabled="dismissing" @click="confirmDismiss">{{ dismissing ? t('Dismissing…') : t('Dismiss') }}</button>
        </div>
      </section>
    </div>
  </main>
</template>
