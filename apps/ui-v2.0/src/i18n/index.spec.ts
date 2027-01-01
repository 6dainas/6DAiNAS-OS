// The check also runs here, so CI fails for a text without an English entry or one that cannot be translated.
// @ts-expect-error plain script without types
import { problems } from '../../scripts/i18n.mjs'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { currentLanguage, dateLocale, LANGUAGES, loadLanguage, matchLanguage, savedLanguage, t } from '.'

beforeEach(() => localStorage.clear())
afterEach(async () => {
  localStorage.clear()
  await loadLanguage('en_us')
})

describe('languages', () => {
  it('has every text in en_us.json, and no text that cannot be translated', () => {
    expect(problems()).toEqual([])
  })

  it('has a file that loads for every language in the list', async () => {
    for (const language of Object.keys(LANGUAGES) as Array<keyof typeof LANGUAGES>) {
      await loadLanguage(language)
      expect(currentLanguage()).toBe(language)
      if (language !== 'en_us') expect(t('Sign in')).not.toBe('Sign in')
    }
  })

  it('accepts the codes of the classic UI and of browsers', () => {
    expect(matchLanguage('de_de')).toBe('de_de')
    expect(matchLanguage('pt-BR')).toBe('pt_br')
    expect(matchLanguage('fr-CH')).toBe('fr_fr')
    expect(matchLanguage('en-IN')).toBe('en_us')
    expect(matchLanguage('nb-NO')).toBe('no_no')
    expect(matchLanguage('zh-Hant-TW')).toBe('zh_tw')
    expect(matchLanguage('ta-IN')).toBeUndefined()
    expect(matchLanguage(undefined)).toBeUndefined()
  })

  it('uses the saved choice before the language of the browser', () => {
    expect(savedLanguage()).toBe('en_us')
    localStorage.setItem('lang', 'ja_jp')
    expect(savedLanguage()).toBe('ja_jp')
  })

  it('shows English for a text without a translation, and fills in values', async () => {
    await loadLanguage('de_de')
    expect(t('Open {name}', { name: 'Jellyfin' })).toBe('Jellyfin öffnen')
    expect(t('No such text for {name} {other}', { name: 'a$&b' })).toBe('No such text for a$&b {other}')
    expect(t('constructor')).toBe('constructor')
  })

  it('sets the language, direction and date format of the page', async () => {
    await loadLanguage('ar_sa')
    expect([document.documentElement.lang, document.documentElement.dir]).toEqual(['ar-SA', 'rtl'])
    expect(dateLocale('en-GB')).toBe('ar-SA')
    await loadLanguage('en_us')
    expect([document.documentElement.lang, document.documentElement.dir]).toEqual(['en', 'ltr'])
    expect(dateLocale('en-GB')).toBe('en-GB')
    expect(dateLocale()).toBeUndefined()
  })
})
