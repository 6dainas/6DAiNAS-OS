export interface StoreCategory {
  id: number
  name: string
  description: string
  count: number
}

export interface StoreApplication {
  id: string
  title: string
  tagline: string
  description: string
  iconUrl?: string
  thumbnailUrl?: string
  developer: string
  author: string
  category: string
  architectures: string[]
  installed: boolean
}

/** An app source (app store) registered on this NAS. The id is its place in the server's list. */
export interface StoreSource {
  id: number
  url: string
  label: string
}

export interface StoreSnapshot {
  source: 'registered-catalogs'
  refreshedAt: string
  warnings: string[]
  apps: StoreApplication[]
  categories: StoreCategory[]
  sources: StoreSource[]
  recommendedIds: string[]
  registeredStoreCount: number
  installedCount: number
  hostArchitecture: string
  availability: {
    categories: boolean
    catalog: boolean
    stores: boolean
    hardware: boolean
  }
}

export interface InstallValidation {
  appId: string
  yaml: string
  message: string
}
