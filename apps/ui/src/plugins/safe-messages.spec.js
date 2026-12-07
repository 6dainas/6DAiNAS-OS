// @vitest-environment jsdom
import Buefy from 'buefy'
import Vue from 'vue'
import VueI18n from 'vue-i18n'
import { afterEach, beforeAll, describe, expect, test } from 'vitest'
import { i18nOptions } from './i18n-options'
import SafeMessages, { escapeHtml, sanitizeHtml, secureBuefy, toSafeMessage, trustedHtml } from './safe-messages'

// An app title or server message an attacker controls.
const PAYLOAD = '<img src=x onerror="window.__xss=1">Evil <b>app</b>'

Vue.use(VueI18n)
// The app's real options, with one of the app's real messages.
const newI18n = () => new VueI18n({ ...i18nOptions, locale: 'en_us', messages: { en_us: { '{title} rebulid completed': '{title} rebulid completed' } } })

describe('escapeHtml', () => {
	test('turns markup into text', () => {
		expect(escapeHtml(PAYLOAD)).toBe('&lt;img src=x onerror=&quot;window.__xss=1&quot;&gt;Evil &lt;b&gt;app&lt;/b&gt;')
		expect(escapeHtml(`it's "quoted"`)).toBe('it&#39;s &quot;quoted&quot;')
	})

	test('keeps entities, so vue-i18n-escaped parameters are not escaped twice', () => {
		expect(escapeHtml('a &lt;b&gt; &amp; c')).toBe('a &lt;b&gt; &amp; c')
	})

	test('stringifies other values', () => {
		expect(escapeHtml(404)).toBe('404')
	})
})

describe('sanitizeHtml / trustedHtml', () => {
	test.each([
		['script element', '<b>x</b><script>window.__xss=1</script>', '<b>x</b>'],
		['event handler', '<b onclick="window.__xss=1">x</b>', '<b>x</b>'],
		['img with onerror', '<img src=x onerror="window.__xss=1">x', 'x'],
		['javascript: link', '<a href="javascript:window.__xss=1">x</a>', 'x'],
		['iframe', '<iframe src="https://evil.example"></iframe>x', 'x'],
		['svg', '<svg onload="window.__xss=1"><circle/></svg>x', 'x'],
		['style attribute', '<span style="position:fixed">x</span>', '<span>x</span>'],
		['data attribute', '<span data-x="1">x</span>', '<span>x</span>'],
		['form controls by default', '<input type="checkbox" id="c">x', 'x'],
	])('removes %s', (_, input, expected) => {
		expect(sanitizeHtml(input)).toBe(expected)
	})

	test('keeps the markup the app uses', () => {
		const html = '<div class="nobrk"><h4 class="title is-5">A</h4><p class="mb-3">B<br>C</p><ul><li>1. <b>x</b></li></ul></div>'
		expect(sanitizeHtml(html)).toBe(html)
	})

	test('extra tags and attributes apply to that call only', () => {
		const html = '<div class="mt-4"><input type="checkbox" id="checkDelConfig">Delete userdata</div>'
		expect(sanitizeHtml(html, { tags: ['input'], attrs: ['type', 'id'] })).toBe(html)
		expect(sanitizeHtml(html)).toBe('<div class="mt-4">Delete userdata</div>')
	})

	test('trustedHtml carries sanitised markup', () => {
		expect(String(trustedHtml('Are you sure you want to <b>delete</b>?<img src=x onerror=alert(1)>'))).toBe('Are you sure you want to <b>delete</b>?')
	})
})

describe('toSafeMessage', () => {
	test('escapes plain strings', () => {
		expect(toSafeMessage(PAYLOAD)).toBe(escapeHtml(PAYLOAD))
	})

	test('uses the sanitised markup of trustedHtml values', () => {
		expect(toSafeMessage(trustedHtml('<b>x</b><script>1</script>'))).toBe('<b>x</b>')
	})

	test('passes VNode arrays and empty values through', () => {
		const vnodes = [{ tag: 'div' }]
		expect(toSafeMessage(vnodes)).toBe(vnodes)
		expect(toSafeMessage(undefined)).toBeUndefined()
		expect(toSafeMessage(null)).toBeNull()
	})

	test('stringifies and escapes other values', () => {
		expect(toSafeMessage(500)).toBe('500')
		expect(toSafeMessage({ toString: () => '<b>x</b>' })).toBe('&lt;b&gt;x&lt;/b&gt;')
	})
})

