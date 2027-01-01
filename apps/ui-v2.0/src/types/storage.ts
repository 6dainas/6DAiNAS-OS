export interface StorageVolume {
  /** Stable key: filesystem UUID when reported, otherwise the partition path. */
  id: string
  uuid: string
  name: string
  fsType: string
  /** Partition (or whole-disk) block device, e.g. /dev/sdb1. */
  path: string
  mountPoint: string
  /** Parent disk block device, e.g. /dev/sdb. */
  diskPath: string
  /** Parent disk model as reported by the storage service ("System" for the OS disk). */
  diskModel: string
  /** Kernel device name of the partition, e.g. sdb1. */
  deviceName: string
  isSystem: boolean
  /** none, fstab or casaos. Only casaos volumes can join a merge. */
  persistedIn: string
  merged: boolean
  size: number
  used: number
  available: number
  percent: number
}

export interface StorageDrive {
  id: string
  name: string
  path: string
  model: string
  serial: string
  size: number
  /** HDD, SSD, USB or MMC. */
  diskType: string
  /** Bus reported by lsblk (sata, nvme, usb…), when a mounted volume exposes it. */
  interface: string
  healthy?: boolean
  /** What the scheduled health check found, if anything. */
  healthProblem?: { severity: 'critical' | 'warning'; message: string }
  /** ISO time of the last scheduled health check. */
  healthCheckedAt?: string
  temperatureC?: number
  partitions: number
  isSystem: boolean
  unused: boolean
  needsFormat: boolean
  supported: boolean
}

/** An existing mdadm array, btrfs file system on several disks or ZFS pool. */
export interface RaidPool {
  id: string
  name: string
  /** For example "mdadm · raid5". */
  kind: string
  state: 'healthy' | 'degraded' | 'rebuilding' | 'errors' | 'failed'
  /** Percent of a rebuild or check, when the kernel reports it. */
  progress?: number
  disksTotal: number
  disksWorking: number
  message: string
}

export interface StorageMergeState {
  /** Whether the mergerfs endpoints are enabled on this machine. */
  enabled: boolean
  /** Human-readable reason when merging is unavailable. */
  unavailableReason?: string
  mountPoint: string
  sourceUuids: string[]
  /** Merge members that are no longer present on this machine. */
  missingUuids: string[]
}

export interface StorageSnapshot {
  source: 'live-local-storage'
  volumes: StorageVolume[]
  drives: StorageDrive[]
  unusedDrives: StorageDrive[]
  raidPools: RaidPool[]
  merge: StorageMergeState
  storageAvailable: boolean
  drivesAvailable: boolean
  totals: { size: number; used: number; available: number; percent: number }
  warnings: string[]
  refreshedAt: string
}

export interface CreateStorageRequest {
  drivePath: string
  name: string
  format: boolean
}
