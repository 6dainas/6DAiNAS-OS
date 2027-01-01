import { computed, readonly, ref } from 'vue'
import { storeService } from '@/services/store'
import type { StoreSnapshot } from '@/types/store'
import { t } from '@/i18n'

const snapshot = ref<StoreSnapshot | null>(null)
const loading = ref(false)
const refreshing = ref(false)
const error = ref<string | null>(null)
let inFlight: Promise<void> | null = null

async function refreshStore(silent = false): Promise<void> {
  if (inFlight) return inFlight
  if (silent && snapshot.value) refreshing.value = true
  else loading.value = true
  error.value = null
  inFlight = storeService.getSnapshot()
    .then((next) => { snapshot.value = next })
    .catch((reason: unknown) => { error.value = reason instanceof Error ? reason.message : t('Unable to load registered catalogs.') })
    .finally(() => { loading.value = false; refreshing.value = false; inFlight = null })
  return inFlight
}

export function useStore() {
  return { snapshot: computed(() => snapshot.value), loading: readonly(loading), refreshing: readonly(refreshing), error: readonly(error), refreshStore }
}
