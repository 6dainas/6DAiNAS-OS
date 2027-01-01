import { beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => vi.fn())
vi.mock('./http', async (importOriginal) => ({ ...await importOriginal<typeof import('./http')>(), apiRequest: api }))

import { linksService } from './links'

const PATH = '/v1/users/current/custom/link'
let stored: unknown
const posted = () => JSON.parse(api.mock.calls.find(([, options]) => options?.method === 'POST')![1].body)

describe('linksService', () => {
  beforeEach(() => {
    stored = [
      { name: 'Router', hostname: 'http://192.168.1.1', icon: 'https://x.test/r.png', app_type: 'LinkApp', status: 'running', extra: 1 },
      { name: 'Old', host: 'https://old.test', type: 'LinkApp', state: 'running', custom_id: 'x' },
      { name: 'Bad', hostname: 'javascript:alert(1)', app_type: 'LinkApp' },
    ]
    api.mockReset().mockImplementation(async (_path: string, options?: { method?: string }) => (options?.method === 'POST' ? {} : { data: stored }))
  })

  it('reads the list of the classic UI, old entries too, and opens only web addresses', async () => {
    expect(await linksService.list()).toEqual([
      { name: 'Bad', address: 'javascript:alert(1)', url: undefined, iconUrl: undefined },
      { name: 'Old', address: 'https://old.test', url: 'https://old.test/', iconUrl: undefined },
      { name: 'Router', address: 'http://192.168.1.1', url: 'http://192.168.1.1/', iconUrl: 'https://x.test/r.png' },
    ])
    stored = ''
    expect(await linksService.list()).toEqual([])
  })

  it('adds, renames and removes without touching the other links', async () => {
    await linksService.save({ name: ' Docs ', address: 'https://docs.test/a', icon: '' })
    expect(api.mock.calls.every(([path]) => path === PATH)).toBe(true)
    expect(posted()).toHaveLength(4)
    expect(posted()[3]).toEqual({ name: 'Docs', hostname: 'https://docs.test/a', icon: '', app_type: 'LinkApp', status: 'running' })

    api.mockClear()
    await linksService.save({ name: 'Gateway', address: 'http://10.0.0.1', icon: '' }, 'Router')
    expect(posted()[0]).toMatchObject({ name: 'Gateway', hostname: 'http://10.0.0.1', extra: 1 })
    expect(posted()).toHaveLength(3)

    api.mockClear()
    await linksService.remove('Router')
    expect(posted().map((item: { name: string }) => item.name)).toEqual(['Old', 'Bad'])
  })

  it('refuses other addresses and names in use, and never writes over a list it can’t read', async () => {
    await expect(linksService.save({ name: 'A', address: 'ftp://a.test', icon: '' })).rejects.toThrow('http://')
    await expect(linksService.save({ name: 'A', address: 'a.test', icon: '' })).rejects.toThrow('http://')
    await expect(linksService.save({ name: 'Router', address: 'https://a.test', icon: '' })).rejects.toThrow('already a link')
    stored = 'not a list'
    await expect(linksService.save({ name: 'A', address: 'https://a.test', icon: '' })).rejects.toThrow('can’t be read')
    expect(api.mock.calls.some(([, options]) => options?.method === 'POST')).toBe(false)
  })
})
