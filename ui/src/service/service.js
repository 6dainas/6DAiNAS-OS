/**
 * Axios instance + auth interceptors for 6DAiNAS-OS (Sprint.17)
 *
 * Architecture:
 *   • `instance`     — main axios client used by all API helpers.
 *                      Has a response interceptor that handles 401 with token
 *                      refresh and queues concurrent requests.
 *   • `authInstance` — a SEPARATE axios client used ONLY for
 *                      POST /v1/users/refresh.  It has NO response interceptor
 *                      so a failed refresh cannot recursively trigger another
 *                      refresh → preventing the infinite-loop bug.
 *
 * Auth state machine lives in AuthManager (utils/authManager.js).
 * Router operations (redirect to /login) happen inside this file using the
 * router singleton — avoiding the need for the router to import service.js.
 */
import axios  from 'axios'
import router from '@/router'
import store  from '@/store'
import AuthManager from '@/utils/authManager'
import { normalizeApiResponse, trackApiCall } from '@/utils/runtime'

// ── Main axios instance ───────────────────────────────────────────────────────
const instance = axios.create({
    baseURL: '',
    timeout: 12000,  // 12s hard cap — prevents 60s spinner on hung backends
    headers: { 'Content-Type': 'application/json' },
    // Send httpOnly session cookies on every request (same-origin + CORS).
    withCredentials: true,
})

// ── Separate instance for token refresh — NO response interceptor ─────────────
// This prevents the recursive interception loop:
//   refresh fails with 401 → interceptor fires → tries refresh again → loop
const authInstance = axios.create({
    baseURL: '',
    timeout: 15000,
    headers: { 'Content-Type': 'application/json' },
    withCredentials: true,
})

// ── Language helper ────────────────────────────────────────────────────────────
const getLangFromBrowser = () => {
    let lang = navigator.language || navigator.userLanguage
    lang = lang.toLowerCase().replace('-', '_')
    return lang
}
const getInitLang = () => localStorage.getItem('lang') || getLangFromBrowser()

// ── CSRF: read the JS-readable csrf cookie set by the server ──────────────────
const getCsrfToken = () => {
    const match = document.cookie.match(/(?:^|; )6dainas_csrf=([^;]*)/)
    return match ? decodeURIComponent(match[1]) : ''
}

// ── Shared request interceptor factory ────────────────────────────────────────
function applyRequestInterceptor(axiosInstance) {
    axiosInstance.interceptors.request.use(
        (config) => {
            config.headers.common['Language'] = getInitLang()
            // CSRF double-submit for mutating methods
            const method = (config.method || 'get').toLowerCase()
            if (['post', 'put', 'delete', 'patch'].includes(method)) {
                const csrf = getCsrfToken()
                if (csrf) config.headers['X-CSRF-Token'] = csrf
            }
            return config
        },
        (error) => Promise.reject(error)
    )
}
applyRequestInterceptor(instance)
applyRequestInterceptor(authInstance)

// ── Session-expired redirect ───────────────────────────────────────────────────
// Called when the refresh token is also expired or missing.
// Uses AuthManager._isLoggingOut to prevent multiple simultaneous redirects.
function handleSessionExpired() {
    if (!AuthManager.onExpired('handleSessionExpired')) {
        console.log('[Auth] Session expired: redirect already in progress — skipping')
        return
    }
    console.warn('[Auth] Session fully expired — clearing state and redirecting to /login')
    store.commit('SET_AUTHENTICATED', false)
    store.commit('SET_AUTH_CHECKED', true)
    router.replace('/login').catch(() => {})
}

// ── Request interceptor: stamp start time for latency tracking ────────────────
instance.interceptors.request.use(
    (config) => {
        config._6dainas_t0 = Date.now()
        return config
    },
    (error) => Promise.reject(error)
)

