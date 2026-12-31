import { describe, expect, it, vi } from 'vitest'

vi.mock('../plugins/i18n', () => ({ default: { t: key => key } }))
const { apiErrorMessage } = await import('./errors.js')

const GENERAL = 'The request failed. Check the connection to your device and try again.'

describe('apiErrorMessage (#47)', () => {
	it('uses the message of the server', () => {
		expect(apiErrorMessage({ response: { data: { message: 'No space left' } } })).toBe('No space left')
		expect(apiErrorMessage({ response: { data: { data: '', message: 'b' } } }, ['data', 'message'])).toBe('b')
	})

	it.each([
		['no response', new Error('Network Error')],
		['an empty body', { response: { status: 502, data: '' } }],
		['a message that is not text', { response: { data: { message: { code: 1 } } } }],
		['nothing', undefined],
	])('has a general message for %s', (_, error) => {
		expect(apiErrorMessage(error)).toBe(GENERAL)
	})
})
