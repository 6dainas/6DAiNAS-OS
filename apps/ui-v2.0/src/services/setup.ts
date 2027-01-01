import { ApiError, apiRequest } from './http'
import { t } from '@/i18n'

/**
 * First-run setup against the user service.
 *
 * GET /v1/users/status (route/v1.go → v1.GetUserStatus) reports whether an
 * account exists. While none does, every call issues a one-time setup key
 * (valid for 30 minutes on current builds). POST /v1/users/register
 * (v1.PostUserRegister) only creates the first account, and only with a
 * valid key; once an account exists it refuses and drops every key.
 */

export interface SetupStatus {
  initialized: boolean
  /** One-time registration key; empty once the device is set up. */
  key: string
}

export interface NewAccountInput {
  username: string
  password: string
  confirmation: string
}

export type NewAccountErrors = Partial<Record<keyof NewAccountInput, string>>

/** encryption.MinPasswordLength in services/user-service. */
export const PASSWORD_MIN_LENGTH = 8
/** usernameMax in services/user-service (bytes, as Go counts len()). */
export const USERNAME_MAX_BYTES = 64

interface Envelope {
  success?: unknown
  message?: unknown
  data?: unknown
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function parseSetupStatus(payload: unknown): SetupStatus {
  const data = isRecord(payload) ? payload.data : undefined
  if (!isRecord(data) || typeof data.initialized !== 'boolean') {
    throw new ApiError(t('The setup status response was not recognised.'), 502, payload)
  }
  const key = typeof data.key === 'string' ? data.key : ''
  if (!data.initialized && !key) {
    throw new ApiError(t('The device did not issue a setup key.'), 502, payload)
  }
  return { initialized: data.initialized, key: data.initialized ? '' : key }
}

export async function fetchSetupStatus(timeoutMs = 8_000): Promise<SetupStatus> {
  const payload = await apiRequest<unknown>('/v1/users/status', {
    auth: false,
    retryOnUnauthorized: false,
    timeoutMs,
  })
  return parseSetupStatus(payload)
}

export function byteLength(value: string): number {
  return new TextEncoder().encode(value).length
}

export function validateUsername(username: string): string | undefined {
  const trimmed = username.trim()
  if (!trimmed) return t('Enter a username.')
  if (byteLength(trimmed) > USERNAME_MAX_BYTES) return t('Use at most {USERNAME_MAX_BYTES} characters.', { USERNAME_MAX_BYTES })
  return undefined
}

export function validateNewAccount(input: NewAccountInput): NewAccountErrors {
  const errors: NewAccountErrors = {}
  const usernameError = validateUsername(input.username)
  if (usernameError) errors.username = usernameError
  if (input.password.length < PASSWORD_MIN_LENGTH) {
    errors.password = t('Use at least {PASSWORD_MIN_LENGTH} characters.', { PASSWORD_MIN_LENGTH })
  }
  if (!input.confirmation) errors.confirmation = t('Confirm the password.')
  else if (input.confirmation !== input.password) errors.confirmation = t('The passwords do not match.')
  return errors
}

/** Advisory only: the backend enforces just the minimum length. */
export function passwordStrength(password: string): 'weak' | 'fair' | 'strong' {
  if (password.length < PASSWORD_MIN_LENGTH) return 'weak'
  const classes = [/[a-z]/, /[A-Z]/, /\d/, /[^A-Za-z0-9]/].filter((pattern) => pattern.test(password)).length
  if (password.length >= 12 && classes >= 3) return 'strong'
  return classes >= 2 ? 'fair' : 'weak'
}

function registerFailureMessage(error: unknown): string {
  const payload = error instanceof ApiError && isRecord(error.payload) ? error.payload : undefined
  const message = typeof payload?.message === 'string' ? payload.message : ''
  if (/already set up/i.test(message)) return t('This device is already set up. Sign in instead.')
  if (/key/i.test(message)) return t('The setup session expired. Try again.')
  if (/simple|password/i.test(message)) return t('Use a password with at least {PASSWORD_MIN_LENGTH} characters.', { PASSWORD_MIN_LENGTH })
  if (/exist/i.test(message)) return t('That username is already taken.')
  if (error instanceof ApiError && error.status === 408) return t('The device did not respond in time. Try again.')
  return message || (error instanceof Error ? error.message : t('Unable to create the account.'))
}

export async function registerFirstAccount(username: string, password: string, key: string): Promise<void> {
  let payload: Envelope
  try {
    payload = await apiRequest<Envelope>('/v1/users/register', {
      method: 'POST',
      auth: false,
      retryOnUnauthorized: false,
      body: JSON.stringify({ username, password, key }),
    })
  } catch (error) {
    throw new ApiError(registerFailureMessage(error), error instanceof ApiError ? error.status : 500, error)
  }
  if (!isRecord(payload) || payload.success !== 200) {
    const failure = new ApiError(typeof payload?.message === 'string' ? payload.message : t('Unable to create the account.'), 400, payload)
    throw new ApiError(registerFailureMessage(failure), 400, payload)
  }
}

/*
 * Router cache: the status is read once per app load. A failed read is
 * cached as "unknown" so an offline gateway never blocks navigation; the
 * login page still offers setup when it sees an uninitialised device.
 */
let cachedStatus: Promise<SetupStatus | null> | null = null

export function cachedSetupStatus(): Promise<SetupStatus | null> {
  cachedStatus ??= fetchSetupStatus().catch(() => null)
  return cachedStatus
}

/** Fetches a fresh status (and key) and replaces the cached one. */
export function refreshSetupStatus(): Promise<SetupStatus> {
  const fresh = fetchSetupStatus()
  cachedStatus = fresh.catch(() => null)
  return fresh
}

export function markSetupComplete(): void {
  cachedStatus = Promise.resolve({ initialized: true, key: '' })
}

export function resetSetupStatusCache(): void {
  cachedStatus = null
}
