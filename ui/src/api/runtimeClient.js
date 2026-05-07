/**
 * Module G: Frontend Runtime Abstraction Layer (v1.4.0 Sprint.24)
 *
 * A resilient HTTP client that wraps axios with:
 *   - Circuit Breaker  — opens after 3 consecutive failures, resets after 30 s
 *   - Retry            — 3 attempts with exponential backoff (200 ms base)
 *   - In-flight dedup  — GET requests share one in-flight promise
 *   - TTL Cache        — volatile (5 s) and stable (60 s) tiers
 *   - Offline queue    — POST/PUT/DELETE queued while offline, drained on reconnect
 *   - installRuntimeClient(Vue, axios) — mounts as Vue.prototype.$http
 */

const RETRY_COUNT = 3
const RETRY_BASE_MS = 200
const CIRCUIT_OPEN_THRESHOLD = 3
const CIRCUIT_RESET_MS = 30_000
const CACHE_TTL_VOLATILE_MS = 5_000
const CACHE_TTL_STABLE_MS = 60_000

// ─── Circuit Breaker ──────────────────────────────────────────────────────────

class CircuitBreaker {
  constructor (name) {
    this.name = name
    this._failures = 0
    this._state = 'closed' // closed | open | half-open
    this._openedAt = null
  }

  /** Returns true when the circuit is tripped and requests should be blocked. */
  isOpen () {
    if (this._state === 'open') {
      if (Date.now() - this._openedAt > CIRCUIT_RESET_MS) {
        this._state = 'half-open'
        return false
      }
      return true
    }
    return false
  }

  onSuccess () {
    this._failures = 0
    this._state = 'closed'
  }

  onFailure () {
    this._failures++
    if (this._failures >= CIRCUIT_OPEN_THRESHOLD) {
      this._state = 'open'
      this._openedAt = Date.now()
      console.warn(`[runtimeClient] Circuit OPEN — ${this.name} (${this._failures} failures)`)
    }
  }

  get state () { return this._state }
  get failures () { return this._failures }
}

// ─── TTL Cache ────────────────────────────────────────────────────────────────

class TTLCache {
  constructor () { this._store = new Map() }

  get (key) {
    const entry = this._store.get(key)
    if (!entry) return undefined
    if (Date.now() > entry.expiresAt) {
      this._store.delete(key)
      return undefined
    }
    return entry.value
  }

  set (key, value, ttlMs) {
    this._store.set(key, { value, expiresAt: Date.now() + ttlMs })
  }

  /** Remove all cache entries whose key starts with prefix. */
  invalidate (prefix) {
    for (const key of this._store.keys()) {
      if (key.startsWith(prefix)) this._store.delete(key)
    }
  }

  clear () { this._store.clear() }
  get size () { return this._store.size }
}

// ─── Module-level singletons ──────────────────────────────────────────────────

const _cache = new TTLCache()
const _breaker = new CircuitBreaker('api')
const _inflight = new Map() // url → Promise (GET dedup)
const _offlineQueue = []    // {fn, resolve, reject} queued while offline

let _isOnline = typeof navigator !== 'undefined' ? navigator.onLine : true

if (typeof window !== 'undefined') {
  window.addEventListener('online', () => {
    _isOnline = true
    _drainOfflineQueue()
  })
  window.addEventListener('offline', () => {
    _isOnline = false
  })
}

function _drainOfflineQueue () {
  while (_offlineQueue.length > 0) {
    const { fn, resolve, reject } = _offlineQueue.shift()
    fn().then(resolve).catch(reject)
  }
}

// ─── Core request engine ──────────────────────────────────────────────────────

/**
 * @param {object} axios  - the axios instance from service.js
 * @param {string} method - 'get' | 'post' | 'put' | 'delete'
 * @param {string} url
 * @param {*}      data   - request body (ignored for GET)
 * @param {object} opts   - { cacheTtl, offline, retries }
 */
