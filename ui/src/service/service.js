import axios from 'axios'
import router from '@/router'
import store from '@/store'

const axiosBaseURL = ``

const instance = axios.create({
    baseURL: axiosBaseURL,
    timeout: 60000,
    headers: {
        "Content-Type": "application/json",
    },
    // Phase 9: send httpOnly session cookies on every request.
    // Same-origin requests (through Caddy) always include cookies; this flag
    // ensures they are sent for cross-origin fetch calls too.
    withCredentials: true,
})

// ── Language helper ───────────────────────────────────────────────────────────
const getLangFromBrowser = () => {
    let lang = navigator.language || navigator.userLanguage
    lang = lang.toLowerCase().replace("-", "_")
    return lang
}
const getInitLang = () => localStorage.getItem('lang') || getLangFromBrowser()

// ── CSRF: read the JS-readable csrf cookie (set by server) ───────────────────
// Used in the double-submit cookie pattern (Phase 2 / Task 3).
const getCsrfToken = () => {
    const match = document.cookie.match(/(?:^|; )6dainas_csrf=([^;]*)/)
    return match ? decodeURIComponent(match[1]) : ''
}

// ── Request interceptor ───────────────────────────────────────────────────────
// Tokens are now httpOnly cookies — browser sends them automatically.
// We only need to: (a) set the Language header and (b) inject the CSRF token
// for state-changing methods.
instance.interceptors.request.use(
    (config) => {
        config.headers.common["Language"] = getInitLang()

        // CSRF double-submit: add X-CSRF-Token for all mutating methods.
        // Exempt paths (login, register, refresh, logout) tolerate a missing
        // CSRF cookie because the server's csrfMiddleware skips them.
        const method = (config.method || 'get').toLowerCase()
        if (['post', 'put', 'delete', 'patch'].includes(method)) {
            const csrf = getCsrfToken()
            if (csrf) config.headers['X-CSRF-Token'] = csrf
        }

        return config
    },
    (error) => Promise.reject(error)
)

// ── Response interceptor: handles 401 with cookie-based token refresh ─────────
let isRefreshing = false
let pendingRequests = []

function logout() {
    store.commit("SET_AUTHENTICATED", false)
    store.commit("SET_ACCESS_TOKEN", "")
    store.commit("SET_REFRESH_TOKEN", "")
    // Fire-and-forget server logout to expire the httpOnly cookies.
    // We don't await this — the redirect happens immediately so the user
    // cannot make further authenticated requests regardless.
    instance.post("/v1/users/logout").catch(() => {})
    router.replace({ path: '/logout' })
}

instance.interceptors.response.use(
    (response) => response,
    async (error) => {
        const originalConfig = error?.config

        // Only intercept 401s from protected endpoints.
        if (originalConfig?.url !== "/users/register"
            && error?.response?.status === 401) {

            // The refresh endpoint itself returned 401 — cookies are fully expired.
            if (originalConfig?.url === "/v1/users/refresh") {
                isRefreshing = false
                pendingRequests = []
                logout()
                return Promise.reject(error)
            }

            if (!isRefreshing) {
                isRefreshing = true

                // No body needed: the server reads the httpOnly refresh cookie.
                instance.post("/v1/users/refresh", {}).then(tokenRes => {
                    if (tokenRes.data.data) {
                        // Server has set new cookies via Set-Cookie headers.
                        // Update in-memory Vuex store for display purposes only.
                        const { access_token, refresh_token } = tokenRes.data.data
                        store.commit("SET_ACCESS_TOKEN", access_token)
                        store.commit("SET_REFRESH_TOKEN", refresh_token)

                        isRefreshing = false
                        // Drain queued requests — cookies are now refreshed.
                        pendingRequests.forEach(resolve => resolve())
                        pendingRequests = []
                    } else {
                        isRefreshing = false
                        pendingRequests = []
                        logout()
                    }
                }).catch(() => {
                    isRefreshing = false
                    pendingRequests = []
                    logout()
                })
            }

            // Queue the failed request to retry after refresh completes.
            return new Promise(resolve => {
                pendingRequests.push(() => resolve(instance(originalConfig)))
            })
        }

        return Promise.reject(error)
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

export { api, instance }
