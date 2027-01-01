import { computed, readonly, ref } from 'vue'
import { networkService } from '@/services/network'
import type { NetworkPoint, NetworkSnapshot } from '@/types/network'
import { t } from '@/i18n'

const snapshot = ref<NetworkSnapshot | null>(null)
const history = ref<NetworkPoint[]>([])
const loading = ref(false)
const refreshing = ref(false)
const error = ref<string | null>(null)
let inFlight: Promise<void> | null = null
let timer: ReturnType<typeof setInterval> | undefined

async function refreshNetwork(silent = false): Promise<void> {
  if (inFlight) return inFlight
  if (silent && snapshot.value) refreshing.value = true
  else loading.value = true
  error.value = null
  inFlight = networkService.getSnapshot()
    .then((next) => {
      snapshot.value = next
      history.value = [...history.value, {
        timestamp: next.refreshedAt,
        sentPerSecond: next.totalSentPerSecond,
        receivedPerSecond: next.totalReceivedPerSecond,
      }].slice(-120)
    })
    .catch((reason: unknown) => { error.value = reason instanceof Error ? reason.message : t('Unable to load network status.') })
    .finally(() => { loading.value = false; refreshing.value = false; inFlight = null })
  return inFlight
}

function startNetworkPolling(): void {
  if (timer) return
  void refreshNetwork(Boolean(snapshot.value))
  timer = setInterval(() => {
    if (document.visibilityState === 'visible') void refreshNetwork(true)
  }, 10_000)
}

function stopNetworkPolling(): void {
  if (timer) clearInterval(timer)
  timer = undefined
}

export function useNetwork() {
  return {
    snapshot: computed(() => snapshot.value), history: readonly(history), loading: readonly(loading),
    refreshing: readonly(refreshing), error: readonly(error), refreshNetwork,
    startNetworkPolling, stopNetworkPolling,
  }
}
