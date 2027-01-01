import { computed, readonly, ref } from 'vue'
import { dashboardService } from '@/services/dashboard'
import type { DashboardSnapshot } from '@/types/dashboard'
import { t } from '@/i18n'

const snapshot = ref<DashboardSnapshot | null>(null)
const loading = ref(false)
const refreshing = ref(false)
const error = ref<string | null>(null)
let requestInFlight: Promise<void> | null = null
let pollTimer: ReturnType<typeof setInterval> | undefined

async function refreshDashboard(silent = false): Promise<void> {
  if (requestInFlight) return requestInFlight

  if (silent && snapshot.value) refreshing.value = true
  else loading.value = true
  error.value = null

  requestInFlight = dashboardService.getSnapshot()
    .then((nextSnapshot) => {
      snapshot.value = nextSnapshot
    })
    .catch((reason: unknown) => {
      error.value = reason instanceof Error ? reason.message : t('Unable to load the dashboard.')
    })
    .finally(() => {
      loading.value = false
      refreshing.value = false
      requestInFlight = null
    })

  return requestInFlight
}

function startDashboardPolling(): void {
  if (pollTimer) return
  void refreshDashboard(Boolean(snapshot.value))
  pollTimer = setInterval(() => {
    if (document.visibilityState === 'visible') void refreshDashboard(true)
  }, 10_000)
}

function stopDashboardPolling(): void {
  if (pollTimer) clearInterval(pollTimer)
  pollTimer = undefined
}

function resetDashboard(): void {
  stopDashboardPolling()
  snapshot.value = null
  error.value = null
}

export function useDashboard() {
  return {
    snapshot: computed<DashboardSnapshot | null>(() => snapshot.value),
    loading: readonly(loading),
    refreshing: readonly(refreshing),
    error: readonly(error),
    refreshDashboard,
    startDashboardPolling,
    stopDashboardPolling,
    resetDashboard,
  }
}
