import { computed, readonly, ref } from 'vue'
import { alertsService } from '@/services/alerts'
import type { AlertsSnapshot } from '@/types/alerts'
import { t } from '@/i18n'

const snapshot = ref<AlertsSnapshot | null>(null)
const loading = ref(false)
const refreshing = ref(false)
const error = ref<string | null>(null)
let requestInFlight: Promise<void> | null = null
let pollTimer: ReturnType<typeof setInterval> | undefined

async function refreshAlerts(silent = false): Promise<void> {
  if (requestInFlight) return requestInFlight
  if (silent && snapshot.value) refreshing.value = true
  else loading.value = true
  error.value = null
  requestInFlight = alertsService.getSnapshot()
    .then((next) => { snapshot.value = next })
    .catch((reason: unknown) => { error.value = reason instanceof Error ? reason.message : t('Unable to load alerts.') })
    .finally(() => { loading.value = false; refreshing.value = false; requestInFlight = null })
  return requestInFlight
}

function startAlertsPolling(): void {
  if (pollTimer) return
  void refreshAlerts(Boolean(snapshot.value))
  pollTimer = setInterval(() => {
    if (document.visibilityState === 'visible') void refreshAlerts(true)
  }, 15_000)
}

function stopAlertsPolling(): void {
  if (pollTimer) clearInterval(pollTimer)
  pollTimer = undefined
}

export function useAlerts() {
  return {
    snapshot: computed(() => snapshot.value), loading: readonly(loading), refreshing: readonly(refreshing),
    error: readonly(error), refreshAlerts, startAlertsPolling, stopAlertsPolling,
  }
}