// ── Response interceptor: normalize envelope + latency tracking + 401 → refresh ──
instance.interceptors.response.use(
    (response) => {
        const url = response.config?.url || 'unknown'
        const durationMs = response.config?._6dainas_t0 ? Date.now() - response.config._6dainas_t0 : 0
        trackApiCall(url, durationMs, false)
        // Skip normalization for non-JSON responses (e.g. application/yaml).
        // normalizeApiResponse treats strings as errors and returns {success:false, data:null},
        // which destroys YAML content fetched by quickInstall and causes blank install pages.
        const contentType = response.headers?.['content-type'] || ''
        if (!contentType.includes('application/yaml')) {
            response.data = normalizeApiResponse(response)
        }
        return response
    },
    async (error) => {
        const config = error?.config
        const status = error?.response?.status

        // Track failed requests for observability
        const url = config?.url || ''
        const durationMs = config?._6dainas_t0 ? Date.now() - config._6dainas_t0 : 0
        if (status !== 401) trackApiCall(url, durationMs, true)

        // Only intercept HTTP 401s.
        if (status !== 401) return Promise.reject(error)

        // Skip refresh for endpoints that MUST NOT trigger another refresh attempt.
        // logout — already clearing session; register/init/status — pre-auth endpoints.
        const skipRefresh = [
            '/users/logout',
            '/users/register',
            '/users/init',
            '/users/status',
        ].some(suffix => url.endsWith(suffix))

        if (skipRefresh) {
            console.log(`[Auth] 401 on ${url} — refresh skipped (pre-auth or logout endpoint)`)
            return Promise.reject(error)
        }

        // If a refresh is already in-flight, queue this request.
        // It will be retried (resolve) or failed (reject) when refresh settles.
        if (AuthManager._isRefreshing) {
            console.log(`[Auth] Queuing request: ${url} (refresh in-flight)`)
            return new Promise((resolve, reject) => {
                AuthManager.enqueue(resolve, reject)
            }).then(() => instance(config))
        }

        // ── Initiate refresh ─────────────────────────────────────────────────
        AuthManager.startRefresh()
        console.log(`[Auth] 401 on ${url} — starting token refresh`)

        try {
            // Use authInstance (no response interceptor) to POST the refresh.
            // The browser automatically sends the httpOnly 6dainas_refresh_token
            // cookie; no body payload is required.
            await authInstance.post('/v1/users/refresh', {})
            console.log('[Auth] Token refresh succeeded — retrying queued requests')
            AuthManager.onRefreshSuccess() // → authenticated + drainQueue(null)
            // Retry the original failed request — cookies are now refreshed.
            return instance(config)
        } catch (refreshErr) {
            const refreshStatus = refreshErr?.response?.status
            console.warn(`[Auth] Token refresh failed (HTTP ${refreshStatus || 'network'}) — session expired`)
            AuthManager.onRefreshFailed(refreshErr) // → expired + drainQueue(err)
            handleSessionExpired()
            return Promise.reject(refreshErr)
        }
    }
)

// ── Version prefix helper ──────────────────────────────────────────────────────
const testVisionNum = (prefix) => {
    if (/^http/.test(prefix) || /^\/v[2-9]/.test(prefix)) return prefix
    return `/v1${prefix}`
}

const CancelToken = axios.CancelToken

const api = {
    get(url, data, _this) {
        url = testVisionNum(url)
        if (_this) {
            return instance.get(url, {
                params: data,
                cancelToken: new CancelToken(function executor(c) {
                    _this.cancelRequest = c
                })
            })
        }
        return instance.get(url, { params: data })
    },

    post(url, data, config) {
        url = testVisionNum(url)
        return instance.post(url, data, config)
    },

    put(url, data) {
        url = testVisionNum(url)
        return instance.put(url, data)
    },

    delete(url, data) {
        url = testVisionNum(url)
        return instance.delete(url, { data: data })
    },

    patch(url, data) {
        url = testVisionNum(url)
        return instance.patch(url, data)
    },
}

export { api, instance, authInstance }
