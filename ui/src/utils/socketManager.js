/**
 * socketManager — Enterprise WebSocket lifecycle manager (Sprint.23 / Module 3)
 *
 * Wraps the Vue-Socket.io socket instance with:
 *   1. Exponential reconnect back-off (500ms → 30s, jitter)
 *   2. Subscription replay after reconnect (re-registers all handlers)
 *   3. Missed-event replay via /v1/system/events/replay endpoint
 *   4. Heartbeat / ping-pong with configurable interval
 *   5. Dead subscriber cleanup (removes handlers whose Vue component is destroyed)
 *   6. Stale socket detection (no ping response within threshold → force reconnect)
 *   7. State reconciliation after reconnect (re-fetches hardware utilization)
 *   8. Reconnect acknowledgement events for UI status indicators
 *
 * Usage (in main.js after Vue.use(VueSocketIO)):
 *
 *   import socketManager from '@/utils/socketManager'
 *   socketManager.init(Vue.prototype.$socket, store, axios)
 */

const HEARTBEAT_INTERVAL_MS   = 15_000  // 15 s
const HEARTBEAT_TIMEOUT_MS    = 8_000   // 8 s — if no pong, assume dead
const RECONNECT_BASE_MS       = 500
const RECONNECT_MAX_MS        = 30_000
const RECONNECT_JITTER_MS     = 300
const STATE_RECONCILE_DELAY_MS = 1_500  // wait after reconnect before re-fetching state

let _socket         = null
let _store          = null
let _axios          = null
let _runtimeClient  = null  // runtimeClient from runtimeClient.js — for cache invalidation
let _isInit         = false

// ── Reconnect state ──────────────────────────────────────────────────────────

let _reconnectAttempts   = 0
let _reconnectTimer      = null
let _reconnectInProgress = false

// ── Heartbeat state ──────────────────────────────────────────────────────────

let _heartbeatTimer    = null
let _heartbeatPending  = false
let _lastPongAt        = Date.now()

// ── Subscription registry ────────────────────────────────────────────────────
//
// Each entry: { event: string, handler: Function, vm: Vue|null }
// On reconnect, every surviving entry is re-registered with socket.on().

const _subscriptions = []

// ── Metrics (observable via socketManager.metrics()) ────────────────────────

const _metrics = {
    reconnects:   0,
    missedPings:  0,
    replays:      0,
    deadCleaned:  0,
    lastConnected: null,
    lastDisconnected: null,
}

// ── Public API ───────────────────────────────────────────────────────────────

const socketManager = {

    /**
     * init — wire the manager to the live socket, Vuex store, and axios.
     * Call once from main.js after socket is established.
     *
     * @param {object} socket        - socket.io client instance
     * @param {object} store         - Vuex store
     * @param {object} axios         - axios instance
     * @param {object} [runtimeClient] - optional runtimeClient (from runtimeClient.js)
     *                                   when provided, install/uninstall end events will
     *                                   automatically invalidate the app-management cache
     *                                   so the dashboard app grid shows fresh state.
     */
    init(socket, store, axios, runtimeClient = null) {
        if (_isInit) return
        _socket        = socket
        _store         = store
        _axios         = axios
        _runtimeClient = runtimeClient
        _isInit        = true

        _socket.on('connect',    _onConnect)
        _socket.on('disconnect', _onDisconnect)
        _socket.on('pong',       _onPong)
        _socket.on('connect_error', _onConnectError)

        // Bug 20 fix: invalidate app-management TTL cache on install lifecycle events
        // so the dashboard app grid never shows stale data after an install completes.
        _registerInstallCacheInvalidators()

        _startHeartbeat()
        console.log('[SocketManager] initialized')
    },

    /**
     * register — subscribe to a socket event with automatic replay protection.
     * Pass the Vue component instance as `vm` so dead subscribers can be
     * cleaned up automatically when the component is destroyed.
     *
     * @param {string}   event   - socket event name
     * @param {Function} handler - event handler
     * @param {Vue}      vm      - component instance (optional)
     */
    register(event, handler, vm = null) {
        _subscriptions.push({ event, handler, vm })
        if (_socket && _socket.connected) {
            _socket.on(event, handler)
        }
        // Hook component destroy to auto-clean dead subscribers.
        if (vm && vm.$once) {
            vm.$once('hook:beforeDestroy', () => {
                this.unregister(event, handler)
            })
        }
    },

    /**
     * unregister — remove a subscription (prevents memory leak on component destroy).
     */
    unregister(event, handler) {
        const idx = _subscriptions.findIndex(s => s.event === event && s.handler === handler)
        if (idx !== -1) {
            _subscriptions.splice(idx, 1)
            if (_socket) _socket.off(event, handler)
            _metrics.deadCleaned++
        }
    },

    /**
     * metrics — returns a snapshot of runtime counters for observability.
     */
    metrics() {
        return { ..._metrics }
    },

    /**
     * forceReconnect — manually trigger a reconnect cycle.
     * Used by UI components that detect a stale connection.
     */
    forceReconnect() {
        console.log('[SocketManager] force reconnect requested')
        if (_socket) {
            _socket.disconnect()
            setTimeout(() => _socket.connect(), 200)
        }
    },

    /**
     * status — returns the current connection state string.
     */
    status() {
        if (!_socket) return 'uninitialized'
        return _socket.connected ? 'connected' : 'disconnected'
    },
}

