/** A volume as GET /v1/storage lists it. Sizes arrive as numbers or numeric strings. */
export interface VolumeSizes {
  size?: string | number
  avail?: string | number
  used?: string | number
}

function bytes(value: unknown): number {
  const parsed = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(parsed) && parsed > 0 ? parsed : 0
}

/**
 * Storage does not always fill in "used" for a volume (it came back empty on WSL). Work it out
 * from size and free space then, as the Storage page does, so Dashboard, Analytics and Storage agree.
 */
export function volumeUsedBytes(volume: VolumeSizes): number {
  const reported = bytes(volume.used)
  if (reported) return reported
  const size = bytes(volume.size)
  return Math.max(0, size - Math.min(bytes(volume.avail), size))
}
