import { describe, expect, test } from 'vitest'
import { buildAppUrl, safeExternalUrl } from './app_url'

const NAS = '192.168.1.20'

describe('buildAppUrl', () => {
	test.each([
		[{ port: '8096', index: '/web' }, 'http://192.168.1.20:8096/web'],
		[{ scheme: 'https', port: '8443', index: '/' }, 'https://192.168.1.20:8443/'],
		[{ scheme: 'HTTP', hostname: 'jellyfin.local', port: 8096 }, 'http://jellyfin.local:8096/'],
		[{ port: '3000', index: 'admin' }, 'http://192.168.1.20:3000/admin'],
		[{ port: '8080', index: '?tab=1' }, 'http://192.168.1.20:8080/?tab=1'],
		[{ hostname: '[fe80::1]', port: '8080' }, 'http://[fe80::1]:8080/'],
		// a leading "@" in the path stays a path: the browser still goes to the NAS
		[{ port: '8080', index: '@evil.example' }, 'http://192.168.1.20:8080/@evil.example'],
	])('builds a URL for normal app metadata %#', (app, expected) => {
		expect(buildAppUrl(app, NAS)).toBe(expected)
	})

	test.each([
		['javascript scheme', { scheme: 'javascript', hostname: '%0aalert(document.domain)//', index: '' }],
		['data scheme', { scheme: 'data', hostname: 'text/html,<script>alert(1)</script>' }],
		['vbscript scheme', { scheme: 'vbscript' }],
		['script in hostname', { hostname: 'x"><script>alert(1)</script>' }],
		['userinfo trick via hostname', { hostname: 'nas@evil.example' }],
		['protocol-relative path', { port: '80', index: '//evil.example/' }],
		['non-numeric port', { port: '80/evil' }],
		['port out of range', { port: '70000' }],
		['newline in path', { index: '/a\njavascript:alert(1)' }],
		['backslash in path', { index: '/\\evil.example' }],
	])('rejects %s', (_, app) => {
		expect(buildAppUrl(app, NAS)).toBeNull()
	})
})

describe('safeExternalUrl', () => {
	test('allows http and https links', () => {
		expect(safeExternalUrl('http://192.168.1.5:9000/')).toBe('http://192.168.1.5:9000/')
		expect(safeExternalUrl('https://example.com/a?b=1')).toBe('https://example.com/a?b=1')
	})
	test.each(['javascript:alert(1)', 'JaVaScRiPt:alert(1)', 'data:text/html,<script>alert(1)</script>', 'not a url', ''])(
		'rejects %s', (raw) => {
			expect(safeExternalUrl(raw)).toBeNull()
		})
})
