import { describe, expect, test } from 'vitest'
import { ATTACK_MAP_APP_NAME, ATTACK_MAP_PATH, uiV2PathFor } from './system_apps'

describe('uiV2PathFor', () => {
	test('Attack Map opens the UI 2.0 Security page', () => {
		expect(ATTACK_MAP_PATH).toBe('/ui-v2/#/security')
		expect(uiV2PathFor(ATTACK_MAP_APP_NAME)).toBe('/ui-v2/#/security')
	})

	test('stays on the same origin', () => {
		const url = new URL(uiV2PathFor(ATTACK_MAP_APP_NAME), 'http://192.168.1.20')
		expect(url.origin).toBe('http://192.168.1.20')
		expect(url.pathname).toBe('/ui-v2/')
		expect(url.hash).toBe('#/security')
	})

	test.each(['App Store', 'Files', '', undefined])('returns null for %s', (name) => {
		expect(uiV2PathFor(name)).toBeNull()
	})
})
