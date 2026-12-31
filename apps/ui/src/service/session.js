// The signed-in session as this browser keeps it. No imports from the router
// or the axios instance here: both of them use this file.

const SESSION_KEYS = ['access_token', 'refresh_token', 'expires_at', 'user', 'wallpaper']

export function clearSession() {
	SESSION_KEYS.forEach(key => localStorage.removeItem(key))
}

// Plain fetch, so that the axios 401 handling can't start for these calls.
// keepalive lets them finish while the page is being left.
function post(path, { token, body } = {}) {
	return fetch(`/v1/users/${path}`, {
		method: 'POST',
		headers: {
			'Content-Type': 'application/json',
			...(token ? { Authorization: token } : {}),
		},
		body: JSON.stringify(body || {}),
		keepalive: true,
	})
}

/**
 * Get new tokens for a refresh token.
 * @return {Promise<{access_token: string, refresh_token: string, expires_at: number}>}
 */
export async function requestTokens(refreshToken) {
	if (!refreshToken)
		throw new Error('Not signed in')
	const res = await post('refresh', { body: { refresh_token: refreshToken } })
	const data = await res.json().catch(() => null)
	if (!res.ok || data?.success !== 200 || !data.data?.access_token)
		throw new Error(`Session refresh failed (${res.status})`)
	return data.data
}

/**
 * Revoke the session on the server: its access and refresh tokens and its
 * cookie stop working. Revoking needs a valid access token, so when that one
 * has expired, get a last one; otherwise the refresh token would stay valid.
 */
export async function revokeSession(accessToken, refreshToken) {
	if (!accessToken)
		return
	try {
		const res = await post('logout', { token: accessToken })
		if (res.status === 401 && refreshToken) {
			const tokens = await requestTokens(refreshToken)
			await post('logout', { token: tokens.access_token })
		}
	}
	catch (error) {
		// Signing out of this browser must work without the server too.
		console.error(error)
	}
}
