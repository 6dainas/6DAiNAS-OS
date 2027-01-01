import { onMounted, ref } from 'vue'
import { messageOf } from '@/utils/admin'
import { t } from '@/i18n'

/** Loading and changing what an admin page shows. */
export function useAdminPage(fetch: () => Promise<void>) {
  const loaded = ref(false)
  const loading = ref(false)
  const working = ref(false)
  const error = ref('')
  const notice = ref('')

  async function load(): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      await fetch()
      loaded.value = true
    } catch (reason) {
      error.value = messageOf(reason, t('The NAS did not answer.'))
    } finally {
      loading.value = false
    }
  }

  /** Makes a change and loads the page again. Returns whether it worked; if not, error says why. */
  async function change(action: () => Promise<unknown>, done = ''): Promise<boolean> {
    if (working.value) return false
    working.value = true
    error.value = ''
    notice.value = ''
    let failure = ''
    try {
      await action()
      notice.value = done
    } catch (reason) {
      failure = messageOf(reason, t('The change could not be made.'))
    }
    // After a failure too, so a menu that was changed shows what is true.
    await load()
    if (failure) error.value = failure
    working.value = false
    return !failure
  }

  onMounted(load)
  return { loaded, loading, working, error, notice, load, change }
}
