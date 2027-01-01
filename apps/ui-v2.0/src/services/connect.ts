import { asSentence } from '@/utils/sentence'
import { ApiError, apiRequest } from './http'
import type {
  ConnectCapability,
  ConnectInterface,
  ConnectLocalShare,
  ConnectPeer,
  ConnectRemoteConnection,
  ConnectSnapshot,
  NewRemoteConnection,
} from '@/types/connect'
import { t } from '@/i18n'

interface ApiEnvelope<T> { data: T }
interface UserPayload { username?: string; nickname?: string }
interface PeerPayload {
  id?: string
  Updated?: string | number
  updated?: string | number
  display_name?: string
  device_name?: string
  model?: string
  ip?: string
  os?: string
  browser?: string
  online?: boolean
}
interface InterfacePayload {
  name?: string
  state?: string
  bytesSent?: number
  bytesRecv?: number
}
interface UtilizationPayload { net?: InterfacePayload[] }
interface RemoteConnectionPayload {
  id?: number
  username?: string
  host?: string
  port?: string | number
  mount_point?: string
  password?: string
  shares?: string[] | null
}
interface SharePayload { id?: number; path?: string; anonymous?: boolean }
function numeric(value: unknown): number {
  const number = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(number) ? number : 0
}

function optionalPort(value: unknown): number | undefined {
  const port = Math.round(numeric(value))
  return port >= 1 && port <= 65_535 ? port : undefined
}

function isoTimestamp(value: unknown): string | undefined {
  if (typeof value === 'string' && Number.isFinite(Date.parse(value))) return new Date(value).toISOString()
  const number = numeric(value)
  if (number <= 0) return undefined
  const timestamp = number < 10_000_000_000 ? number * 1000 : number
  const date = new Date(timestamp)
  return Number.isFinite(date.valueOf()) ? date.toISOString() : undefined
}

function safeShareName(path: unknown, id: number): string {
  if (typeof path !== 'string') return t('Share {id}', { id })
  const normalized = path.replace(/\\/g, '/').replace(/\/+$/, '')
  const name = normalized.split('/').pop()?.trim()
  return name || t('Share {id}', { id })
}

function unwrap<T>(result: PromiseSettledResult<T>, label: string, warnings: string[], fallback: T): T {
  if (result.status === 'fulfilled') return result.value
  if (result.reason instanceof ApiError && result.reason.status === 401) throw result.reason
  warnings.push(t('{label} is temporarily unavailable.', { label }))
  return fallback
}

function sambaState(result: PromiseSettledResult<unknown>, warnings: string[]): boolean | undefined {
  if (result.status === 'fulfilled') return true
  if (result.reason instanceof ApiError && result.reason.status === 401) throw result.reason
  const message = result.reason instanceof ApiError
    && result.reason.payload && typeof result.reason.payload === 'object' && 'message' in result.reason.payload
    ? String(result.reason.payload.message) : result.reason instanceof Error ? result.reason.message : ''
  if (/not running/i.test(message)) return false
  warnings.push(t('SMB runtime status is temporarily unavailable.'))
  return undefined
}

function parseConnection(connection: RemoteConnectionPayload, index: number): ConnectRemoteConnection {
  return {
    id: Math.round(numeric(connection.id)) || index + 1,
    host: connection.host?.trim() || t('Host not reported'),
    port: optionalPort(connection.port),
    username: connection.username?.trim() || t('Not reported'),
    shares: Array.isArray(connection.shares) ? connection.shares.filter((share) => typeof share === 'string' && share) : [],
  }
}

