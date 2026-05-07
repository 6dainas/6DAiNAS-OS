/**
 * Module: EventVersioning — frontend sequence tracker (v1.6.0 Sprint.26)
 *
 * Prevents stale socket events or replay payloads from overwriting fresher
 * state in the Vuex store.  Each source (e.g. "message-bus", "local-storage")
 * maintains an independent high-water mark.  An incoming payload is accepted
 * only when its sequence is strictly greater than the last accepted sequence
 * for that source.
 *
 * Usage:
 *
 *   import { createSequenceTracker } from '@/utils/eventVersioning'
 *
 *   const tracker = createSequenceTracker()
 *
 *   // In a Vuex action or socket handler:
 *   if (!tracker.accept('message-bus', payload.sequence)) return
 *   commit('MERGE_HARDWARE_INFO', payload)
 */

/**
 * SequenceTracker — per-source high-water mark registry.
 * Not Vue-reactive; side-effect only (reads are fast O(1) Map lookups).
 */
class SequenceTracker {
  constructor () {
    /** @type {Map<string, number>} source → last accepted sequence */
    this._marks = new Map()
    this._staleRejected = 0
    this._accepted = 0
  }

  /**
   * Accept returns true if incomingSeq is strictly greater than the last
   * accepted sequence for source (or if incomingSeq is 0/falsy = no sequence).
   * On acceptance the high-water mark is advanced.
   *
   * @param {string} source       — e.g. "message-bus", "local-storage"
   * @param {number} incomingSeq  — sequence from the server payload (0 = unknown)
   * @returns {boolean}
   */
  accept (source, incomingSeq) {
    if (!incomingSeq || incomingSeq <= 0) {
      // No sequence metadata — pass through (legacy event format).
      this._accepted++
      return true
    }

    const last = this._marks.get(source) || 0
    if (incomingSeq <= last) {
      this._staleRejected++
      if (process.env.NODE_ENV !== 'production') {
        console.debug(
          `[EventVersioning] stale ${source} seq=${incomingSeq} ≤ last=${last} — rejected`
        )
      }
      return false
    }

    this._marks.set(source, incomingSeq)
    this._accepted++
    return true
  }

  /**
   * Reset clears the high-water mark for source.
   * Call this on WebSocket reconnect to allow the first replay batch through.
   *
   * @param {string} [source] — if omitted, resets all sources
   */
  reset (source) {
    if (source) {
      this._marks.delete(source)
    } else {
      this._marks.clear()
    }
  }

  /**
   * lastSequence returns the highest accepted sequence for source (0 if unknown).
   * @param {string} source
   * @returns {number}
   */
  lastSequence (source) {
    return this._marks.get(source) || 0
  }

  /** @returns {{ accepted: number, staleRejected: number, sources: Object }} */
  diagnostics () {
    const sources = {}
    this._marks.forEach((seq, src) => { sources[src] = seq })
    return {
      accepted: this._accepted,
      staleRejected: this._staleRejected,
      sources,
    }
  }
}

/** Singleton tracker shared across the application. */
export const globalSequenceTracker = new SequenceTracker()

/**
 * createSequenceTracker returns a fresh isolated tracker.
 * Prefer the globalSequenceTracker singleton in normal use.
 */
export function createSequenceTracker () {
  return new SequenceTracker()
}

/**
 * installEventVersioning(Vue) adds $seqTracker to every Vue instance.
 *
 * @param {import('vue').VueConstructor} Vue
 */
export function installEventVersioning (Vue) {
  Vue.prototype.$seqTracker = globalSequenceTracker
}

export default SequenceTracker
