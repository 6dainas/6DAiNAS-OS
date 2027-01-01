import { computed, readonly, ref } from 'vue'
import { storageService } from '@/services/storage'
import type { StorageSnapshot } from '@/types/storage'
import { t } from '@/i18n'

const snapshot = ref<StorageSnapshot | null>(null)
const loading = ref(false)
const refreshing = ref(false)
const error = ref<string | null>(null)
let requestSequence = 0

async function refreshStorage(silent = false): Promise<void> {
  const sequence = ++requestSequence
  if (silent && snapshot.value) refreshing.value = true
  else loading.value = true
  error.value = null
  try {
    const next = await storageService.getSnapshot()
    if (sequence === requestSequence) snapshot.value = next
  } catch (reason) {
    if (sequence === requestSequence) error.value = reason instanceof Error ? reason.message : t('Unable to load storage information.')
  } finally {
    if (sequence === requestSequence) { loading.value = false; refreshing.value = false }
  }
}

export function useStorage() {
  return {
    snapshot: computed(() => snapshot.value),
    loading: readonly(loading),
    refreshing: readonly(refreshing),
    error: readonly(error),
    refreshStorage,
  }
}
