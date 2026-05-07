/**
 * AuthManager — centralized auth operation singleton (Sprint.17 / Phase 9).
 *
 * Single source of truth for all mutable auth-operation state shared between:
 *   • service.js   — axios response interceptor (refresh + session expiry)
 *   • router/index.js — navigation guard (/logout handler)
 *   • main.js      — boot orchestration
 *
 * Deliberately imports NOTHING from Vue, Vuex, or Vue Router so that any of
 * those modules can safely import AuthManager without circular dependency risk.
 * Any operation that requires router/store is performed by the caller; this
 * module only tracks flags and the pending-request queue.
 */

const AuthManager = {
    // ── State flags ────────────────────────────────────────────────────────────

    // true after main.js resolves the initial checkAuth and mounts Vue.
    // Before bootComplete(), the interceptor still attempts refresh — but the
    // flag is available as a lifecycle marker for logging.
    _bootComplete: false,

    // true while a POST /v1/users/refresh is in-flight.
    // Only one refresh is allowed at a time; subsequent 401s are queued.
    _isRefreshing: false,

    // true while a logout or session-expired redirect is in progress.
    // Guards against recursive logout calls (interceptor → router → interceptor).
    _isLoggingOut: false,

    // ── Pending request queue ──────────────────────────────────────────────────
    // Requests that 401'd while a refresh was in-flight.
    // Entry shape: { resolve: Function, reject: Function }
    // resolve() — retry the original request (called on refresh success)
    // reject(err) — propagate the error (called on refresh failure)
    _queue: [],

    // ── Boot lifecycle ─────────────────────────────────────────────────────────

    bootComplete() {
        this._bootComplete = true
        console.log('[Auth] Boot complete — Vue mounted, session refresh interceptor fully armed')
    },

    // ── Queue management ───────────────────────────────────────────────────────

    enqueue(resolve, reject) {
        this._queue.push({ resolve, reject })
    },

    /**
     * Drain the queue after a refresh attempt.
     * @param {Error|null} err  null = refresh succeeded → call resolve()
     *                          Error = refresh failed → call reject(err)
     */
    drainQueue(err) {
        const q = this._queue.splice(0) // atomically clear and snapshot
        if (err) {
            q.forEach(({ reject }) => reject(err))
        } else {
            q.forEach(({ resolve }) => resolve())
        }
    },

    // ── State reset (safety valve) ─────────────────────────────────────────────

    reset() {
        const err = new Error('AuthManager reset')
        this._isRefreshing = false
        this.drainQueue(err)
        // _isLoggingOut is intentionally NOT reset here — let it time out naturally
    },
}

export default AuthManager
