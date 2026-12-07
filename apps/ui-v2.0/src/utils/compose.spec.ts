import { describe, expect, it } from 'vitest'
import { composeAppName, hasServicesSection, publishedPorts } from './compose'

describe('compose helpers', () => {
  const yaml = [
    'name: "media-stack" # project',
    'services:',
    '  web:',
    '    image: nginx',
    '    environment:',
    '      - TZ=UTC',
    '    ports:',
    '      - "8080:80"',
    '      - 127.0.0.1:8443:443/tcp',
    '      - target: 53',
    '        published: "5353"',
    '  child:',
    '    name: ignored',
  ].join('\n')

  it('reads the top-level project name only', () => {
    expect(composeAppName(yaml)).toBe('media-stack')
    expect(composeAppName('services:\n  a:\n    name: nested\n')).toBeUndefined()
  })

  it('detects the services section', () => {
    expect(hasServicesSection(yaml)).toBe(true)
    expect(hasServicesSection('name: x\n')).toBe(false)
  })

  it('lists published host ports from short and long syntax', () => {
    expect(publishedPorts(yaml)).toEqual(['5353', '8080', '8443'])
  })
})
