import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { apiRequest } from './http'
import { saveLanguage, syncLanguage } from './language'

vi.mock('./http', async (original) => ({ ...await original<typeof import('./http')>(), apiRequest: vi.fn() }))
const request = vi.mocked(apiRequest)
const saved = () => JSON.parse(String(request.mock.calls.find(([, options]) => options?.method === 'POST')?.[1]?.body))

beforeEach(() => localStorage.clear())
afterEach(() => { request.mockReset(); localStorage.clear() })

describe('language of the account', () => {
  it('changes only the language in the settings of the classic UI', async () => {
    request.mockResolvedValueOnce({ data: { lang: 'en_us', rss_switch: true, search_engine: 'x' } }).mockResolvedValueOnce({})
    await saveLanguage('fr_fr')
    expect(saved()).toEqual({ lang: 'fr_fr', rss_switch: true, search_engine: 'x' })
    expect(localStorage.getItem('lang')).toBe('fr_fr')
  })

  it('adds the defaults of the classic UI for an account without settings', async () => {
    request.mockResolvedValueOnce({ data: '' }).mockResolvedValueOnce({})
    await saveLanguage('fr_fr')
    expect(saved()).toMatchObject({ lang: 'fr_fr', widgets_switch: true, search_switch: true })
  })

  it('does not overwrite settings it cannot read, and keeps the old choice when saving fails', async () => {
    request.mockResolvedValueOnce({ data: 'broken' })
    await expect(saveLanguage('fr_fr')).rejects.toThrow()
    expect(request).toHaveBeenCalledTimes(1)
    request.mockResolvedValueOnce({ data: { lang: 'en_us' } }).mockRejectedValueOnce(new Error('offline'))
    await expect(saveLanguage('fr_fr')).rejects.toThrow('offline')
    expect(localStorage.getItem('lang')).toBeNull()
  })

  it('takes over the saved language once', async () => {
    request.mockResolvedValue({ data: { lang: 'de_de' } })
    expect(await syncLanguage()).toBe(true)
    expect(localStorage.getItem('lang')).toBe('de_de')
    expect(await syncLanguage()).toBe(false)
  })

  it('keeps the language of this browser when none or an unknown one is saved', async () => {
    request.mockResolvedValueOnce({ data: {} }).mockResolvedValueOnce({ data: { lang: 'xx_xx' } })
    expect(await syncLanguage()).toBe(false)
    expect(await syncLanguage()).toBe(false)
  })
})
