/**
 * apiClient — hardened API wrapper for 6DAiNAS-OS (Sprint.33)
 *
 * Wraps the existing axios `instance` from service.js with:
 *   - Per-category request timeouts (standard 8s / filesystem 15s / appstore 10s)
 *   - Structured error normalization
 *   - window.__6dainas_debug diagnostics hook
 *   - In-flight request deduplication for GET requests
 *
 * Usage:
 *   import apiClient from '@/runtime/apiClient'
 *   const data = await apiClient.get('/v1/folder/list', { params: { path } }, 'filesystem')
 *   const apps  = await apiClient.get('/v2/app_management/store', {}, 'appstore')
 *
 * Category timeouts:
 *   'standard'   →  8 000 ms  (default — system info, auth, config)
 *   'filesystem' → 15 000 ms  (file listings, uploads — I/O bound)
 *   'appstore'   → 10 000 ms  (app registry fetches — network bound)
 *
 * Error shape returned on catch:
 *   { message, status, timedOut, url, durationMs }
 */
import { instance } from '@/service/service'

// ── Per-category timeout map ──────────────────────────────────────────────────
const TIMEOUT = {
  standard:   8_000,
  filesystem: 15_000,
  appstore:   10_000,
}

// ── In-flight dedup: key → Promise ───────────────────────────────────────────
const _inflight = new Map()

// ── Debug store exposed at window.__6dainas_debug ─────────────────────────────
function debugStore() {
  if (typeof window === 'undefined') return {}
  window.__6dainas_debug = window.__6dainas_debug || { requests: [], lastError: null }
  return window.__6dainas_debug
}

function recordRequest(entry) {
  const dbg = debugStore()
  if (!dbg.requests) dbg.requests = []
  dbg.requests.unshift(entry)
  if (dbg.requests.length > 50) dbg.requests.length = 50  // circular ring
}

// ── Core request ─────────────────────────────────────────────────────────────
async function request(method, url, config = {}, category = 'standard') {
  const timeout = TIMEOUT[category] ?? TIMEOUT.standard
  const dedupKey = method === 'get' ? `${method}:${url}:${JSON.stringify(config.params || {})}` : null

  // Dedup: return existing in-flight GET promise
  if (dedupKey && _inflight.has(dedupKey)) {
    return _inflight.get(dedupKey)
  }

  const t0 = Date.now()
  const promise = instance({ method, url, timeout, ...config })
    .then((res) => {
      const durationMs = Date.now() - t0
      recordRequest({ method: method.toUpperCase(), url, status: res.status, durationMs, ok: true, category, ts: t0 })
      return res
    })
    .catch((err) => {
      const durationMs = Date.now() - t0
      const status     = err?.response?.status ?? 0
      const timedOut   = err?.code === 'ECONNABORTED' || err?.code === 'ERR_CANCELED'
      const message    = err?.response?.data?.message
        || (timedOut ? `Request timed out after ${timeout}ms` : err?.message)
        || 'Network error'

      recordRequest({ method: method.toUpperCase(), url, status, durationMs, ok: false, timedOut, category, ts: t0 })

      const dbg = debugStore()
      dbg.lastError = { url, message, status, timedOut, durationMs, ts: t0 }

      // Re-throw a normalized error so callers can inspect .timedOut / .status
      const normalized = new Error(message)
      normalized.status   = status
      normalized.timedOut = timedOut
      normalized.url      = url
      normalized.durationMs = durationMs
      throw normalized
    })
    .finally(() => {
      if (dedupKey) _inflight.delete(dedupKey)
    })

  if (dedupKey) _inflight.set(dedupKey, promise)
  return promise
}

// ── Public API ────────────────────────────────────────────────────────────────
const apiClient = {
  get:    (url, config, category)       => request('get',    url, config, category),
  post:   (url, data, config, category) => request('post',   url, { data, ...config }, category),
  put:    (url, data, config, category) => request('put',    url, { data, ...config }, category),
  delete: (url, config, category)       => request('delete', url, config, category),
  patch:  (url, data, config, category) => request('patch',  url, { data, ...config }, category),

  /** Expose the current in-flight request count — useful for spinners */
  inflightCount: () => _inflight.size,

  /** Read the debug ring buffer */
  debugLog: () => debugStore().requests || [],
}

export default apiClient

/**
 * Vue plugin — installs $apiClient on Vue.prototype
 *
 * Usage in main.js:
 *   import { ApiClientPlugin } from '@/runtime/apiClient'
 *   Vue.use(ApiClientPlugin)
 *
 * Then in components:
 *   const res = await this.$apiClient.get('/v1/folder/list', { params: { path } }, 'filesystem')
 */
export const ApiClientPlugin = {
  install(VueInstance) {
    VueInstance.prototype.$apiClient = apiClient
  },
}
