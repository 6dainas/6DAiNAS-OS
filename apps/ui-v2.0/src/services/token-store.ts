const ACCESS_TOKEN_KEY = 'access_token'
const REFRESH_TOKEN_KEY = 'refresh_token'
const EXPIRES_AT_KEY = 'expires_at'

export interface TokenBundle {
  accessToken: string
  refreshToken: string
  expiresAt?: number
}

export const tokenStore = {
  accessToken(): string | null {
    return localStorage.getItem(ACCESS_TOKEN_KEY)
  },

  refreshToken(): string | null {
    return localStorage.getItem(REFRESH_TOKEN_KEY)
  },

  hasSession(): boolean {
    return Boolean(this.accessToken())
  },

  save(tokens: TokenBundle): void {
    localStorage.setItem(ACCESS_TOKEN_KEY, tokens.accessToken)
    localStorage.setItem(REFRESH_TOKEN_KEY, tokens.refreshToken)
    if (tokens.expiresAt) localStorage.setItem(EXPIRES_AT_KEY, String(tokens.expiresAt))
  },

  clear(): void {
    localStorage.removeItem(ACCESS_TOKEN_KEY)
    localStorage.removeItem(REFRESH_TOKEN_KEY)
    localStorage.removeItem(EXPIRES_AT_KEY)
  },
}
