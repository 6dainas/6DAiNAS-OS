import { computed, readonly, ref } from 'vue'
import { ApiError } from '@/services/http'
import { fetchAvatar, getProfile, type AccountProfile } from '@/services/account'

const profile = ref<AccountProfile | null>(null)
const avatarUrl = ref<string | null>(null)
let loading: Promise<void> | null = null

function setAvatarObjectUrl(next: string | null): void {
  if (avatarUrl.value) URL.revokeObjectURL(avatarUrl.value)
  avatarUrl.value = next
}

async function refreshAvatar(): Promise<void> {
  if (!profile.value?.hasAvatar) {
    setAvatarObjectUrl(null)
    return
  }
  try {
    setAvatarObjectUrl(URL.createObjectURL(await fetchAvatar()))
  } catch (error) {
    // The initial stays in place when the image can't be loaded.
    setAvatarObjectUrl(null)
    if (error instanceof ApiError && error.status === 401) throw error
  }
}

async function loadAccount(): Promise<void> {
  loading ??= (async () => {
    try {
      profile.value = await getProfile()
      await refreshAvatar()
    } catch {
      // The header falls back to the dashboard's user name.
    } finally {
      loading = null
    }
  })()
  return loading
}

async function applyProfile(next: AccountProfile, avatarChanged = false): Promise<void> {
  const hadAvatar = profile.value?.hasAvatar ?? false
  profile.value = next
  if (avatarChanged || hadAvatar !== next.hasAvatar) await refreshAvatar().catch(() => undefined)
}

function resetAccount(): void {
  profile.value = null
  setAvatarObjectUrl(null)
}

/** The signed-in user's profile and avatar, shared by the header and the profile dialog. */
export function useAccount() {
  return {
    profile: readonly(profile),
    avatarUrl: readonly(avatarUrl),
    displayName: computed(() => profile.value?.nickname || profile.value?.username || ''),
    loadAccount,
    applyProfile,
    resetAccount,
  }
}
