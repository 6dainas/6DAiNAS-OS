<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { AlertCircle, AlertTriangle, Bell, CheckCircle2, Info, RefreshCw, Trash2, X } from '@lucide/vue'
import { useAlerts } from '@/composables/use-alerts'
import { alertsService } from '@/services/alerts'
import type { AlertCategory, AlertSeverity, SystemAlert } from '@/types/alerts'

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, loading, refreshing, error, refreshAlerts, startAlertsPolling, stopAlertsPolling } = useAlerts()
const severity = ref<'all' | AlertSeverity>('all')
const category = ref<'all' | AlertCategory>('all')
const query = ref(props.searchQuery)
const pendingDismiss = ref<SystemAlert | null>(null)
const dismissing = ref(false)
const actionError = ref('')
const actionMessage = ref('')
const dismissDialog = ref<HTMLElement | null>(null)
const lastDismissTrigger = ref<HTMLElement | null>(null)

const filteredAlerts = computed(() => {
  const normalizedQuery = query.value.trim().toLocaleLowerCase()
  return (snapshot.value?.alerts ?? []).filter((alert) => {
    const matchesQuery = !normalizedQuery || `${alert.title} ${alert.message} ${alert.category} ${alert.severity} ${alert.source}`.toLocaleLowerCase().includes(normalizedQuery)
    return matchesQuery && (severity.value === 'all' || alert.severity === severity.value)
      && (category.value === 'all' || alert.category === category.value)
  })
})

watch(() => props.searchQuery, (value) => { query.value = value })

watch(pendingDismiss, async (alert) => {
  await nextTick()
  if (alert) {
    dismissDialog.value?.querySelector<HTMLButtonElement>('.app-modal-close')?.focus()
  } else if (lastDismissTrigger.value?.isConnected) {
    lastDismissTrigger.value.focus()
  } else {
    document.querySelector<HTMLInputElement>('.alerts-toolbar input[type="search"]')?.focus()
  }
})

function requestDismiss(alert: SystemAlert, event: MouseEvent): void {
  lastDismissTrigger.value = event.currentTarget as HTMLElement
  pendingDismiss.value = alert
}

function closeDismiss(): void {
  if (!dismissing.value) pendingDismiss.value = null
}

function handleDialogKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    event.preventDefault()
    closeDismiss()
    return
  }
  if (event.key !== 'Tab' || !dismissDialog.value) return
  const controls = [...dismissDialog.value.querySelectorAll<HTMLElement>('button:not(:disabled), a[href], input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])')]
  if (!controls.length) return
  const first = controls[0]!
  const last = controls[controls.length - 1]!
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first.focus()
  }
}

const activity = computed(() => {
  const alerts = snapshot.value?.alerts ?? []
  return ['critical', 'warning', 'info'].map((level) => ({
    label: level,
    value: snapshot.value?.countsComplete ? alerts.filter((alert) => alert.severity === level).length : null,
  }))
})

