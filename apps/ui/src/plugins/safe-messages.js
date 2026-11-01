// Makes Buefy's toasts, snackbars, notifications, dialogs and modals safe to
// use with untrusted text.
//
// Buefy renders a notice's `message` (and a modal's string `content`) with
// v-html. Messages often carry text from the server or an app store: error
// messages, app names and titles. So every message is shown as plain text
// unless the caller marks markup it wrote itself with trustedHtml(), which
// is also sanitised with DOMPurify against a short allowlist.
import DOMPurify from 'dompurify'

// Escapes the characters that can start or end a tag or an attribute value.
// "&" is left alone on purpose: vue-i18n (escapeParameterHtml) has already
// turned parameters into entities such as "&lt;", and escaping them again
// would show "&lt;" on screen. An entity can't create an element, and these
// strings only ever become element content.
export function escapeHtml(text) {
	return String(text).replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#39;')
}

// Markup the app's own messages use: line breaks, emphasis, short lists.
const ALLOWED_TAGS = Object.freeze(['b', 'strong', 'i', 'em', 'u', 'br', 'p', 'div', 'span', 'ul', 'ol', 'li', 'h4', 'h5', 'h6', 'small', 'code'])
const ALLOWED_ATTR = Object.freeze(['class'])

// A separate instance, so hooks or settings added to the shared DOMPurify
// elsewhere (e.g. by vue-dompurify-html) can't loosen this one.
const purify = typeof window !== 'undefined' ? DOMPurify(window) : DOMPurify

/**
 * Sanitises markup with the allowlist above, plus `tags` and `attrs` for a
 * single call. Without a DOM (DOMPurify unsupported) it fails closed and
 * escapes everything.
 * @param {string} markup
 * @param {{tags?: string[], attrs?: string[]}} [extra]
 * @returns {string}
 */
export function sanitizeHtml(markup, { tags = [], attrs = [] } = {}) {
	if (!purify.isSupported) return escapeHtml(markup)
	return purify.sanitize(String(markup), {
		ALLOWED_TAGS: [...ALLOWED_TAGS, ...tags],
		ALLOWED_ATTR: [...ALLOWED_ATTR, ...attrs],
		ALLOW_DATA_ATTR: false,
		ALLOW_ARIA_ATTR: false,
	})
}

class TrustedHtml {
	constructor(html) {
		this.html = html
		Object.freeze(this)
	}

	toString() {
		return this.html
	}
}

/**
 * Marks markup written by the app (not text from the server or an app store)
 * so a notice renders it as HTML. Untrusted values must not be concatenated
 * into it; pass them as vue-i18n parameters, which are escaped.
 * @param {string} markup
 * @param {{tags?: string[], attrs?: string[]}} [extra] tags/attributes allowed for this message only
 */
export function trustedHtml(markup, extra) {
	return new TrustedHtml(sanitizeHtml(markup, extra))
}

/**
 * What a Buefy notice may receive for its v-html `message`: the sanitised
 * markup of a trustedHtml() value, VNodes (Buefy renders those as a slot)
 * unchanged, and everything else as escaped text.
 */
export function toSafeMessage(message) {
	if (message instanceof TrustedHtml) return message.html
	if (message === undefined || message === null || Array.isArray(message)) return message
	return escapeHtml(message)
}

function safeParams(params, field) {
	if (typeof params === 'string' || params instanceof TrustedHtml) return { [field]: toSafeMessage(params) }
	if (!params || typeof params !== 'object' || !(field in params)) return params
	return { ...params, [field]: toSafeMessage(params[field]) }
}

// Buefy's programmatic APIs and the parameter each renders with v-html.
const SINKS = Object.freeze({
	toast: { field: 'message', methods: ['open'] },
	snackbar: { field: 'message', methods: ['open'] },
	notification: { field: 'message', methods: ['open'] },
	dialog: { field: 'message', methods: ['alert', 'confirm', 'prompt'] },
	modal: { field: 'content', methods: ['open'] },
})
const WRAPPED = Symbol('safe-messages')

/**
 * Wraps the methods of Buefy's programmatic objects in place. They are the
 * same objects Buefy exports (ToastProgrammatic, ...), so direct imports are
 * covered too. Safe to call more than once.
 * @param {object} buefy Vue.prototype.$buefy
 */
export function secureBuefy(buefy) {
	if (!buefy) return buefy
	for (const [name, { field, methods }] of Object.entries(SINKS)) {
		const api = buefy[name]
		if (!api) continue
		for (const method of methods) {
			const original = api[method]
			if (typeof original !== 'function' || original[WRAPPED]) continue
			const wrapped = function (params, ...rest) {
				return original.call(api, safeParams(params, field), ...rest)
			}
			wrapped[WRAPPED] = true
			api[method] = wrapped
		}
	}
	return buefy
}

// Vue plugin: Vue.use(SafeMessages) after Vue.use(Buefy).
export default {
	install(Vue) {
		if (!Vue.prototype.$buefy) throw new Error('safe-messages: install Buefy first')
		secureBuefy(Vue.prototype.$buefy)
	},
}
