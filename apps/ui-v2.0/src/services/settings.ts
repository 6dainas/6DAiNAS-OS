import { apiRequest, saveTokens } from './http'

interface ApiEnvelope<T> {
  success: number
  message: string
  data: T
}

interface PasswordChangeData {
  token?: {
    access_token?: string
    refresh_token?: string
    expires_at?: number
  }
}

/**
 * Changing the password revokes every token issued with the old one, this
 * browser's included, and the reply carries fresh tokens for this session.
 * Keep them, or the next request is refused and the user is signed out.
 */
export async function changePassword(oldPassword: string, password: string): Promise<void> {
  const response = await apiRequest<ApiEnvelope<PasswordChangeData>>('/v1/users/current/password', {
    method: 'PUT',
    body: JSON.stringify({ old_password: oldPassword, password }),
  })
  const token = response?.data?.token
  if (token?.access_token && token.refresh_token) {
    saveTokens({
      accessToken: token.access_token,
      refreshToken: token.refresh_token,
      expiresAt: token.expires_at,
    })
  }
}
