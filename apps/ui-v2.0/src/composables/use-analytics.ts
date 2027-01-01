import { computed, readonly, ref } from 'vue'
import { analyticsService } from '@/services/analytics'
import type { AnalyticsPoint, AnalyticsSample } from '@/types/analytics'
import { t } from '@/i18n'

const sample = ref<AnalyticsSample | null>(null)
const history = ref<AnalyticsPoint[]>([])
const loading = ref(false)
const refreshing = ref(false)
const error = ref<string | null>(null)
let inFlight: Promise<void> | null = null
let timer: ReturnType<typeof setInterval> | undefined

async function refreshAnalytics(silent = false): Promise<void> {
  if (inFlight) return inFlight
  if (silent && sample.value) refreshing.value = true
  else loading.value = true
  error.value = null
  inFlight = analyticsService.getSample()
    .then((next) => {
      sample.value = next
      history.value = [...history.value, next.point].slice(-120)
    })
    .catch((reason: unknown) => { error.value = reason instanceof Error ? reason.message : t('Unable to load analytics.') })
    .finally(() => { loading.value = false; refreshing.value = false; inFlight = null })
  return inFlight
}

function startAnalyticsPolling(): void {
  if (timer) return
  void refreshAnalytics(Boolean(sample.value))
  timer = setInterval(() => {
    if (document.visibilityState === 'visible') void refreshAnalytics(true)
  }, 10_000)
}

function stopAnalyticsPolling(): void {
  if (timer) clearInterval(timer)
  timer = undefined
}

export function useAnalytics() {
  return {
    sample: computed(() => sample.value), history: readonly(history), loading: readonly(loading),
    refreshing: readonly(refreshing), error: readonly(error), refreshAnalytics,
    startAnalyticsPolling, stopAnalyticsPolling,
  }
}
