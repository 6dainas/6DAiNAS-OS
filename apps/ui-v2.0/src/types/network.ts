export interface NetworkAdapter {
  id: string
  name: string
  state: string
  bytesSent: number
  bytesReceived: number
  packetsSent: number
  packetsReceived: number
  sentPerSecond: number
  receivedPerSecond: number
  errors: number
  drops: number
}

export interface PublishedService {
  id: string
  name: string
  port: number
  protocol: 'HTTP' | 'HTTPS'
  source: 'gateway' | 'application'
  state: string
  launchUrl?: string
}

export interface NetworkSnapshot {
  source: 'live'
  refreshedAt: string
  warnings: string[]
  adapters: NetworkAdapter[]
  publishedServices: PublishedService[]
  activeAdapterCount: number
  totalSentPerSecond: number
  totalReceivedPerSecond: number
  totalErrors: number
  totalDrops: number
  gatewayPort: number
  availability: {
    counters: boolean
    gateway: boolean
    applications: boolean
  }
}

export interface NetworkPoint {
  timestamp: string
  sentPerSecond: number
  receivedPerSecond: number
}
