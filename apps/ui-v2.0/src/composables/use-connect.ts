import { computed, readonly, ref } from 'vue'
import { connectService } from '@/services/connect'
import type { ConnectSnapshot } from '@/types/connect'
import { t } from '@/i18n'

const snapshot = ref<ConnectSnapshot | null>(null)
const loading = ref(false)
const refreshing = ref(false)
const error = ref<string | null>(null)
let inFlight: Promise<void> | null = null
let timer: ReturnType<typeof setInterval> | undefined

async function refreshConnect(silent = false): Promise<void> {
  if (inFlight) return inFlight
  if (silent && snapshot.value) refreshing.value = true
  else loading.value = true
  error.value = null
  inFlight = connectService.getSnapshot()
    .then((next) => { snapshot.value = next })
    .catch((reason: unknown) => { error.value = reason instanceof Error ? reason.message : t('Unable to load connection observations.') })
    .finally(() => { loading.value = false; refreshing.value = false; inFlight = null })
  return inFlight
}

function startConnectPolling(): void {
  if (timer) return
  void refreshConnect(Boolean(snapshot.value))
  timer = setInterval(() => {
    if (document.visibilityState === 'visible') void refreshConnect(true)
  }, 30_000)
}

function stopConnectPolling(): void {
  if (timer) clearInterval(timer)
  timer = undefined
}

export function useConnect() {
  return {
    snapshot: computed(() => snapshot.value), loading: readonly(loading), refreshing: readonly(refreshing),
    error: readonly(error), refreshConnect, startConnectPolling, stopConnectPolling,
  }
}
