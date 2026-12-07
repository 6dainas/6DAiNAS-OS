import { apiRequest } from './http'

interface ApiEnvelope<T> {
  success: number
  message: string
  data: T
}

export async function changePassword(oldPassword: string, password: string): Promise<void> {
  await apiRequest<ApiEnvelope<unknown>>('/v1/users/current/password', {
    method: 'PUT',
    body: JSON.stringify({ old_password: oldPassword, password }),
  })
}
