// Builds the address used to open an installed app's web UI.
//
// The scheme, host, port and path come from app-store metadata, which third
// parties write, so every part is checked: only http/https URLs are produced,
// the host must be a plain hostname or IP address, the port must be numeric,
// and the path can't change which host the browser goes to.

const HOSTNAME = /^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$/
const IPV6 = /^\[[0-9A-Fa-f:.]+\]$/

/**
 * @param {{scheme?: string, hostname?: string, port?: string|number, index?: string}} appInfo
 * @param {string} defaultHost host to use when the app doesn't name one
 * @returns {string|null} a safe absolute URL, or null if the metadata is unusable
 */
export function buildAppUrl(appInfo, defaultHost) {
	if (!appInfo) return null

	const scheme = String(appInfo.scheme || 'http').toLowerCase()
	if (scheme !== 'http' && scheme !== 'https') return null

	const host = String(appInfo.hostname || defaultHost || '')
	if (!HOSTNAME.test(host) && !IPV6.test(host)) return null

	let port = ''
	if (appInfo.port !== undefined && appInfo.port !== null && String(appInfo.port) !== '') {
		const p = String(appInfo.port)
		if (!/^\d{1,5}$/.test(p) || Number(p) < 1 || Number(p) > 65535) return null
		port = `:${p}`
	}

	let index = String(appInfo.index || '')
	// eslint-disable-next-line no-control-regex -- deliberately rejects control characters
	if (/[\u0000-\u001f\u007f\\]/.test(index)) return null
	// A path must start with "/", "?" or "#"; anything else (for example
	// "@evil.example") would be read as part of the host.
	if (index && !/^[/?#]/.test(index)) index = '/' + index
	// "//evil.example" after the port would still be a path, but reject it to
	// avoid protocol-relative surprises if the format changes.
	if (index.startsWith('//')) return null

	let url
	try {
		url = new URL(`${scheme}://${host}${port}${index}`)
	} catch (e) {
		return null
	}
	if (url.protocol !== `${scheme}:` || url.username || url.password) return null
	// The browser must end up on the host we checked above.
	const bare = (h) => h.toLowerCase().replace(/^\[|\]$/g, '')
	if (bare(url.hostname) !== bare(host)) return null

	return url.href
}

/**
 * Checks a full URL entered for a "link app" before opening it.
 * @param {string} raw
 * @returns {string|null} the URL if it is http(s), otherwise null
 */
export function safeExternalUrl(raw) {
	try {
		const url = new URL(String(raw))
		return url.protocol === 'http:' || url.protocol === 'https:' ? url.href : null
	} catch (e) {
		return null
	}
}