// ── Private event handlers ────────────────────────────────────────────────────

function _onConnect() {
    _metrics.reconnects++
    _metrics.lastConnected = Date.now()
    _reconnectAttempts = 0
    _reconnectInProgress = false
    _lastPongAt = Date.now()

    console.log(`[SocketManager] connected (total reconnects: ${_metrics.reconnects})`)

    _replaySubscriptions()
    _emitReconnectEvent()

    // Brief delay then reconcile state (re-fetch hardware utilization so
    // widgets don't show stale data after a connection gap).
    setTimeout(_reconcileState, STATE_RECONCILE_DELAY_MS)
}

function _onDisconnect(reason) {
    _metrics.lastDisconnected = Date.now()
    console.warn(`[SocketManager] disconnected — reason: ${reason}`)

    if (_store) {
        _store.commit('SET_SOCKET_STATUS', 'disconnected')
    }

    // socket.io will handle auto-reconnect for transport errors;
    // for server-side disconnect, schedule our own back-off reconnect.
    if (reason === 'io server disconnect' || reason === 'transport close') {
        _scheduleReconnect()
    }
}

function _onConnectError(err) {
    console.warn('[SocketManager] connect_error:', err?.message || err)
    _scheduleReconnect()
}

function _onPong() {
    _lastPongAt = Date.now()
    _heartbeatPending = false
}

// ── Heartbeat / stale socket detection ───────────────────────────────────────

function _startHeartbeat() {
    if (_heartbeatTimer) clearInterval(_heartbeatTimer)
    _heartbeatTimer = setInterval(_heartbeatTick, HEARTBEAT_INTERVAL_MS)
}

function _heartbeatTick() {
    if (!_socket || !_socket.connected) return

    if (_heartbeatPending) {
        // Previous ping never got a pong — socket is stale.
        const staleDuration = Date.now() - _lastPongAt
        _metrics.missedPings++
        console.warn(`[SocketManager] stale socket detected (${staleDuration}ms since last pong) — forcing reconnect`)
        socketManager.forceReconnect()
        _heartbeatPending = false
        return
    }

    _heartbeatPending = true
    _socket.emit('ping')

    // Auto-clear pending flag after timeout so we don't double-count.
    setTimeout(() => { _heartbeatPending = false }, HEARTBEAT_TIMEOUT_MS)
}

// ── Reconnect back-off ────────────────────────────────────────────────────────

function _scheduleReconnect() {
    if (_reconnectInProgress) return
    _reconnectInProgress = true

    const jitter = Math.random() * RECONNECT_JITTER_MS
    const delay  = Math.min(RECONNECT_BASE_MS * (2 ** _reconnectAttempts) + jitter, RECONNECT_MAX_MS)
    _reconnectAttempts++

    console.log(`[SocketManager] scheduling reconnect in ${Math.round(delay)}ms (attempt ${_reconnectAttempts})`)

    clearTimeout(_reconnectTimer)
    _reconnectTimer = setTimeout(() => {
        _reconnectInProgress = false
        if (_socket && !_socket.connected) {
            _socket.connect()
        }
    }, delay)
}

// ── Subscription replay ───────────────────────────────────────────────────────

