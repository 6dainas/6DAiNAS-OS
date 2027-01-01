export type FileKind = 'folder' | 'image' | 'video' | 'audio' | 'document' | 'archive' | 'code' | 'file'

export interface FileEntry {
  name: string
  path: string
  isDirectory: boolean
  size: number
  modifiedAt: string
  kind: FileKind
  shared: boolean
  shareId?: number
}

export interface FileStorage {
  used: number
  total: number
  percent: number
  available: number
}

export interface FileSnapshot {
  source: 'live-local-files'
  currentPath: string
  entries: FileEntry[]
  rootFolders: FileEntry[]
  storage?: FileStorage
  directoryAvailable: boolean
  hardenedOperationsAvailable: boolean
  warnings: string[]
  refreshedAt: string
}

export interface FileClipboard {
  type: 'copy' | 'move'
  entries: FileEntry[]
}

/** The account a computer signs in with to open the NAS's SMB shares. */
export interface ShareAccount {
  username: string
  password: string
}

export interface TextFile { content: string; version: string }
