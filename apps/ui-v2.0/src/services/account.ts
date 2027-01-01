import { ApiError, apiRequest } from './http'
import { t } from '@/i18n'

/**
 * The signed-in user's own profile (services/user-service, route/v1.go):
 *   GET /v1/users/current  → v1.GetUserInfo
 *   PUT /v1/users/current  → v1.PutUserInfo   (profile fields only, #17)
 *   PUT /v1/users/avatar   → v1.PutUserAvatar ({ file: PNG data URL })
 *   GET /v1/users/avatar   → v1.GetUserAvatar (image bytes)
 */

export interface AccountProfile {
  id: number
  username: string
  nickname: string
  email: string
  role: string
  /** The server keeps a file path here once an avatar has been uploaded. */
  hasAvatar: boolean
}

/** The only fields PutUserInfo accepts. Empty values are ignored server side. */
export interface ProfileChanges {
  username?: string
  nickname?: string
}

export const AVATAR_MAX_UPLOAD_BYTES = 5 * 1024 * 1024
export const AVATAR_OUTPUT_SIZE = 256

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function text(value: unknown): string {
  return typeof value === 'string' ? value : ''
}

export function parseProfile(value: unknown): AccountProfile {
  if (!isRecord(value) || typeof value.id !== 'number' || typeof value.username !== 'string' || !value.username) {
    throw new ApiError(t('The account response was not recognised.'), 502, value)
  }
  return {
    id: value.id,
    username: value.username,
    nickname: text(value.nickname),
    email: text(value.email),
    role: text(value.role),
    hasAvatar: Boolean(text(value.avatar)),
  }
}

function unwrapEnvelope(payload: unknown): unknown {
  if (!isRecord(payload)) throw new ApiError(t('The account response was not recognised.'), 502, payload)
  if (payload.success !== 200) {
    throw new ApiError(text(payload.message) || t('The account service rejected the request.'), 400, payload)
  }
  return payload.data
}

function friendlyUpdateError(error: unknown): Error {
  if (!(error instanceof ApiError)) return error instanceof Error ? error : new Error(t('Unable to save the profile.'))
  const message = isRecord(error.payload) ? text(error.payload.message) : ''
  if (/exist/i.test(message)) return new ApiError(t('That username is already taken.'), error.status, error.payload)
  if (/param/i.test(message)) return new ApiError(t('The username is too long.'), error.status, error.payload)
  return error
}

export async function getProfile(): Promise<AccountProfile> {
  return parseProfile(unwrapEnvelope(await apiRequest<unknown>('/v1/users/current')))
}

export async function updateProfile(changes: ProfileChanges): Promise<AccountProfile> {
  const body: Record<string, string> = {}
  if (changes.username) body.username = changes.username
  if (changes.nickname) body.nickname = changes.nickname
  try {
    const payload = await apiRequest<unknown>('/v1/users/current', { method: 'PUT', body: JSON.stringify(body) })
    return parseProfile(unwrapEnvelope(payload))
  } catch (error) {
    throw friendlyUpdateError(error)
  }
}

const PNG_DATA_URL = /^data:image\/png;base64,[A-Za-z0-9+/]+={0,2}$/

/**
 * PutUserAvatar strips only the PNG data-URL prefix and stops the service
 * on bytes it cannot decode, so only a canvas-encoded PNG is ever sent.
 */
export async function uploadAvatar(pngDataUrl: string): Promise<AccountProfile> {
  if (!PNG_DATA_URL.test(pngDataUrl)) throw new Error(t('The avatar must be encoded as a PNG image.'))
  const payload = await apiRequest<unknown>('/v1/users/avatar', { method: 'PUT', body: JSON.stringify({ file: pngDataUrl }) })
  return parseProfile(unwrapEnvelope(payload))
}

export async function fetchAvatar(): Promise<Blob> {
  const blob = await apiRequest<unknown>('/v1/users/avatar', { responseType: 'blob' })
  if (!(blob instanceof Blob) || (blob.type && !blob.type.startsWith('image/'))) {
    throw new ApiError(t('The avatar response was not an image.'), 502)
  }
  return blob
}

/** Reads a chosen file and re-encodes it as a centred square PNG. */
export async function imageFileToAvatarPng(file: File): Promise<string> {
  if (!file.type.startsWith('image/')) throw new Error(t('Choose an image file (PNG, JPEG, GIF or WebP).'))
  if (file.size > AVATAR_MAX_UPLOAD_BYTES) throw new Error(t('Choose an image smaller than 5 MB.'))

  const sourceUrl = URL.createObjectURL(file)
  try {
    const image = await new Promise<HTMLImageElement>((resolve, reject) => {
      const element = new Image()
      element.onload = () => resolve(element)
      element.onerror = () => reject(new Error(t('That image could not be read.')))
      element.src = sourceUrl
    })
    const side = Math.min(image.naturalWidth, image.naturalHeight)
    if (!side) throw new Error(t('That image could not be read.'))
    const canvas = document.createElement('canvas')
    canvas.width = AVATAR_OUTPUT_SIZE
    canvas.height = AVATAR_OUTPUT_SIZE
    const context = canvas.getContext('2d')
    if (!context) throw new Error(t('This browser cannot prepare the image.'))
    context.drawImage(
      image,
      (image.naturalWidth - side) / 2,
      (image.naturalHeight - side) / 2,
      side,
      side,
      0,
      0,
      AVATAR_OUTPUT_SIZE,
      AVATAR_OUTPUT_SIZE,
    )
    return canvas.toDataURL('image/png')
  } finally {
    URL.revokeObjectURL(sourceUrl)
  }
}
