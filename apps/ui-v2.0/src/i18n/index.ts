/**
 * The languages of UI 2.0. The English text is the key, so a page reads as
 * plain English and a text without a translation is shown in English.
 *
 * A language is loaded once, before the app is (see main.ts), and choosing
 * another one reloads the page. That keeps `t` usable everywhere, also for
 * lists that a module builds when it is loaded.
 */

export const LANGUAGES = {
  en_us: 'English',
  ar_sa: 'العربية',
  be_by: 'Беларуская мова',
  bg_bg: 'Български',
  ca_es: 'Català-valencià',
  cs_cz: 'Čeština',
  de_de: 'Deutsch',
  el_gr: 'Ελληνικά',
  es_es: 'Español',
  fr_fr: 'Français',
  hr_hr: 'Hrvatski',
  hu_hu: 'Magyar',
  id_id: 'Bahasa Indonesia',
  it_it: 'Italiano',
  ja_jp: '日本語',
  ko_kr: '한국어',
  nl_nl: 'Nederlands',
  no_no: 'Norsk',
  pl_pl: 'Polski',
  pt_br: 'Português (Brasil)',
  pt_pt: 'Português',
  ro_ro: 'Română',
  ru_ru: 'Русский',
  sk_sk: 'Slovenčina',
  sl_si: 'Slovenščina',
  sv_se: 'Svenska',
  tr_tr: 'Türkçe',
  uk_ua: 'Українська',
  vi_vn: 'Tiếng Việt',
  zh_cn: '简体中文',
  zh_tw: '繁體中文',
} as const

export type Language = keyof typeof LANGUAGES
type Messages = Record<string, string>

const STORAGE_KEY = 'lang'
const files = import.meta.glob<Messages>(['./messages/*.json', '!./messages/en_us.json'], { import: 'default' })
const RIGHT_TO_LEFT = new Set<Language>(['ar_sa'])

let current: Language = 'en_us'
let messages: Messages = {}

/** The supported language for a code such as `de_de`, `de-DE` or `de`, if there is one. */
export function matchLanguage(code: unknown): Language | undefined {
  if (typeof code !== 'string' || !code) return undefined
  const wanted = code.toLowerCase().replace(/-/g, '_')
  if (Object.hasOwn(LANGUAGES, wanted)) return wanted as Language
  if (/^zh_(hant|hk|mo)/.test(wanted)) return 'zh_tw'
  if (/^(nb|nn)(_|$)/.test(wanted)) return 'no_no'
  const base = wanted.split('_')[0]
  if (base === 'en') return 'en_us'
  if (base === 'zh') return 'zh_cn'
  return (Object.keys(LANGUAGES) as Language[]).find((language) => language.startsWith(`${base}_`))
}

/** The language chosen in this browser (either UI saves it here), else the browser's own. */
export function savedLanguage(): Language {
  let saved: string | null = null
  try { saved = localStorage.getItem(STORAGE_KEY) } catch { /* no storage: use the browser's language */ }
  return matchLanguage(saved) ?? matchLanguage(navigator.language) ?? 'en_us'
}

export function rememberLanguage(language: Language): void {
  try { localStorage.setItem(STORAGE_KEY, language) } catch { /* only kept until the page closes */ }
}

/** Loads a language. A file that does not load leaves the UI in English. */
export async function loadLanguage(language: Language = savedLanguage()): Promise<void> {
  current = 'en_us'
  messages = {}
  const load = files[`./messages/${language}.json`]
  if (load) {
    try {
      messages = await load()
      current = language
    } catch { /* English */ }
  }
  document.documentElement.lang = languageTag()
  document.documentElement.dir = RIGHT_TO_LEFT.has(current) ? 'rtl' : 'ltr'
}

export function currentLanguage(): Language {
  return current
}

function languageTag(): string {
  if (current === 'en_us') return 'en'
  const [language, region] = current.split('_')
  return `${language === 'no' ? 'nb' : language}-${region.toUpperCase()}`
}

/** The locale for dates and numbers. English keeps the format of the browser, or the one given. */
export function dateLocale(english?: string): string | undefined {
  return current === 'en_us' ? english : languageTag()
}

/** The text in the chosen language, with `{name}` replaced by the value called `name`. */
export function t(text: string, values?: Record<string, unknown>): string {
  const message = (Object.hasOwn(messages, text) && messages[text]) || text
  return values
    ? message.replace(/\{(\w+)\}/g, (whole, name: string) => Object.hasOwn(values, name) ? String(values[name] ?? '') : whole)
    : message
}
