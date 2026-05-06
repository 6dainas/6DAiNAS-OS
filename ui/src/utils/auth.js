/**
 * 6DAiNAS-OS Auth Abstraction — Phase 9: Cookie-Only Mode
 *
 * Tokens are now carried exclusively as httpOnly cookies set by the server.
 * This module retains NO token data in localStorage.  All token get/set
 * operations are stubs that return null/no-op so callers do not crash during
 * the migration transition period.
 *
 * What IS persisted to localStorage (non-sensitive UI preferences only):
 *   - 'lang'             — user's preferred language
 *   - 'networkStorage'   — Samba/NFS share list (non-sensitive config)
 *   - 'user'             — display-only user profile (avatar, username, role)
 *   - 'onboardingCompleted' — boolean flag (non-sensitive flow state)
 *
 * Authentication state source-of-truth: httpOnly cookies (server-managed).
 * Session validity is determined by calling GET /v1/users/current.
 */

// ── Storage keys ──────────────────────────────────────────────────────────────
const KEYS = {
    USER:                'user',
    LANG:                'lang',
    ONBOARDING:          'onboardingCompleted',
    NETWORK_STORAGE:     'networkStorage',
}

// ── Safe localStorage wrapper ─────────────────────────────────────────────────
function safeGet(key) {
    try { return localStorage.getItem(key) } catch (_) { return null }
}

function safeSet(key, value) {
    try {
        if (value === null || value === undefined) {
            localStorage.removeItem(key)
        } else {
            localStorage.setItem(key, String(value))
        }
    } catch (_) { /* quota exceeded or storage blocked */ }
}

function safeRemove(key) {
    try { localStorage.removeItem(key) } catch (_) {}
}

// ── TokenStorage API ──────────────────────────────────────────────────────────
// Token getters return null — tokens now live in httpOnly cookies only.
// Callers that previously read these will get null and should rely on
// withCredentials:true cookie transport instead.
const TokenStorage = {
    // ── Stub token accessors (tokens are in httpOnly cookies) ─────────────────
    getAccessToken()  { return null },
    getRefreshToken() { return null },
    getExpiresAt()    { return null },
    hasAccessToken()  { return false },
    isAccessTokenValid() { return false },

    // No-op setters — server sets tokens via Set-Cookie headers
    setTokens() {},

    // clearTokens is a no-op for localStorage; real cleanup is done server-side
    // via POST /v1/users/logout which expires the httpOnly cookies.
    clearTokens() {},

    // ── User profile helpers (display-only, non-sensitive) ────────────────────
    getUser() {
        const raw = safeGet(KEYS.USER)
        if (!raw) return null
        try { return JSON.parse(raw) } catch (_) { safeRemove(KEYS.USER); return null }
    },

    setUser(user) {
        if (!user) { safeRemove(KEYS.USER); return }
        try { safeSet(KEYS.USER, JSON.stringify(user)) } catch (_) {}
    },

    // ── Preference helpers ────────────────────────────────────────────────────
    getLang() { return safeGet(KEYS.LANG) },
    setLang(lang) { safeSet(KEYS.LANG, lang) },

    // ── Full session clear (called on logout) ─────────────────────────────────
    // Clears only localStorage preferences.
    // Real auth cleanup happens server-side via POST /v1/users/logout.
    clearSession() {
        safeRemove(KEYS.USER)
        safeRemove(KEYS.ONBOARDING)
    },
}

export default TokenStorage
export { KEYS }
