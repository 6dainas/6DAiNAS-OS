export interface SystemVersionInfo {
  currentVersion: string
  updateAvailable: boolean
  /** Latest release reported by the update server, when one is reported. */
  latestVersion: string
  /** Plain-text release notes for the latest release (may be empty). */
  releaseNotes: string
}

export type SystemUpdateProgressState = 'running' | 'succeeded' | 'failed'

export interface SystemUpdateProgress {
  state: SystemUpdateProgressState
  log: string
}

export type PowerAction = 'restart' | 'shutdown'
