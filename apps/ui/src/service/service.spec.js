import { beforeEach, describe, expect, it, vi } from 'vitest'

const stored = {}
vi.stubGlobal('localStorage', {
	getItem: key => stored[key] ?? null,
	setItem: (key, value) => { stored[key] = String(value) },
	removeItem: (key) => { delete stored[key] },
})
const replace = vi.hoisted(() => vi.fn(() => Promise.resolve()))
vi.mock('@/router', () => ({ default: { replace } }))
vi.mock('@/store', () => ({ default: { commit: vi.fn() } }))

const { api, instance } = await import('./service.js')
const { clearSession, revokeSession } = await import('./session.js')

const answer = (status, body) => ({ status, ok: status < 400, json: async () => body })
const newTokens = answer(200, { success: 200, data: { access_token: 'new', refresh_token: 'new-refresh', expires_at: 1 } })

// The server: accepts only the listed access tokens.
let accepted
let sent
beforeEach(() => {
	Object.keys(stored).forEach(key => delete stored[key])
	Object.assign(stored, { access_token: 'old', refresh_token: 'old-refresh' })
	accepted = ['new']
	sent = []
	replace.mockClear()
	instance.defaults.adapter = (config) => {
		const token = config.headers.Authorization
		sent.push({ url: config.url, token, data: config.data })
		const response = { status: accepted.includes(token) ? 200 : 401, data: {}, headers: {}, config }
		return response.status === 200
			? Promise.resolve(response)
			: Promise.reject(Object.assign(new Error('401'), { config, response }))
	}
})

describe('session refresh (#46)', () => {
	it('refreshes once for requests that fail together, and repeats them', async () => {
		const fetch = vi.fn(async () => newTokens)
		vi.stubGlobal('fetch', fetch)
		const responses = await Promise.all([api.get('/sys/a'), api.post('/sys/b', { x: 1 })])
		expect(responses.map(res => res.status)).toEqual([200, 200])
		expect(fetch).toHaveBeenCalledTimes(1)
		expect(stored.refresh_token).toBe('new-refresh')
		expect(sent.at(-1)).toEqual({ url: '/v1/sys/b', token: 'new', data: '{"x":1}' })
		expect(replace).not.toHaveBeenCalled()
	})

	it('a failed refresh rejects every waiting request and goes to login', async () => {
		vi.stubGlobal('fetch', vi.fn(async () => answer(401, {})))
		const results = await Promise.allSettled([api.get('/sys/a'), api.get('/sys/b')])
		expect(results.map(r => r.reason?.response.status)).toEqual([401, 401])
		expect(replace).toHaveBeenCalledTimes(1)
		expect(replace).toHaveBeenCalledWith({ path: '/logout' })
	})

	it('works again after a failed refresh', async () => {
		vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('Failed to fetch') }))
		await expect(api.get('/sys/a')).rejects.toThrow('401')
		vi.stubGlobal('fetch', vi.fn(async () => newTokens))
		expect((await api.get('/sys/a')).status).toBe(200)
	})

	it('does not loop when the new token is refused too', async () => {
		accepted = []
		const fetch = vi.fn(async () => newTokens)
		vi.stubGlobal('fetch', fetch)
		await expect(api.get('/sys/a')).rejects.toThrow('401')
		expect(fetch).toHaveBeenCalledTimes(1)
		expect(sent).toHaveLength(2)
	})

	it('a refused login is not an expired session', async () => {
		const fetch = vi.fn()
		vi.stubGlobal('fetch', fetch)
		await expect(api.post('/users/login', {})).rejects.toThrow('401')
		expect(fetch).not.toHaveBeenCalled()
	})
})

describe('sign out (#46)', () => {
	const calls = fetch => fetch.mock.calls.map(([url, init]) => [url, init.headers.Authorization])

	it('revokes the session on the server', async () => {
		const fetch = vi.fn(async () => answer(200, {}))
		vi.stubGlobal('fetch', fetch)
		await revokeSession('new', 'refresh')
		expect(calls(fetch)).toEqual([['/v1/users/logout', 'new']])
	})

	it('also when the access token has expired', async () => {
		const fetch = vi.fn()
			.mockResolvedValueOnce(answer(401, {}))
			.mockResolvedValueOnce(newTokens)
			.mockResolvedValueOnce(answer(200, {}))
		vi.stubGlobal('fetch', fetch)
		await revokeSession('old', 'refresh')
		expect(calls(fetch)).toEqual([
			['/v1/users/logout', 'old'],
			['/v1/users/refresh', undefined],
			['/v1/users/logout', 'new'],
		])
	})

	it('clears what the browser kept of the session', () => {
		Object.assign(stored, { expires_at: '1', user: '{}', wallpaper: 'x', lang: 'de_de' })
		clearSession()
		expect(stored).toEqual({ lang: 'de_de' })
	})
})
