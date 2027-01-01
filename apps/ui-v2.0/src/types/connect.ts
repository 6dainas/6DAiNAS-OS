export interface ConnectPeer {
  id: string
  displayName: string
  deviceName: string
  model: string
  address: string
  operatingSystem: string
  client: string
  online?: boolean
  updatedAt?: string
}

export interface ConnectInterface {
  id: string
  name: string
  state: string
  bytesSent: number
  bytesReceived: number
}

export interface ConnectRemoteConnection {
  id: number
  host: string
  port?: number
  username: string
  /** Shared folders that are mounted now. Empty when the other computer could not be reached. */
  shares: string[]
}

export interface NewRemoteConnection {
  host: string
  username: string
  password: string
  port?: number
}

export interface ConnectLocalShare {
  id: number
  name: string
  anonymous?: boolean
}

export interface ConnectEvent {
  id: string
  title: string
  message: string
  source: string
  timestamp: string
}

export interface ConnectCapability {
  id: string
  label: string
  description: string
  state: 'observed' | 'unavailable'
}

export interface ConnectSnapshot {
  source: 'live-observation'
  refreshedAt: string
  warnings: string[]
  userName: string
  interfaces: ConnectInterface[]
  peers: ConnectPeer[]
  remoteConnections: ConnectRemoteConnection[]
  localShares: ConnectLocalShare[]
  events: ConnectEvent[]
  capabilities: ConnectCapability[]
  onlinePeerCount: number
  anonymousShareCount: number
  sambaRunning?: boolean
  availability: {
    identity: boolean
    interfaces: boolean
    peers: boolean
    remoteConnections: boolean
    localShares: boolean
    sambaRuntime: boolean
    eventStore: boolean
    events: boolean
  }
}
