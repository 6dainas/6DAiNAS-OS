import { ApiError, apiRequest } from './http'
import { t } from '@/i18n'

/**
 * Alerts by webhook and email (services/user-service, route/v1/alerts.go), for admins:
 *   GET  /v1/users/alerts/settings
 *   PUT  /v1/users/alerts/settings       (an empty email password keeps the saved one)
 *   POST /v1/users/alerts/test/:channel  (uses the saved settings)
 */

export type AlertChannel = 'webhook' | 'email'
export type MailSecurity = 'starttls' | 'tls' | 'none'

export interface AlertDeliverySettings {
  include_warnings: boolean
  webhook: { enabled: boolean; url: string }
  email: {
    enabled: boolean
    host: string
    port: number
    security: MailSecurity
    username: string
    password: string
    from: string
    to: string[]
  }
}

export interface AlertChannelStatus {
  last_sent_at: string | null
  last_error: string
  last_error_at: string | null
}

export interface AlertDelivery {
  settings: AlertDeliverySettings
  passwordSet: boolean
  status: Record<AlertChannel, AlertChannelStatus>
}

type DeliveryResponse = {
  data?: Omit<AlertDeliverySettings, 'email'> & {
    email: Omit<AlertDeliverySettings['email'], 'password' | 'to'> & { to: string[] | null }
    email_password_set: boolean
    status: Record<AlertChannel, AlertChannelStatus>
  }
}

function parse(response: DeliveryResponse): AlertDelivery {
  const data = response?.data
  if (!data?.webhook || !data.email || !data.status?.webhook || !data.status.email) {
    throw new ApiError(t('The alert settings response was not recognised.'), 502, response)
  }
  return {
    settings: {
      include_warnings: data.include_warnings,
      webhook: { ...data.webhook },
      email: { ...data.email, to: data.email.to ?? [], password: '' },
    },
    passwordSet: data.email_password_set,
    status: data.status,
  }
}

const SETTINGS = '/v1/users/alerts/settings'

export async function getAlertDelivery(): Promise<AlertDelivery> {
  return parse(await apiRequest<DeliveryResponse>(SETTINGS))
}

export async function saveAlertDelivery(settings: AlertDeliverySettings): Promise<AlertDelivery> {
  return parse(await apiRequest<DeliveryResponse>(SETTINGS, { method: 'PUT', body: JSON.stringify(settings) }))
}

/** Answers once the message is delivered; the server gives up after 25 seconds. */
export async function sendTestAlert(channel: AlertChannel): Promise<AlertDelivery> {
  return parse(await apiRequest<DeliveryResponse>(`/v1/users/alerts/test/${channel}`, { method: 'POST', timeoutMs: 35_000 }))
}
