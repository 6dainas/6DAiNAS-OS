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

export interface StoreSnapshot {
  source: 'registered-catalogs'
  refreshedAt: string
  warnings: string[]
  apps: StoreApplication[]
  categories: StoreCategory[]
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
