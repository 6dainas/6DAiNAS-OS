import { computed, readonly, ref } from 'vue'
import { apiRequest, ApiError, saveTokens } from './http'
import { tokenStore } from './token-store'
import { t } from '@/i18n'

interface ApiEnvelope<T> {
  success: number
  message: string
  data: T
}

export interface AuthUser {
  id: number
  username: string
  nickname?: string
  email?: string
  role?: string
}

interface LoginData {
  token: {
    access_token: string
    refresh_token: string
    expires_at?: number
  }
  user: AuthUser
}

const currentUser = ref<AuthUser | null>(null)
const checkingSession = ref(false)

async function login(username: string, password: string): Promise<AuthUser> {
  const response = await apiRequest<ApiEnvelope<LoginData>>('/v1/users/login', {
    method: 'POST',
    auth: false,
    retryOnUnauthorized: false,
    body: JSON.stringify({ username, password }),
  })

  if (response.success !== 200 || !response.data?.token?.access_token) {
    throw new ApiError(response.message || t('Unable to sign in.'), 400, response)
  }

  saveTokens({
    accessToken: response.data.token.access_token,
    refreshToken: response.data.token.refresh_token,
    expiresAt: response.data.token.expires_at,
  })
  currentUser.value = response.data.user
  return response.data.user
}

async function restoreSession(): Promise<AuthUser | null> {
  if (!tokenStore.hasSession()) return null
  if (currentUser.value) return currentUser.value

  checkingSession.value = true
  try {
    const response = await apiRequest<ApiEnvelope<AuthUser>>('/v1/users/current')
    currentUser.value = response.data
    return currentUser.value
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) tokenStore.clear()
    throw error
  } finally {
    checkingSession.value = false
  }
}

function logout(): void {
  tokenStore.clear()
  currentUser.value = null
}

export const authService = {
  currentUser: readonly(currentUser),
  checkingSession: readonly(checkingSession),
  isAuthenticated: computed(() => tokenStore.hasSession()),
  login,
  restoreSession,
  logout,
}