describe('vue-i18n options', () => {
	test('parameters are escaped, and stay readable text in a notice', () => {
		const translated = newI18n().t('{title} rebulid completed', { title: `${PAYLOAD} it's` })
		expect(translated).not.toContain('<img')
		// The notice renders it as HTML: the entities decode to the original text, once.
		const el = document.createElement('div')
		el.innerHTML = toSafeMessage(translated)
		expect(el.querySelector('img')).toBeNull()
		expect(el.textContent).toBe(`${PAYLOAD} it's rebulid completed`)
	})
})

describe('buefy notices with the plugin installed', () => {
	let buefy

	beforeAll(() => {
		Vue.use(Buefy)
		Vue.use(SafeMessages)
		buefy = Vue.prototype.$buefy
	})

	afterEach(() => {
		document.body.innerHTML = ''
	})

	// Returns the DOM a programmatic call rendered.
	async function render(open) {
		const component = open()
		await Vue.nextTick()
		return component.$el
	}

	test.each([
		['toast.open', () => buefy.toast.open({ message: PAYLOAD, queue: false })],
		['toast.open(string)', () => buefy.toast.open(PAYLOAD)],
		['snackbar.open', () => buefy.snackbar.open({ message: PAYLOAD, queue: false })],
		['notification.open', () => buefy.notification.open({ message: PAYLOAD })],
		['dialog.alert', () => buefy.dialog.alert({ title: 'Attention', message: PAYLOAD })],
		['dialog.alert(string)', () => buefy.dialog.alert(PAYLOAD)],
		['dialog.confirm', () => buefy.dialog.confirm({ message: PAYLOAD })],
		['dialog.prompt', () => buefy.dialog.prompt({ message: PAYLOAD })],
		['modal.open({content})', () => buefy.modal.open({ content: PAYLOAD })],
		['modal.open(string)', () => buefy.modal.open(PAYLOAD)],
	])('%s renders an attacker-controlled message as text', async (_, open) => {
		const el = await render(open)
		expect(el.querySelector('img')).toBeNull()
		expect(el.querySelector('b')).toBeNull()
		expect(el.textContent).toContain('<img src=x onerror="window.__xss=1">Evil <b>app</b>')
	})

	test('an app title passed through $t renders as text', async () => {
		const el = await render(() => buefy.toast.open({ message: newI18n().t('{title} rebulid completed', { title: PAYLOAD }), queue: false }))
		expect(el.querySelector('img')).toBeNull()
		expect(el.textContent).toContain(`${PAYLOAD} rebulid completed`)
	})

	test('trustedHtml keeps intended markup, e.g. the uninstall checkbox', async () => {
		const message = trustedHtml(
			'Data cannot be recovered after deletion! <br/>Continue?<br/><div class="is-flex mt-4"><input type="checkbox" id="checkDelConfig">Delete userdata</div><img src=x onerror="window.__xss=1">',
			{ tags: ['input'], attrs: ['type', 'id'] },
		)
		const el = await render(() => buefy.dialog.confirm({ title: 'Attention', message }))
		expect(el.querySelectorAll('.media-content br')).toHaveLength(2)
		expect(document.getElementById('checkDelConfig').type).toBe('checkbox')
		expect(el.querySelector('img')).toBeNull()
	})

	test('VNode messages still render as a slot', async () => {
		const vm = new Vue()
		const el = await render(() => buefy.toast.open({ message: [vm.$createElement('em', 'from a vnode')], queue: false }))
		expect(el.querySelector('em').textContent).toBe('from a vnode')
	})

	test('does not modify the caller\'s params object', () => {
		const params = { message: PAYLOAD, queue: false }
		buefy.toast.open(params)
		expect(params.message).toBe(PAYLOAD)
	})

	test('wrapping twice is a no-op', () => {
		const open = buefy.toast.open
		secureBuefy(buefy)
		expect(buefy.toast.open).toBe(open)
	})
})
