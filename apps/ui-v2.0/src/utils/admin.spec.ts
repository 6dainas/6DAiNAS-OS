import { describe, expect, it } from 'vitest'
import { deviceName, invitationLink } from './admin'

describe('admin helpers', () => {
  it('names a device from its User-Agent', () => {
    expect(deviceName('Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0 Safari/537.36 Edg/143.0')).toBe('Edge on Windows')
    expect(deviceName('Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1 (KHTML, like Gecko) Version/19.0 Mobile Safari/604.1')).toBe('Safari on iPhone')
    expect(deviceName('Mozilla/5.0 (Linux; Android 16) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0 Mobile Safari/537.36')).toBe('Chrome on Android')
    expect(deviceName('curl/8.5.0')).toBe('curl')
    expect(deviceName('')).toBe('Unknown device')
  })

  it('keeps the token of an invitation after the #', () => {
    expect(new URL(invitationLink('abc', 'http://nas.local')).hash).toBe('#/invite/abc')
  })
})
