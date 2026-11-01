// @vitest-environment jsdom
// vue-dompurify-html 2.x asks for dompurify ^2, but the workspace overrides it
// to the patched 3.x line (root package.json, pnpm.overrides). This checks the
// directive still sanitises with that version and the app's config (main.js).
import Vue from 'vue'
import VueDOMPurifyHTML from 'vue-dompurify-html'
import { describe, expect, test } from 'vitest'

Vue.use(VueDOMPurifyHTML, { default: { ALLOWED_ATTR: ['target', 'href'] } })

function render(html) {
	const vm = new Vue({
		data: { html },
		render(h) {
			return h('div', { directives: [{ name: 'dompurify-html', value: this.html }] })
		},
	}).$mount()
	return vm
}

describe('v-dompurify-html', () => {
	test('strips scripts and event handlers, keeps links', () => {
		const vm = render('<a href="https://example.com" target="_blank" onclick="window.__xss=1">ok</a><img src=x onerror="window.__xss=1"><script>window.__xss=1</script>')
		const el = vm.$el
		expect(el.querySelector('script')).toBeNull()
		expect(el.querySelector('[onclick], [onerror]')).toBeNull()
		expect(el.querySelector('a').getAttribute('href')).toBe('https://example.com')
		expect(el.querySelector('a').getAttribute('target')).toBe('_blank')
	})

	test('drops javascript: URLs', () => {
		const el = render('<a href="javascript:window.__xss=1">x</a>').$el
		expect(el.querySelector('a').getAttribute('href')).toBeNull()
	})

	test('updates when the bound value changes', async () => {
		const vm = render('<b>one</b>')
		vm.html = '<i>two</i><script>window.__xss=1</script>'
		await Vue.nextTick()
		expect(vm.$el.innerHTML).toBe('<i>two</i>')
	})
})
