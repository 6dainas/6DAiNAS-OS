/**
 * runtime.js — Global UI Runtime Safety Layer (Sprint.23 / Module 6)
 *
 * Provides three runtime-safe utilities that every Vue component can import:
 *
 *   safeApi(promise)        — wraps any axios call; returns { data, error }
 *   safeJsonParse(str, fb)  — parses JSON; returns fallback on any exception
 *   runtimeGuard(fn, fb)    — executes fn(); returns fb on throw
 *
 * Also exports:
 *   validateApiEnvelope(res)  — validates the standard { success, data } envelope
 *   safeGet(obj, path, fb)    — safe deep property access
 *   formatBytes(n)            — null-safe byte formatter
 *   debounce(fn, ms)          — debounce helper for reactive updates
 *
 * Install globally in main.js:
 *
 *   import { installRuntimeGuards } from '@/utils/runtime'
 *   installRuntimeGuards(Vue)
 *
 * After installation every component has:
 *   this.$safeApi(promise)
 *   this.$safeJsonParse(str, fallback)
 *   this.$runtimeGuard(fn, fallback)
 */

// ── safeApi ──────────────────────────────────────────────────────────────────

/**
 * safeApi — wraps an axios Promise and always resolves (never rejects).
 *
 * Returns { data: <response data>, error: null } on success.
 * Returns { data: null, error: <Error> } on any failure.
 *
 * The inner value returned is res?.data?.data — the unwrapped payload from
 * the standard 6DAiNAS-OS API envelope { success, message, data }.
 *
 * @param {Promise} promise  — any axios call
 * @param {*}       fallback — returned as data on error (default: null)
 */
export async function safeApi(promise, fallback = null) {
    try {
        const res = await promise
        const envelope = res?.data
        if (!envelope || typeof envelope !== 'object') {
            return { data: fallback, error: new Error('invalid API envelope') }
        }
        return { data: envelope.data ?? fallback, error: null }
    } catch (err) {
        return { data: fallback, error: err }
    }
}

// ── safeJsonParse ─────────────────────────────────────────────────────────────

/**
 * safeJsonParse — parses a JSON string and returns a fallback on failure.
 * Never throws. Handles null, undefined, and already-parsed objects.
 *
 * @param {string|object|null} input
 * @param {*}                  fallback — returned when parsing fails
 */
export function safeJsonParse(input, fallback = null) {
    if (input === null || input === undefined) return fallback
    if (typeof input === 'object') return input  // already parsed
    try {
        return JSON.parse(input)
    } catch (_) {
        return fallback
    }
}

// ── runtimeGuard ─────────────────────────────────────────────────────────────

/**
 * runtimeGuard — executes fn() and returns its result, or fallback on any
 * thrown exception.  Logs a dev-mode warning when an exception is caught.
 *
 * @param {Function} fn       — function to execute (may be sync or async)
 * @param {*}        fallback — returned on exception
 */
export function runtimeGuard(fn, fallback = null) {
    try {
        const result = fn()
        // Handle async functions: if result is a Promise, attach .catch()
        if (result && typeof result.catch === 'function') {
            return result.catch(err => {
                _warn('runtimeGuard async error', err)
                return fallback
            })
        }
        return result
    } catch (err) {
        _warn('runtimeGuard error', err)
        return fallback
    }
}

// ── validateApiEnvelope ───────────────────────────────────────────────────────

/**
 * validateApiEnvelope — checks that an API response conforms to the 6DAiNAS-OS
 * standard envelope: { success: 0, message: string, data: any }.
 *
 * Returns the inner data payload, or null if the envelope is malformed.
 * "success: 0" is SUCCESS in the common_err package (not 200).
 */
export function validateApiEnvelope(res) {
    const envelope = res?.data
    if (!envelope || typeof envelope !== 'object') return null
    if (typeof envelope.success !== 'number') return null
    // Accept both success===0 (6DAiNAS standard) and non-null data.
    if (envelope.success !== 0) return null
    return envelope.data ?? null
}

// ── safeGet ──────────────────────────────────────────────────────────────────

/**
 * safeGet — safely accesses a deep object property by dot-separated path.
 * Returns fallback if any intermediate value is null/undefined.
 *
 * @param {object} obj     — root object
 * @param {string} path    — dot-separated path, e.g. "user.profile.name"
 * @param {*}      fallback
 */
export function safeGet(obj, path, fallback = null) {
    if (obj === null || obj === undefined) return fallback
    const parts = path.split('.')
    let cur = obj
    for (const part of parts) {
        if (cur === null || cur === undefined) return fallback
        cur = cur[part]
    }
    return cur ?? fallback
}

// ── formatBytes ──────────────────────────────────────────────────────────────

/**
 * formatBytes — human-readable byte string, safe against null/0/undefined.
 * Returns "— B" for falsy values so widgets never display "0 Bytes" when the
 * data has simply not arrived yet.
 */
export function formatBytes(n, decimals = 2) {
    if (n === null || n === undefined) return '— B'
    const bytes = Number(n)
    if (!Number.isFinite(bytes) || bytes === 0) return '0 B'
    const k = 1024
    const sizes = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
    const i = Math.floor(Math.log(bytes) / Math.log(k))
    return `${parseFloat((bytes / (k ** i)).toFixed(decimals))} ${sizes[i]}`
}

// ── debounce ─────────────────────────────────────────────────────────────────

/**
 * debounce — returns a debounced version of fn that fires ms after the last call.
 * Safe for use in Vue watchers and reactive update handlers.
 */
export function debounce(fn, ms = 100) {
    let timer = null
    return function (...args) {
        clearTimeout(timer)
        timer = setTimeout(() => fn.apply(this, args), ms)
    }
}

// ── installRuntimeGuards — Vue plugin ────────────────────────────────────────

/**
 * installRuntimeGuards — installs safeApi, safeJsonParse, runtimeGuard as Vue
 * prototype methods so any component can call this.$safeApi(...) etc.
 *
 * Call once in main.js:  installRuntimeGuards(Vue)
 */
export function installRuntimeGuards(Vue) {
    Vue.prototype.$safeApi        = safeApi
    Vue.prototype.$safeJsonParse  = safeJsonParse
    Vue.prototype.$runtimeGuard   = runtimeGuard
    Vue.prototype.$validateEnvelope = validateApiEnvelope
    Vue.prototype.$safeGet        = safeGet
    Vue.prototype.$formatBytes    = formatBytes
}

// ── internal ─────────────────────────────────────────────────────────────────

function _warn(label, err) {
    if (process.env.NODE_ENV !== 'production') {
        console.warn(`[6DAiNAS runtime] ${label}:`, err)
    }
}

export default {
    safeApi,
    safeJsonParse,
    runtimeGuard,
    validateApiEnvelope,
    safeGet,
    formatBytes,
    debounce,
    install: installRuntimeGuards,
}
