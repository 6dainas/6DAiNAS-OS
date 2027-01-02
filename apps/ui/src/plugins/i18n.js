import Vue      from 'vue'
import VueI18n  from 'vue-i18n'
import { loadMessages } from '@/assets/lang'
import en_us from '@/assets/lang/en_US.json'
import { i18nOptions } from './i18n-options'

Vue.use(VueI18n)

// The saved language, or the browser's on a first visit (as in App.vue).
const first = localStorage.getItem('lang') || (navigator.language || '').toLowerCase().replace('-', '_')

const i18n = new VueI18n({
	...i18nOptions,
	locale: first.includes('_') ? first : 'en_us',
	messages: { en_us }
})

let wanted = i18n.locale

/**
 * Switches the UI to a language once its messages are there. If they can't be
 * loaded, the UI is in English (the fallback) until the next switch or reload.
 * @param {string} lang e.g. fr_fr
 */
export async function setLocale(lang) {
	wanted = lang
	try {
		if (!i18n.availableLocales.includes(lang)) {
			const messages = await loadMessages(lang)
			if (messages)
				i18n.setLocaleMessage(lang, messages)
		}
	} catch (error) {
		console.error(error)
	}
	// Someone may have picked another language in the meantime.
	if (wanted === lang)
		i18n.locale = lang
}

export default i18n
