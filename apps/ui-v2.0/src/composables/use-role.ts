import { computed } from 'vue'
import { useAccount } from './use-account'
import { authService } from '@/services/auth'
import { isAdminRole } from '@/utils/roles'

/** The signed-in account's role. '' until the NAS has said what it is. */
export function useRole() {
  const account = useAccount()
  const role = computed(() => account.profile.value?.role || authService.currentUser.value?.role || '')
  return {
    role,
    /** A member or guest: they have the dashboard and their own settings, and the NAS refuses the rest. */
    restricted: computed(() => Boolean(role.value) && !isAdminRole(role.value)),
  }
}