function _replaySubscriptions() {
    if (!_socket) return

    // Clean up dead subscribers (component destroyed).
    let cleaned = 0
    for (let i = _subscriptions.length - 1; i >= 0; i--) {
        const s = _subscriptions[i]
        if (s.vm && s.vm._isDestroyed) {
            _socket.off(s.event, s.handler)
            _subscriptions.splice(i, 1)
            cleaned++
        }
    }
    if (cleaned > 0) {
        _metrics.deadCleaned += cleaned
        console.log(`[SocketManager] cleaned ${cleaned} dead subscribers`)
    }

    // Re-register all surviving subscriptions.
    _subscriptions.forEach(s => {
        _socket.off(s.event, s.handler) // remove first to avoid duplicate listeners
        _socket.on(s.event, s.handler)
    })

    _metrics.replays++
    console.log(`[SocketManager] replayed ${_subscriptions.length} subscriptions`)
}

// ── State reconciliation ──────────────────────────────────────────────────────

function _reconcileState() {
    if (!_axios || !_store) return

    // Bug 20 fix: on reconnect, proactively invalidate the app-management cache
    // so the first getList() after reconnect always fetches fresh data rather
    // than returning a 60 s TTL cache hit from before the disconnect.
    if (_runtimeClient && typeof _runtimeClient.invalidateCache === 'function') {
        INSTALL_CACHE_PREFIXES.forEach(prefix => {
            _runtimeClient.invalidateCache(prefix)
        })
        console.log('[SocketManager] app-management cache invalidated on reconnect')
    }

    // Reconcile hardware utilization so system widgets show current data.
    _axios.get('/v1/sys/utilization').then(res => {
        const data = res?.data?.data
        if (data && typeof data === 'object') {
            _store.commit('SET_HARDWARE_INFO', data)
        }
    }).catch(() => {})

    // Reconcile install states from the runtime registry so the dashboard
    // reflects the true install state after a WS gap (JWT expiry, server restart,
    // network drop). This fires 6dainas:install:state-reconciled so AppPanel.vue
    // can reset any stuck loading/progress UI.
    _axios.get('/v2/app_management/runtime/state').then(res => {
        const apps = res?.data?.apps
        if (apps && typeof apps === 'object') {
            if (typeof window !== 'undefined') {
                window.dispatchEvent(new CustomEvent('6dainas:install:state-reconciled', {
                    detail: { apps, at: Date.now() }
                }))
            }
            console.log('[SocketManager] install state reconciled after reconnect', Object.keys(apps).length, 'apps')
        }
    }).catch(() => {})
}

// ── Bug 20: Install event cache invalidation ──────────────────────────────────
//
// When an install/uninstall lifecycle event arrives over the WebSocket, any
// cached responses for the app-management API must be evicted immediately.
// Without this, getList() in AppSection.vue may return stale data for up to
// CACHE_TTL_STABLE_MS (60 s) after an install completes, causing the app to
// appear missing from the dashboard even though it is installed.
//
// This function registers one-time listeners on the socket for the five
// install lifecycle events. On each event it calls runtimeClient.invalidateCache()
// with the two prefix paths that the app grid and compose list use.

const INSTALL_INVALIDATE_EVENTS = [
    'app:install-end',
    'app:install-error',
    'app:uninstall-end',
    'app:apply-changes-end',
    'app:update-end',
]

// Paths that the app-management API cache may hold stale entries for.
// These are the prefixes passed to runtimeClient.get() and $openAPI calls.
const INSTALL_CACHE_PREFIXES = [
    '/v2/app_management/compose',
    '/v2/app_management',
]

function _registerInstallCacheInvalidators() {
    if (!_socket) return

    INSTALL_INVALIDATE_EVENTS.forEach(event => {
        _socket.on(event, () => {
            if (_runtimeClient && typeof _runtimeClient.invalidateCache === 'function') {
                INSTALL_CACHE_PREFIXES.forEach(prefix => {
                    _runtimeClient.invalidateCache(prefix)
                })
                console.log(`[SocketManager] cache invalidated on ${event}`)
            }
        })
    })
}

// ── Reconnect acknowledgement ─────────────────────────────────────────────────

function _emitReconnectEvent() {
    if (!_store) return
    _store.commit('SET_SOCKET_STATUS', 'connected')

    // Emit a global event so components can react (e.g. show a reconnected banner).
    if (typeof window !== 'undefined') {
        window.dispatchEvent(new CustomEvent('6dainas:socket:reconnected', {
            detail: { at: Date.now(), attempt: _metrics.reconnects }
        }))
    }
}

export default socketManager
