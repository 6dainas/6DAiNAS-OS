import { computed, readonly, ref } from 'vue'
import { filesService } from '@/services/files'
import type { FileSnapshot } from '@/types/files'
import { t } from '@/i18n'

const snapshot = ref<FileSnapshot | null>(null)
const loading = ref(false)
const refreshing = ref(false)
const error = ref<string | null>(null)
let requestSequence = 0

async function refreshFiles(path = snapshot.value?.currentPath || '/DATA', silent = false): Promise<void> {
  const sequence = ++requestSequence
  if (silent && snapshot.value) refreshing.value = true
  else loading.value = true
  error.value = null
  try {
    const next = await filesService.getSnapshot(path)
    if (sequence === requestSequence) snapshot.value = next
  } catch (reason) {
    if (sequence === requestSequence) error.value = reason instanceof Error ? reason.message : t('Unable to load local files.')
  } finally {
    if (sequence === requestSequence) { loading.value = false; refreshing.value = false }
  }
}

export function useFiles() {
  return {
    snapshot: computed(() => snapshot.value), loading: readonly(loading), refreshing: readonly(refreshing),
    error: readonly(error), refreshFiles,
  }
}
