import { computed, readonly, ref } from 'vue'
import { DEFAULT_SECURITY_ATTACK_FILTERS, securityService } from '@/services/security'
import type { SecurityAttackFilters, SecuritySnapshot } from '@/types/security'
import { t } from '@/i18n'

const snapshot = ref<SecuritySnapshot | null>(null)
const loading = ref(false)
const refreshing = ref(false)
const error = ref<string | null>(null)
const attackFilters = ref<SecurityAttackFilters>({ ...DEFAULT_SECURITY_ATTACK_FILTERS })
let inFlight: Promise<void> | null = null
let timer: ReturnType<typeof setInterval> | undefined
let pendingFilterRefresh = false

async function refreshSecurity(silent = false): Promise<void> {
  if (inFlight) return inFlight
  if (silent && snapshot.value) refreshing.value = true
  else loading.value = true
  error.value = null
  inFlight = securityService.getSnapshot(attackFilters.value)
    .then((next) => { snapshot.value = next })
    .catch((reason: unknown) => { error.value = reason instanceof Error ? reason.message : t('Unable to load security posture.') })
    .finally(() => {
      loading.value = false
      refreshing.value = false
      inFlight = null
      if (pendingFilterRefresh) {
        pendingFilterRefresh = false
        void refreshSecurity(true)
      }
    })
  return inFlight
}

function setSecurityAttackFilters(filters: SecurityAttackFilters): void {
  if (filters.window === attackFilters.value.window
    && filters.severity === attackFilters.value.severity
    && filters.sensor === attackFilters.value.sensor) return
  attackFilters.value = { ...filters }
  if (inFlight) {
    pendingFilterRefresh = true
    return
  }
  void refreshSecurity(true)
}

function startSecurityPolling(): void {
  if (timer) return
  void refreshSecurity(Boolean(snapshot.value))
  timer = setInterval(() => {
    if (document.visibilityState === 'visible') void refreshSecurity(true)
  }, 30_000)
}

function stopSecurityPolling(): void {
  if (timer) clearInterval(timer)
  timer = undefined
}

export function useSecurity() {
  return {
    snapshot: computed(() => snapshot.value), loading: readonly(loading), refreshing: readonly(refreshing),
    error: readonly(error), attackFilters: readonly(attackFilters), setSecurityAttackFilters,
    refreshSecurity, startSecurityPolling, stopSecurityPolling,
  }
}
