// Phase 8 — Vue 3 Runtime Composables: useEventStream (v2.0.0 Sprint.27)
//
// Subscribes to the 6DAiNAS-OS message-bus WebSocket stream for a given
// source + event list. Applies client-side sequence deduplication.
//
// Usage:
//   const { events, connected, error } = useEventStream('sys.disk', ['health', 'io'])

import { ref, onUnmounted } from 'vue'
import { useWebSocket } from './useWebSocket'

const WS_BASE = `ws://${window.location.host}/v1/message-bus`
const MAX_BUFFERED = 200

/**
 * useEventStream — scoped event subscriber for a (sourceID, eventNames[]) pair.
 *
 * @param {string} sourceID
 * @param {string[]} eventNames
 */
export function useEventStream(sourceID, eventNames = []) {
  const events = ref([])
  const sequenceHighWater = {}

  function acceptEvent(ev) {
    const src = ev.sourceNode || ev.source_id || sourceID
    const seq = ev.sequence ?? 0
    if (seq > 0) {
      const hw = sequenceHighWater[src] ?? 0
      if (seq <= hw) return false // stale or duplicate
      sequenceHighWater[src] = seq
    }
    return true
  }

  function handleMessage(data) {
    if (!data || data.type === 'heartbeat') return
    if (!acceptEvent(data)) return

    events.value.unshift(data)
    if (events.value.length > MAX_BUFFERED) {
      events.value.length = MAX_BUFFERED
    }
  }

  const url = `${WS_BASE}?source=${encodeURIComponent(sourceID)}&events=${encodeURIComponent(eventNames.join(','))}`

  const { connected, error, reconnectCount, disconnect } = useWebSocket(url, {
    onMessage: handleMessage,
    onOpen: () => {
      // Reset high-water marks on reconnect so we don't miss replayed events
      for (const k of Object.keys(sequenceHighWater)) delete sequenceHighWater[k]
    },
  })

  function clearEvents() {
    events.value = []
  }

  onUnmounted(disconnect)

  return { events, connected, error, reconnectCount, clearEvents }
}
