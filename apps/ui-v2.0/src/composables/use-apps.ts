import { computed, readonly, ref } from 'vue'
import { appsService } from '@/services/apps'
import type { AppsSnapshot } from '@/types/apps'
import { t } from '@/i18n'

const snapshot = ref<AppsSnapshot | null>(null)
const loading = ref(false)
const refreshing = ref(false)
const error = ref<string | null>(null)
let requestInFlight: Promise<void> | null = null
let pollTimer: ReturnType<typeof setInterval> | undefined

async function refreshApps(silent = false): Promise<void> {
  if (requestInFlight) return requestInFlight
  if (silent && snapshot.value) refreshing.value = true
  else loading.value = true
  error.value = null

  requestInFlight = appsService.getSnapshot()
    .then((nextSnapshot) => { snapshot.value = nextSnapshot })
    .catch((reason: unknown) => {
      error.value = reason instanceof Error ? reason.message : t('Unable to load installed applications.')
    })
    .finally(() => {
      loading.value = false
      refreshing.value = false
      requestInFlight = null
    })

  return requestInFlight
}

function startAppsPolling(): void {
  if (pollTimer) return
  void refreshApps(Boolean(snapshot.value))
  pollTimer = setInterval(() => {
    if (document.visibilityState === 'visible') void refreshApps(true)
  }, 15_000)
}

function stopAppsPolling(): void {
  if (pollTimer) clearInterval(pollTimer)
  pollTimer = undefined
}

export function useApps() {
  return {
    snapshot: computed(() => snapshot.value),
    loading: readonly(loading),
    refreshing: readonly(refreshing),
    error: readonly(error),
    refreshApps,
    startAppsPolling,
    stopAppsPolling,
  }
}
