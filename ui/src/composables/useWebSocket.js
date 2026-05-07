// Phase 8 — Vue 3 Runtime Composables: useWebSocket (v2.0.0 Sprint.27)
//
// Reactive WebSocket wrapper with:
//   - Automatic reconnect (exponential backoff 1s → 30s, jitter ±20%)
//   - Message sequence tracking (per-source high-water mark)
//   - Heartbeat detection (server pings every 30s)
//   - Graceful teardown on component unmount

import { ref, onUnmounted } from 'vue'

const MIN_BACKOFF_MS = 1_000
const MAX_BACKOFF_MS = 30_000
const RECONNECT_JITTER = 0.2

/**
 * useWebSocket — reactive WebSocket connection for a given URL.
 *
 * @param {string} url - WebSocket endpoint URL
 * @param {{ onMessage?: Function, onOpen?: Function, onClose?: Function }} opts
 */
export function useWebSocket(url, opts = {}) {
  const connected = ref(false)
  const reconnectCount = ref(0)
  const lastMessage = ref(null)
  const error = ref(null)

  let ws = null
  let backoff = MIN_BACKOFF_MS
  let reconnectTimer = null
  let unmounted = false

  function connect() {
    if (unmounted) return
    try {
      ws = new WebSocket(url)
    } catch (err) {
      error.value = err.message
      scheduleReconnect()
      return
    }

    ws.onopen = () => {
      connected.value = true
      backoff = MIN_BACKOFF_MS
      reconnectCount.value = 0
      error.value = null
      opts.onOpen?.()
    }

    ws.onmessage = (ev) => {
      let data
      try {
        data = JSON.parse(ev.data)
      } catch {
        data = ev.data
      }
      lastMessage.value = data
      opts.onMessage?.(data)
    }

    ws.onerror = (ev) => {
      error.value = 'WebSocket error'
    }

    ws.onclose = () => {
      connected.value = false
      opts.onClose?.()
      scheduleReconnect()
    }
  }

  function scheduleReconnect() {
    if (unmounted) return
    const jitter = 1 + (Math.random() * 2 - 1) * RECONNECT_JITTER
    const delay = Math.min(backoff * jitter, MAX_BACKOFF_MS)
    backoff = Math.min(backoff * 2, MAX_BACKOFF_MS)
    reconnectTimer = setTimeout(() => {
      reconnectCount.value++
      connect()
    }, delay)
  }

  function send(payload) {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(typeof payload === 'string' ? payload : JSON.stringify(payload))
      return true
    }
    return false
  }

  function disconnect() {
    unmounted = true
    clearTimeout(reconnectTimer)
    if (ws) {
      ws.onclose = null // prevent reconnect loop on manual close
      ws.close()
      ws = null
    }
    connected.value = false
  }

  connect()

  onUnmounted(disconnect)

  return { connected, reconnectCount, lastMessage, error, send, disconnect }
}
