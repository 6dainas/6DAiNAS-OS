/**
 * useDegradedMode — polls GET /v1/system/runtime/degraded every 30s (Sprint.32)
 *
 * Returns reactive state that the RuntimeStatus banner uses to decide whether
 * to render a warning. Polling is intentionally low-frequency and non-blocking:
 * a slow or failed response is silently ignored — it never throws or retries
 * more than once per interval.
 *
 * Usage (Options API via Vue.prototype.$degradedMode):
 *
 *   computed: {
 *     degradedServices() { return this.$degradedMode.services }
 *   }
 *
 * Or directly in a component:
 *
 *   import { useDegradedMode } from '@/composables/useDegradedMode'
 *   const { services, overallHealth, loading } = useDegradedMode()
 */
import Vue from 'vue'

const POLL_INTERVAL_MS = 30_000   // 30s — low-frequency, non-invasive
const REQUEST_TIMEOUT_MS = 4_000  // 4s — never block the UI waiting for this

// Singleton reactive state — shared across all component instances
const state = Vue.observable({
  services:      [],   // DegradedServiceEntry[]
  overallHealth: 'healthy',
  degradedCount: 0,
  loading:       false,
  lastCheckedAt: null,
  error:         null,
})

let _pollHandle = null
let _started    = false

/**
 * poll fetches the degraded endpoint once, with a hard timeout.
 * Any error is stored in state.error but does NOT propagate.
 */
async function poll() {
  if (state.loading) return   // skip if previous request is still in-flight

  state.loading = true
  state.error   = null

  try {
    const controller = new AbortController()
    const tid = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS)

    const res = await fetch('/v1/system/runtime/degraded', {
      signal: controller.signal,
      headers: { Accept: 'application/json' },
    })
    clearTimeout(tid)

    if (!res.ok && res.status !== 206) {
      // 206 = Partial Content (some services degraded) — this is still valid
      // Anything else (500, 503, network error) — don't crash, just skip
      throw new Error(`HTTP ${res.status}`)
    }

    const body = await res.json()
    const data = body?.data || {}

    state.services      = Array.isArray(data.services)      ? data.services      : []
    state.degradedCount = typeof data.degraded_count === 'number' ? data.degraded_count : 0
    state.overallHealth = typeof data.overall_health === 'string' ? data.overall_health : 'healthy'
    state.lastCheckedAt = new Date()
  } catch (e) {
    // AbortError or network failure — mark error but never throw
    if (e.name !== 'AbortError') {
      state.error = e.message
    }
  } finally {
    state.loading = false
  }
}

/**
 * startDegradedModePolling starts the poll loop (idempotent).
 * Call once from App.vue mounted() hook.
 */
export function startDegradedModePolling() {
  if (_started) return
  _started = true
  poll()   // immediate first probe
  _pollHandle = setInterval(poll, POLL_INTERVAL_MS)
}

/**
 * stopDegradedModePolling cleans up the interval (call on App unmount).
 */
export function stopDegradedModePolling() {
  if (_pollHandle) {
    clearInterval(_pollHandle)
    _pollHandle = null
    _started    = false
  }
}

/**
 * useDegradedMode returns the shared reactive state.
 * Compatible with both Options API (via install) and Composition API (direct import).
 */
export function useDegradedMode() {
  return state
}

/**
 * DegradedModePlugin installs $degradedMode on Vue.prototype so Options API
 * components can use `this.$degradedMode.services` without importing the composable.
 */
export const DegradedModePlugin = {
  install(VueInstance) {
    VueInstance.prototype.$degradedMode = state
  },
}
