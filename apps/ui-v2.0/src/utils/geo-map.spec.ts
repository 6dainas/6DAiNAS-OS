import { describe, expect, it } from 'vitest'
import { projectEquirectangular } from './geo-map'

describe('projectEquirectangular', () => {
  it.each([
    { name: 'Greenwich and Equator', latitude: 0, longitude: 0, left: '50%', top: '50%' },
    { name: 'Chennai', latitude: 13.0827, longitude: 80.2707, left: '72.2974%', top: '42.7318%' },
    { name: 'New York City', latitude: 40.7128, longitude: -74.006, left: '29.4428%', top: '27.3818%' },
    { name: 'Sydney', latitude: -33.8688, longitude: 151.2093, left: '92.0026%', top: '68.816%' },
    { name: 'north-west edge', latitude: 90, longitude: -180, left: '0%', top: '0%' },
    { name: 'south-east edge', latitude: -90, longitude: 180, left: '100%', top: '100%' },
  ])('projects $name without moving valid edge coordinates', ({ latitude, longitude, left, top }) => {
    expect(projectEquirectangular(latitude, longitude)).toEqual({ left, top })
  })

  it('rejects invalid coordinates instead of inventing a map position', () => {
    expect(() => projectEquirectangular(91, 0)).toThrow(RangeError)
    expect(() => projectEquirectangular(0, -181)).toThrow(RangeError)
  })
})