function relativeTime(value: string): string {
  const timestamp = Date.parse(value)
  if (!Number.isFinite(timestamp)) return 'Unknown time'
  const seconds = Math.max(0, Math.floor((Date.now() - timestamp) / 1000))
  if (seconds < 60) return 'Just now'
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m ago`
  if (seconds < 86_400) return `${Math.floor(seconds / 3600)}h ago`
  return new Date(timestamp).toLocaleDateString()
}

async function confirmDismiss(): Promise<void> {
  if (!pendingDismiss.value) return
  dismissing.value = true
  actionError.value = ''
  try {
    await alertsService.dismiss(pendingDismiss.value.id)
    actionMessage.value = 'Stored event dismissed.'
    pendingDismiss.value = null
    await refreshAlerts(true)
  } catch (reason) {
    actionError.value = reason instanceof Error ? reason.message : 'Unable to dismiss the stored event.'
  } finally {
    dismissing.value = false
  }
}

onMounted(startAlertsPolling)
onBeforeUnmount(stopAlertsPolling)
</script>

<template>
  <main class="dashboard-page alerts-page">
    <div v-if="snapshot" class="alerts-content">
      <header class="alerts-heading">
        <div><p>HEALTH AND EVENTS</p><h1>Alerts & Notifications</h1><span>Current system warnings and stored service events.</span></div>
        <button type="button" :disabled="refreshing" @click="refreshAlerts(true)"><RefreshCw :size="15" :class="{ spinning: refreshing }" /> Refresh</button>
      </header>

      <div v-if="snapshot.warnings.length" class="apps-notice warning"><AlertTriangle :size="15" /> {{ snapshot.warnings.join(' ') }}</div>
      <div v-if="actionMessage" class="apps-notice success"><CheckCircle2 :size="15" /> {{ actionMessage }}</div>
      <div v-if="actionError" class="apps-notice error"><AlertTriangle :size="15" /> {{ actionError }}</div>

      <section class="alert-summary-grid">
        <article class="dashboard-card severity-critical" :class="{ unavailable: !snapshot.countsComplete }"><span><AlertCircle :size="24" /></span><div><small>Critical</small><strong>{{ snapshot.countsComplete ? snapshot.criticalCount : '—' }}</strong><p>{{ snapshot.countsComplete ? 'Requires immediate attention' : 'Source coverage incomplete' }}</p></div></article>
        <article class="dashboard-card severity-warning" :class="{ unavailable: !snapshot.countsComplete }"><span><AlertTriangle :size="24" /></span><div><small>Warning</small><strong>{{ snapshot.countsComplete ? snapshot.warningCount : '—' }}</strong><p>{{ snapshot.countsComplete ? 'Needs review' : 'Source coverage incomplete' }}</p></div></article>
        <article class="dashboard-card severity-info" :class="{ unavailable: !snapshot.countsComplete }"><span><Info :size="24" /></span><div><small>Information</small><strong>{{ snapshot.countsComplete ? snapshot.infoCount : '—' }}</strong><p>{{ snapshot.countsComplete ? 'System and application notices' : 'Source coverage incomplete' }}</p></div></article>
        <article class="dashboard-card severity-stored" :class="{ unavailable: !snapshot.availability.storedEvents }"><span><Bell :size="24" /></span><div><small>Stored Events</small><strong>{{ snapshot.availability.storedEvents ? snapshot.storedEventCount : '—' }}</strong><p>{{ snapshot.availability.storedEvents ? 'May be dismissed individually' : 'Event history unavailable' }}</p></div></article>
      </section>

      <section class="alerts-main-grid">
        <article class="dashboard-card alerts-list-panel">
          <div class="alerts-toolbar">
            <label class="alerts-search"><span class="sr-only">Search alerts</span><input v-model="query" type="search" placeholder="Title, message, source…" autocomplete="off"></label>
            <label><span>Severity</span><select v-model="severity"><option value="all">All</option><option value="critical">Critical</option><option value="warning">Warning</option><option value="info">Information</option></select></label>
            <label><span>Category</span><select v-model="category"><option value="all">All</option><option value="system">System</option><option value="storage">Storage</option><option value="applications">Applications</option><option value="event">Other Events</option></select></label>
            <div class="alerts-time-context" title="No historical time-range API is available"><small>Time context</small><strong>Current + stored history</strong></div>
            <span>{{ filteredAlerts.length }} shown</span>
          </div>

          <div class="alerts-list-heading">
            <h2>Alerts <span>{{ filteredAlerts.length }}</span></h2>
            <span>Severity, then newest</span>
          </div>

          <div class="alert-list">
            <article v-for="alert in filteredAlerts" :key="alert.id" class="alert-row" :class="`severity-${alert.severity}`">
              <span class="alert-severity-cell"><span class="alert-severity-icon"><AlertCircle v-if="alert.severity === 'critical'" :size="17" /><AlertTriangle v-else-if="alert.severity === 'warning'" :size="17" /><Info v-else :size="17" /></span><strong>{{ alert.severity === 'info' ? 'Information' : alert.severity }}</strong></span>
              <div class="alert-copy"><div><strong>{{ alert.title }}</strong><span>{{ alert.category }}</span><em>{{ alert.source === 'derived-current' ? 'CURRENT STATE' : 'STORED EVENT' }}</em></div><p>{{ alert.message }}</p></div>
              <time :datetime="alert.timestamp">{{ relativeTime(alert.timestamp) }}</time>
              <button v-if="alert.dismissible" class="dismiss-alert-button" type="button" :aria-label="`Dismiss ${alert.title}`" title="Dismiss stored event" @click="requestDismiss(alert, $event)"><Trash2 :size="17" /></button>
              <span v-else class="current-alert-lock" title="This alert clears automatically when the current condition improves">LIVE</span>
            </article>
            <div v-if="!filteredAlerts.length" class="alerts-empty" :class="{ unavailable: !snapshot.countsComplete }"><AlertTriangle v-if="!snapshot.countsComplete" :size="28" /><CheckCircle2 v-else :size="28" /><strong>{{ snapshot.countsComplete ? 'No alerts match these filters.' : 'Alert status is incomplete.' }}</strong><span>{{ snapshot.countsComplete ? 'All supported live checks and stored events responded.' : 'One or more alert sources are unavailable. Retry before treating the system as clear.' }}</span></div>
          </div>
        </article>

        <aside class="alerts-sidebar">
          <article class="dashboard-card alert-activity-card">
            <div class="card-heading-row"><h2>Current Activity</h2><span>LIVE</span></div>
            <div class="alert-activity-bars"><div v-for="item in activity" :key="item.label" :class="`severity-${item.label}`"><span>{{ item.label }}</span><i><b :style="{ width: `${item.value === null ? 0 : Math.min(100, item.value * 12)}%` }" /></i><strong>{{ item.value ?? '—' }}</strong></div></div>
            <p>{{ snapshot.countsComplete ? 'Counts reflect current derived conditions plus stored service events—not invented historical trends.' : 'Activity counts are unavailable until every supported alert source responds.' }}</p>
          </article>
          <article class="dashboard-card alert-actions-card">
            <h2>Supported Actions</h2>
            <a href="/ui-v2/#/apps">Review application states</a>
            <a href="/ui-v2/#/settings">Open security settings</a>
            <button type="button" disabled title="Requires a future alert workflow API">Acknowledge selected</button>
            <button type="button" disabled title="Requires a future alert workflow API">Assign or silence alerts</button>
            <p>Acknowledge, assignment, resolution and silence controls remain disabled until the backend can persist and audit them.</p>
          </article>
        </aside>
      </section>
    </div>
    <div v-else-if="error" class="dashboard-state dashboard-error" role="alert"><AlertTriangle :size="30" /><h1>Alerts unavailable</h1><p>{{ error }}</p><button class="secondary-button" type="button" @click="refreshAlerts()">Try again</button></div>
    <div v-else class="dashboard-loading" role="status">Loading alerts and notifications…</div>

    <div v-if="pendingDismiss" class="app-modal-backdrop" @click.self="closeDismiss">
      <section ref="dismissDialog" class="app-modal dashboard-card" role="dialog" aria-modal="true" aria-labelledby="dismiss-title" aria-describedby="dismiss-description" @keydown="handleDialogKeydown">
        <button class="app-modal-close" type="button" :disabled="dismissing" aria-label="Close confirmation" @click="closeDismiss"><X :size="18" /></button>
        <Trash2 :size="26" /><h2 id="dismiss-title">Dismiss stored event?</h2><p id="dismiss-description">Remove <strong>{{ pendingDismiss.title }}</strong> from the stored notification history. This cannot resolve a live system condition.</p>
        <div class="app-modal-actions"><button type="button" :disabled="dismissing" @click="closeDismiss">Cancel</button><button type="button" :disabled="dismissing" @click="confirmDismiss">Dismiss event</button></div>
      </section>
    </div>
  </main>
</template>
