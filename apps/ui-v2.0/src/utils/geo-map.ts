export interface EquirectangularPosition {
  left: string
  top: string
}

function percent(value: number): string {
  return `${Number(value.toFixed(4))}%`
}

export function projectEquirectangular(latitude: number, longitude: number): EquirectangularPosition {
  if (!Number.isFinite(latitude) || latitude < -90 || latitude > 90) {
    throw new RangeError('Latitude must be between -90 and 90 degrees.')
  }
  if (!Number.isFinite(longitude) || longitude < -180 || longitude > 180) {
    throw new RangeError('Longitude must be between -180 and 180 degrees.')
  }
  return {
    left: percent(((longitude + 180) / 360) * 100),
    top: percent(((90 - latitude) / 180) * 100),
  }
}