/** Accepts what people paste: 10.0.0.5, \\nas\media or smb://nas.local/media. */
export function connectionHost(value: string): string {
  return value.trim().replace(/^smb:\/\//i, '').replace(/^[\\/]+/, '').split(/[\\/]/)[0]
}

/** Listing and mounting the folders of another computer takes longer than a normal request. */
const CONNECT_TIMEOUT_MS = 90_000

export class LiveConnectService {
  /** The saved connections to shared folders on other computers. */
  async getRemoteConnections(): Promise<ConnectRemoteConnection[]> {
    const response = await apiRequest<ApiEnvelope<RemoteConnectionPayload[]>>('/v1/samba/connections')
    return (response.data ?? []).map(parseConnection)
  }

  async addRemoteConnection(request: NewRemoteConnection): Promise<ConnectRemoteConnection> {
    const host = connectionHost(request.host)
    const username = request.username.trim()
    if (!host) throw new Error(t('Enter the name or address of the other computer.'))
    if (!username) throw new Error(t('Enter a user name of the other computer.'))
    try {
      const response = await apiRequest<ApiEnvelope<RemoteConnectionPayload>>('/v1/samba/connections', {
        method: 'POST',
        body: JSON.stringify({ host, username, password: request.password, port: String(request.port ?? 445) }),
        timeoutMs: CONNECT_TIMEOUT_MS,
      })
      return parseConnection(response.data ?? {}, 0)
    } catch (reason) {
      if (reason instanceof Error && /already exist/i.test(reason.message)) {
        throw new Error(t('This NAS already has a connection to {host}. Remove that one first to use another account.', { host }))
      }
      throw asSentence(reason)
    }
  }

  async reconnect(connection: ConnectRemoteConnection): Promise<void> {
    await apiRequest(`/v1/samba/connections/${connection.id}/connect`, { method: 'POST', timeoutMs: CONNECT_TIMEOUT_MS })
      .catch((reason: unknown) => { throw asSentence(reason) })
  }

  /** Forgets the connection. Nothing is deleted on the other computer. */
  async removeRemoteConnection(connection: ConnectRemoteConnection): Promise<void> {
    await apiRequest(`/v1/samba/connections/${connection.id}`, { method: 'DELETE', timeoutMs: CONNECT_TIMEOUT_MS })
  }

  async getSnapshot(): Promise<ConnectSnapshot> {
    const results = await Promise.allSettled([
      apiRequest<ApiEnvelope<UserPayload>>('/v1/users/current'),
      apiRequest<ApiEnvelope<PeerPayload[]>>('/v1/file/peers'),
      apiRequest<ApiEnvelope<RemoteConnectionPayload[]>>('/v1/samba/connections'),
      apiRequest<ApiEnvelope<SharePayload[]>>('/v1/samba/shares'),
      apiRequest('/v1/samba/shares/status'),
      apiRequest<unknown[]>('/v2/users/events'),
      apiRequest<ApiEnvelope<UtilizationPayload>>('/v1/sys/utilization'),
    ] as const)
    const availability = {
      identity: results[0].status === 'fulfilled',
      interfaces: results[6].status === 'fulfilled',
      peers: results[1].status === 'fulfilled',
      remoteConnections: results[2].status === 'fulfilled',
      localShares: results[3].status === 'fulfilled',
      sambaRuntime: results[4].status === 'fulfilled'
        || results[4].status === 'rejected' && results[4].reason instanceof ApiError
          && /not running/i.test(String(results[4].reason.message)),
      eventStore: results[5].status === 'fulfilled',
      events: false,
    }
    const warnings: string[] = []
    const user = unwrap(results[0], t('User identity'), warnings, { data: {} }).data
    const peerPayload = unwrap(results[1], t('Known file peers'), warnings, { data: [] }).data ?? []
    const connectionPayload = unwrap(results[2], t('Remote SMB connections'), warnings, { data: [] }).data ?? []
    const sharePayload = unwrap(results[3], t('Local SMB shares'), warnings, { data: [] }).data ?? []
    const sambaRunning = sambaState(results[4], warnings)
    unwrap(results[5], t('Stored local-storage events'), warnings, [])
    const utilization = unwrap(results[6], t('Network interfaces'), warnings, { data: {} }).data

    const interfaces: ConnectInterface[] = (utilization.net ?? []).map((networkInterface, index) => ({
      id: networkInterface.name?.trim() || `interface-${index}`,
      name: networkInterface.name?.trim() || t('Interface {index}', { index: index + 1 }),
      state: networkInterface.state?.trim().toLocaleLowerCase() || 'unknown',
      bytesSent: Math.max(0, numeric(networkInterface.bytesSent)),
      bytesReceived: Math.max(0, numeric(networkInterface.bytesRecv)),
    })).sort((left, right) => Number(right.state === 'up') - Number(left.state === 'up') || left.name.localeCompare(right.name))

    const peers: ConnectPeer[] = peerPayload.map((peer, index) => ({
      id: peer.id || `peer-${index}`,
      displayName: peer.display_name || peer.device_name || peer.model || t('Known peer {index}', { index: index + 1 }),
      deviceName: peer.device_name || t('Not reported'),
      model: peer.model || t('Not reported'),
      address: peer.ip || t('Not reported'),
      operatingSystem: peer.os || t('Not reported'),
      client: peer.browser || t('Not reported'),
      online: typeof peer.online === 'boolean' ? peer.online : undefined,
      updatedAt: isoTimestamp(peer.Updated ?? peer.updated),
    })).sort((left, right) => Number(right.online === true) - Number(left.online === true) || left.displayName.localeCompare(right.displayName))

    const remoteConnections: ConnectRemoteConnection[] = connectionPayload.map(parseConnection)

    const localShares: ConnectLocalShare[] = sharePayload.map((share, index) => {
      const id = Math.round(numeric(share.id)) || index + 1
      return {
        id,
        name: safeShareName(share.path, id),
        anonymous: typeof share.anonymous === 'boolean' ? share.anonymous : undefined,
      }
    })

    const events: ConnectSnapshot['events'] = []

    const capabilities: ConnectCapability[] = [
      { id: 'network-interfaces', label: t('Local network interfaces'), description: availability.interfaces ? t('Interface presence and link state reported by system utilization.') : t('Network-interface observations could not be loaded.'), state: availability.interfaces ? 'observed' : 'unavailable' },
      { id: 'file-peers', label: t('Known file peers'), description: availability.peers ? t('Live online state from the authenticated file-peer service.') : t('File-peer observations could not be loaded.'), state: availability.peers ? 'observed' : 'unavailable' },
      { id: 'smb-connections', label: t('Remote SMB configurations'), description: availability.remoteConnections ? t('Saved connections and the folders mounted now. Passwords are never sent here.') : t('Remote SMB configuration could not be loaded.'), state: availability.remoteConnections ? 'observed' : 'unavailable' },
      { id: 'local-shares', label: t('Local SMB shares'), description: availability.localShares ? t('Share names and access mode without absolute filesystem paths.') : t('Local SMB share configuration could not be loaded.'), state: availability.localShares ? 'observed' : 'unavailable' },
      { id: 'invitations', label: t('User invitations'), description: t('No supported invitation, acceptance or membership contract exists.'), state: 'unavailable' },
      { id: 'secure-links', label: t('Secure share links'), description: t('No expiring-link or scoped-token service exists.'), state: 'unavailable' },
      { id: 'remote-tunnels', label: t('Managed remote tunnels'), description: t('The legacy ZeroTier proxy is not a stable UI contract and is not queried here.'), state: 'unavailable' },
      { id: 'sessions', label: t('Remote session controls'), description: t('No auditable session listing or revocation contract exists.'), state: 'unavailable' },
    ]

    return {
      source: 'live-observation', refreshedAt: new Date().toISOString(), warnings,
      userName: user.nickname || user.username || t('Administrator'), interfaces, peers, remoteConnections,
      localShares, events, capabilities, sambaRunning,
      onlinePeerCount: peers.filter((peer) => peer.online).length,
      anonymousShareCount: localShares.filter((share) => share.anonymous).length, availability,
    }
  }
}

export const connectService = new LiveConnectService()
