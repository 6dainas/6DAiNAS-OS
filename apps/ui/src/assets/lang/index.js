import names from './names'

// One download per language, and only for the language in use. English is
// built in (plugins/i18n.js), because it is the fallback for all the others.
const files = require.context('./', false, /(?<!en_US)\.json$/, 'lazy')
const paths = Object.fromEntries(
	files.keys().map(path => [path.replace(/(\.\/|\.json$)/g, '').toLowerCase(), path])
)

export { names }

/**
 * @param {string} lang e.g. fr_fr
 * @returns {Promise<object|undefined>} its messages, or undefined if the UI
 * doesn't have that language (or for English, which is built in)
 */
export async function loadMessages(lang) {
	if (!paths[lang])
		return undefined
	const messages = await files(paths[lang])
	return messages.default || messages
}