async function _request (axios, method, url, data, opts = {}) {
  const {
    cacheTtl = 0,
    offline = false,
    retries = RETRY_COUNT
  } = opts

  // ── Cache read (GET only) ───────────────────────────────────────────────────
  if (method === 'get' && cacheTtl > 0) {
    const cached = _cache.get(url)
    if (cached !== undefined) return cached
  }

  // ── Circuit breaker ─────────────────────────────────────────────────────────
  if (_breaker.isOpen()) {
    const err = new Error(`[runtimeClient] Circuit open — request to ${url} blocked`)
    err.circuit = 'open'
    throw err
  }

  // ── Offline queue ───────────────────────────────────────────────────────────
  if (!_isOnline && offline) {
    return new Promise((resolve, reject) => {
      _offlineQueue.push({ fn: () => _request(axios, method, url, data, opts), resolve, reject })
    })
  }

  // ── In-flight dedup (GET only) ──────────────────────────────────────────────
  if (method === 'get' && _inflight.has(url)) {
    return _inflight.get(url)
  }

  const promise = _executeWithRetry(axios, method, url, data, retries)

  if (method === 'get') {
    _inflight.set(url, promise)
    promise.finally(() => _inflight.delete(url))
  }

  const result = await promise

  // ── Cache write ─────────────────────────────────────────────────────────────
  if (method === 'get' && cacheTtl > 0) {
    _cache.set(url, result, cacheTtl)
  }

  return result
}

async function _executeWithRetry (axios, method, url, data, retriesLeft) {
  try {
    let res
    if (method === 'get' || method === 'delete') {
      res = await axios[method](url)
    } else {
      res = await axios[method](url, data)
    }
    _breaker.onSuccess()
    return res
  } catch (err) {
    _breaker.onFailure()
    if (retriesLeft > 0 && _isRetryable(err)) {
      const attempt = RETRY_COUNT - retriesLeft + 1
      const delay = RETRY_BASE_MS * attempt + Math.random() * 100
      await new Promise(r => setTimeout(r, delay))
      return _executeWithRetry(axios, method, url, data, retriesLeft - 1)
    }
    throw err
  }
}

function _isRetryable (err) {
  const status = err?.response?.status
  if (status == null) return true // network error — always retry
  return status === 429 || status === 502 || status === 503 || status === 504
}

// ─── Public API factory ───────────────────────────────────────────────────────

/**
 * Creates a runtime client wrapping the given axios instance.
 *
 * @param {object} axiosInstance - configured axios instance (from service.js)
 * @returns {object} client
 */
export function createRuntimeClient (axiosInstance) {
  return {
    /** Raw GET with optional caching and retry. */
    get: (url, opts) => _request(axiosInstance, 'get', url, null, opts),

    /** Raw POST with retry and optional offline queuing. */
    post: (url, data, opts) => _request(axiosInstance, 'post', url, data, opts),

    /** Raw PUT with retry. */
    put: (url, data, opts) => _request(axiosInstance, 'put', url, data, opts),

    /** Raw DELETE. */
    delete: (url, opts) => _request(axiosInstance, 'delete', url, null, opts),

    /**
     * GET with 60 s TTL cache — for stable data (version info, config, node identity).
     * Good for: /v1/sys/version/current, /v1/system/node
     */
    stable: (url) => _request(axiosInstance, 'get', url, null, { cacheTtl: CACHE_TTL_STABLE_MS }),

    /**
     * GET with 5 s TTL cache — for volatile data (utilization, status).
     * Good for: /v1/sys/utilization, /v1/system/health
     */
    volatile: (url) => _request(axiosInstance, 'get', url, null, { cacheTtl: CACHE_TTL_VOLATILE_MS }),

    /**
     * POST/PUT/DELETE that is queued offline and retried on reconnect.
     * Good for: file operations, settings saves that must not be lost.
     */
    durable: (method, url, data) =>
      _request(axiosInstance, method, url, data, { offline: true }),

    /** Invalidate cache entries whose URL starts with prefix. */
    invalidateCache: (prefix) => _cache.invalidate(prefix),

    /** Clear the entire TTL cache. */
    clearCache: () => _cache.clear(),

    /** Diagnostics. */
    diagnostics: () => ({
      circuit: _breaker.state,
      circuitFailures: _breaker.failures,
      cacheSize: _cache.size,
      inflightCount: _inflight.size,
      offlineQueueDepth: _offlineQueue.length,
      isOnline: _isOnline
    })
  }
}

/**
 * installRuntimeClient — Vue plugin installer.
 *
 * Usage in main.js:
 *   import { installRuntimeClient } from '@/api/runtimeClient'
 *   import { instance } from '@/service/service'
 *   installRuntimeClient(Vue, instance)
 *
 * In any component:
 *   this.$http.stable('/v1/sys/version/current').then(...)
 *   this.$http.volatile('/v1/sys/utilization').then(...)
 */
export function installRuntimeClient (Vue, axiosInstance) {
  const client = createRuntimeClient(axiosInstance)
  Vue.prototype.$http = client
  return client
}
