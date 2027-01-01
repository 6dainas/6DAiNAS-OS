import { matchLanguage, rememberLanguage, savedLanguage, t, type Language } from '@/i18n'
import { ApiError, apiRequest } from './http'

/**
 * The language is kept per account, in the settings the classic UI also reads
 * and writes, so one choice covers both UIs.
 */
const SYSTEM_PATH = '/v1/users/current/custom/system'

/** What the classic UI saves for an account that has no settings yet. It shows nothing that is missing here. */
const CLASSIC_DEFAULTS = {
  search_engine: 'https://duckduckgo.com/?q=',
  search_switch: true,
  recommend_switch: true,
  shortcuts_switch: true,
  widgets_switch: true,
  existing_apps_switch: true,
  rss_switch: false,
}

async function readSettings(): Promise<Record<string, unknown> | null> {
  const response = await apiRequest<{ data?: unknown }>(SYSTEM_PATH)
  const data = response?.data
  if (data === undefined || data === null || data === '') return null
  // Saving over settings that can't be read would lose them.
  if (typeof data !== 'object' || Array.isArray(data)) throw new ApiError(t('The saved settings can’t be read.'), 502)
  return data as Record<string, unknown>
}

/** Saves the language for this account and this browser. The page shows it after it is loaded again. */
export async function saveLanguage(language: Language): Promise<void> {
  const settings = await readSettings() ?? CLASSIC_DEFAULTS
  await apiRequest(SYSTEM_PATH, { method: 'POST', body: JSON.stringify({ ...settings, lang: language }) })
  rememberLanguage(language)
}

/** Takes over the language saved for the account. True when it is another one than this browser had. */
export async function syncLanguage(): Promise<boolean> {
  const language = matchLanguage((await readSettings())?.lang)
  if (!language || language === savedLanguage()) return false
  rememberLanguage(language)
  // A browser that keeps nothing would load the page again forever.
  return savedLanguage() === language
}
