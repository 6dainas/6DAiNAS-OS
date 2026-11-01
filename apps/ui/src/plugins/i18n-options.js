// VueI18n options shared by the app (plugins/i18n.js) and its unit tests.
export const i18nOptions = Object.freeze({
	fallbackLocale: 'en_us',
	silentTranslationWarn: true,
	// Escape <, >, " and ' in parameters, e.g. $t('{title} is OK', { title }).
	// Parameters often hold app titles or names from an app store, and a
	// translated string can end up in HTML (toasts, dialogs).
	escapeParameterHtml: true,
})
