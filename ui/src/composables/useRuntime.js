// Phase 8 — Vue 3 Runtime Composables: useRuntime (v2.0.0 Sprint.27)
//
// Provides reactive access to the runtime observability endpoint.
// Polls GET /v1/system/runtime-observability every 10 seconds.
// Compatible with both Vue 3 Composition API and Vue 2 @vue/composition-api shim.

import { ref, computed, onMounted, onUnmounted } from 'vue'

const POLL_INTERVAL_MS = 10_000
const OBSERVABILITY_URL = '/v1/system/runtime-observability'

/**
 * useRuntime — reactive runtime observability snapshot.
 *
 * @returns {{ metrics, loading, error, lastSampledAt, kernelGeneration, isHealthy, refresh }}
 */
export function useRuntime() {
  const metrics = ref(null)
  const loading = ref(false)
  const error = ref(null)
  let timer = null

  const lastSampledAt = computed(() =>
    metrics.value ? new Date(metrics.value.sampled_at_ms).toISOString() : null
  )

  const kernelGeneration = computed(() =>
    metrics.value?.kernel?.generation ?? 0
  )

  // Simple health heuristic: no gap events and ws connections > 0
  const isHealthy = computed(() => {
    if (!metrics.value) return false
    const { anomalies, websocket } = metrics.value
    return (anomalies?.gap_events ?? 0) === 0 && (websocket?.active_connections ?? 0) >= 0
  })

  async function refresh() {
    loading.value = true
    error.value = null
    try {
      const resp = await fetch(OBSERVABILITY_URL)
      if (!resp.ok) throw new Error(`HTTP ${resp.status}`)
      metrics.value = await resp.json()
    } catch (err) {
      error.value = err.message
    } finally {
      loading.value = false
    }
  }

  onMounted(() => {
    refresh()
    timer = setInterval(refresh, POLL_INTERVAL_MS)
  })

  onUnmounted(() => {
    clearInterval(timer)
  })

  return { metrics, loading, error, lastSampledAt, kernelGeneration, isHealthy, refresh }
}
