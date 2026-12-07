// @vitest-environment jsdom
import { describe, expect, test } from 'vitest'
import { renderMarkdown } from './markdown'

function dom(html) {
	const el = document.createElement('div')
	el.innerHTML = html
	return el
}

describe('renderMarkdown', () => {
	test('renders the markdown app store descriptions use', () => {
		const el = dom(renderMarkdown('# Title\n\nSome **bold** text\nnext line\n\n- one\n- two\n\n| a | b |\n|---|---|\n| 1 | 2 |'))
		expect(el.querySelector('h1').textContent).toBe('Title')
		expect(el.querySelector('strong').textContent).toBe('bold')
		expect(el.querySelector('p br')).not.toBeNull()
		expect(el.querySelectorAll('li')).toHaveLength(2)
		expect(el.querySelector('table td').textContent).toBe('1')
	})

	test('opens external links in a new tab', () => {
		const a = dom(renderMarkdown('[site](https://example.com)')).querySelector('a')
		expect(a.getAttribute('href')).toBe('https://example.com')
		expect(a.getAttribute('target')).toBe('_blank')
		expect(a.getAttribute('rel')).toBe('noopener noreferrer')
	})

	test('keeps images, highlights code', () => {
		const el = dom(renderMarkdown('![logo](https://example.com/a.png)\n\n```js\nconst a = 1\n```'))
		expect(el.querySelector('img').getAttribute('src')).toBe('https://example.com/a.png')
		expect(el.querySelector('pre.hljs code .hljs-keyword').textContent).toBe('const')
	})

	test('strips scripts, event handlers and javascript: links', () => {
		const html = renderMarkdown('<script>window.__xss=1</script><img src=x onerror="window.__xss=1">\n\n[x](javascript:alert(1)) <a href="javascript:alert(1)">y</a>')
		const el = dom(html)
		expect(el.querySelector('script')).toBeNull()
		expect(el.querySelector('[onerror]')).toBeNull()
		expect(el.querySelectorAll('a')).toHaveLength(1)
		expect(el.querySelector('a').hasAttribute('href')).toBe(false)
	})

	test('empty input renders nothing', () => {
		expect(renderMarkdown('')).toBe('')
		expect(renderMarkdown(undefined)).toBe('')
	})
})
