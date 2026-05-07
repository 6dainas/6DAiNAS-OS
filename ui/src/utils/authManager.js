/**
 * AuthManager — 7-state auth FSM (Sprint.31 / v2.4.0).
 *
 * States:
 *   booting      → app initializing, no auth check yet
 *   checking     → checkAuth API call in-flight
 *   authenticated → valid session, user known
 *   refreshing   → token refresh in-flight; requests queued
 *   expired      → refresh failed / session invalid; redirect pending
 *   onboarding   → fresh install, no user exists
 *   ready        → Vue mounted, app fully interactive
 *
 * Imports NOTHING from Vue/Vuex/Router to prevent circular dependencies.
 * Callers (service.js, router/index.js, main.js) handle side-effects.
 */

const STATES = Object.freeze({
    BOOTING:       'booting',
    CHECKING:      'checking',
    AUTHENTICATED: 'authenticated',
    REFRESHING:    'refreshing',
    EXPIRED:       'expired',
    ONBOARDING:    'onboarding',
    READY:         'ready',
})

const VALID_TRANSITIONS = {
    [STATES.BOOTING]:       [STATES.CHECKING],
    [STATES.CHECKING]:      [STATES.AUTHENTICATED, STATES.EXPIRED, STATES.ONBOARDING],
    [STATES.AUTHENTICATED]: [STATES.REFRESHING, STATES.EXPIRED, STATES.READY],
    [STATES.REFRESHING]:    [STATES.AUTHENTICATED, STATES.EXPIRED],
    [STATES.EXPIRED]:       [STATES.BOOTING, STATES.ONBOARDING],
    [STATES.ONBOARDING]:    [STATES.AUTHENTICATED],
    [STATES.READY]:         [STATES.REFRESHING, STATES.EXPIRED],
}

const AuthManager = {
    STATES,

    _state: STATES.BOOTING,
    _queue: [],
    _refreshingFlag: false,  // dedup guard independent of FSM state

    // ── Compat getters (service.js / router read these) ────────────────────────
    // _isRefreshing: true whenever a refresh is in-flight, regardless of FSM state
    // (FSM may be booting post-login while refresh is still needed)
    get _isRefreshing()  { return this._refreshingFlag },
    get _isLoggingOut()  { return this._state === STATES.EXPIRED },
    get _bootComplete()  { return this._state !== STATES.BOOTING && this._state !== STATES.CHECKING },

    // ── FSM core ───────────────────────────────────────────────────────────────

    getState() {
        return this._state
    },

    transition(next, reason = '') {
        const allowed = VALID_TRANSITIONS[this._state] || []
        if (!allowed.includes(next)) {
            console.warn(`[Auth FSM] invalid transition ${this._state} → ${next}${reason ? ' (' + reason + ')' : ''}`)
            return false
        }
        const prev = this._state
        this._state = next
        console.log(`[Auth FSM] ${prev} → ${next}${reason ? ' | ' + reason : ''}`)
        return true
    },

    // ── Lifecycle helpers ──────────────────────────────────────────────────────

    startCheck() {
        return this.transition(STATES.CHECKING, 'boot auth check')
    },

    onAuthenticated() {
        if (this._state === STATES.CHECKING || this._state === STATES.ONBOARDING) {
            return this.transition(STATES.AUTHENTICATED, 'valid session confirmed')
        }
        if (this._state === STATES.REFRESHING) {
            return this.transition(STATES.AUTHENTICATED, 'refresh success')
        }
        return false
    },

    onOnboarding() {
        return this.transition(STATES.ONBOARDING, 'no user found — fresh install')
    },

    startRefresh() {
        this._refreshingFlag = true
        this.transition(STATES.REFRESHING, '401 received')  // best-effort FSM update
        return true
    },

    onRefreshSuccess() {
        this._refreshingFlag = false
        this.transition(STATES.AUTHENTICATED, 'token refreshed')  // best-effort
        this.drainQueue(null)
        return true
    },

    onRefreshFailed(err) {
        this._refreshingFlag = false
        this.transition(STATES.EXPIRED, 'refresh failed')  // best-effort
        this.drainQueue(err || new Error('refresh failed'))
        return true
    },

    onExpired(reason = 'session expired') {
        if (this._state === STATES.EXPIRED) return false
        const ok = this.transition(STATES.EXPIRED, reason)
        if (ok) this.drainQueue(new Error(reason))
        return ok
    },

    bootComplete() {
        if (this._state === STATES.AUTHENTICATED) {
            return this.transition(STATES.READY, 'Vue mounted')
        }
        // Also allow ready from ready (idempotent)
        return this._state === STATES.READY
    },

    // ── Cookie / reinstall detection ───────────────────────────────────────────

    /**
     * Clear stale auth cookies — call on reinstall detection or session expiry.
     * Works by expiring the HttpOnly cookies the server set via Set-Cookie.
     * The actual token cookies (access_token, refresh_token) are HttpOnly and
     * cannot be cleared from JS — but we can force a logout endpoint call.
     */
    clearStaleCookies() {
        // Clear any non-HttpOnly auth hints the frontend might set
        const staleCookies = ['user_id', 'login_token']
        staleCookies.forEach(name => {
            document.cookie = `${name}=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/`
        })
        console.log('[Auth FSM] stale cookie hints cleared')
    },

    /**
     * Detect reinstall: user_id header cookie exists but /users/current returns 404.
     * Call clearStaleCookies() then onOnboarding().
     */
    detectReinstall() {
        this.clearStaleCookies()
        return this.onOnboarding()
    },

    // ── Queue management ───────────────────────────────────────────────────────

    enqueue(resolve, reject) {
        this._queue.push({ resolve, reject })
    },

    drainQueue(err) {
        const q = this._queue.splice(0)
        if (err) {
            q.forEach(({ reject }) => reject(err))
        } else {
            q.forEach(({ resolve }) => resolve())
        }
    },

    // ── Safety valve ───────────────────────────────────────────────────────────

    reset() {
        const err = new Error('AuthManager reset')
        this._state = STATES.BOOTING
        this._refreshingFlag = false
        this.drainQueue(err)
    },
}

export default AuthManager
